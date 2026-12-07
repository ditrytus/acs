package board

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/ditrytus/acs/internal/harness"
	"github.com/ditrytus/acs/internal/profile"
)

// Session states that a [StaleView] reports.
const (
	staleIdle  = "idle"
	staleEnded = "ended"
	staleGone  = "gone"
	staleNone  = "none"
)

// A StaleView is one task with no event for too long: it is in a status
// that an agent type owns, its last event is older than that type's
// stale_after, and its session for that type is idle, ended, gone or absent.
// The task has gone silent, unless [StaleView.HasBackground]. Staleness is an
// observation, derived from the log and the clock; the log records nothing
// about it.
type StaleView struct {
	Task   string `json:"task" yaml:"task"`
	Status string `json:"status" yaml:"status"`
	Owner  string `json:"owner" yaml:"owner"`

	// Silent is how long the task has had no event, and Since is the time
	// of its last event.
	Silent time.Duration `json:"silent" yaml:"silent"`
	Since  time.Time     `json:"since" yaml:"since"`

	// Seq is the sequence of the task's last event. A stale report is once
	// for each Seq.
	Seq int `json:"seq" yaml:"seq"`

	// Session is "idle", "ended", "gone" or "none" (the owner has no
	// session on the task). SessionSince is when that state began; it is
	// zero for "none".
	Session      string    `json:"session" yaml:"session"`
	SessionSince time.Time `json:"session_since,omitempty" yaml:"session_since,omitempty"`

	// Background is the work that the last stop of an idle session left
	// running or scheduled.
	Background []harness.BackgroundWork `json:"background,omitempty" yaml:"background,omitempty"`
}

// HasBackground reports whether the session of v has background work or a
// scheduled prompt. Such a task is not silent: [Project.Stale] leaves it out,
// and [Project.Background] lists it.
func (v StaleView) HasBackground() bool { return len(v.Background) > 0 }

// String is the line that `acs wait` and `acs list --stale` print for v. It
// starts with "stale:" for a silent task, and with "background:" and what
// runs for a task with [StaleView.HasBackground].
func (v StaleView) String() string {
	var session string
	switch v.Session {
	case staleNone:
		session = v.Owner + " has no session"
	default:
		session = fmt.Sprintf("%s %s since %s", v.Owner, v.Session, v.SessionSince.UTC().Format("15:04Z"))
	}
	if v.HasBackground() {
		return fmt.Sprintf("background: %s in %s, no event for %s, %s, %s", v.Task, v.Status, formatSilent(v.Silent), session, describeWork(v.Background))
	}
	return fmt.Sprintf("stale: %s in %s, silent %s, %s", v.Task, v.Status, formatSilent(v.Silent), session)
}

// describeWork says in words what each piece of work is, with its text.
func describeWork(work []harness.BackgroundWork) string {
	parts := make([]string, len(work))
	for i, w := range work {
		switch w.Kind {
		case harness.WorkCommand:
			parts[i] = "a background command runs"
		case harness.WorkMonitor:
			parts[i] = "a monitor runs"
		case harness.WorkSubagent:
			parts[i] = "a background subagent runs"
		case harness.WorkScheduled:
			parts[i] = "a prompt is scheduled"
		default:
			parts[i] = "background work runs"
		}
		if w.Text != "" {
			parts[i] += fmt.Sprintf(" (%q)", w.Text)
		}
	}
	return strings.Join(parts, ", ")
}

// formatSilent writes d in whole minutes, as "25m" or "1h5m".
func formatSilent(d time.Duration) string {
	m := int(d / time.Minute)
	if m < 60 {
		return fmt.Sprintf("%dm", m)
	}
	if m%60 == 0 {
		return fmt.Sprintf("%dh", m/60)
	}
	return fmt.Sprintf("%dh%dm", m/60, m%60)
}

// Stale returns the silent tasks of s at time now, in board order, and the
// earliest moment after now at which a task that is not stale yet can turn
// stale on the clock alone (zero if there is none).
//
// A task is stale when the agent type that owns its status is a task-scope
// type, its last event is older than the type's stale_after
// ([profile.Agent.StaleAfterOrDefault]), and the last session of that type
// on the task is idle (session.stopped), ended, gone, or there is none. A
// session that started, or waits for a human, and did not stop is not
// stale, however long: a long turn is work, and a wait for a human is
// already a waking event. A started session whose harness process has
// exited counts as gone. A tool use that came after the session's last hook
// event ([Project.RecordToolUse]) is activity: the session is at work, and
// the task is not stale. So is a tool that started after a stop and still runs
// ([Project.RecordToolStart]). A tool of a subagent after a stop counts the
// same way when the stop reported no background work.
//
// A task whose idle session left background work or a scheduled prompt at
// its last stop is not stale: see [Project.Background]. Work that is not
// known, or that is from before a later turn, does not count.
//
// The error is the error of [State.Events].
func (p *Project) Stale(s *State, now time.Time) (stale []StaleView, next time.Time, err error) {
	for _, id := range s.Order {
		v, due, ok, err := p.staleOf(s.Tasks[id], now)
		if err != nil {
			return nil, time.Time{}, err
		}
		if ok && !v.HasBackground() {
			stale = append(stale, v)
		} else if !due.IsZero() && (next.IsZero() || due.Before(next)) {
			next = due
		}
	}
	return stale, next, nil
}

// Background returns the tasks of s that would be stale at time now, but
// whose idle session has background work or a scheduled prompt, in board
// order.
//
// The error is the error of [State.Events].
func (p *Project) Background(s *State, now time.Time) ([]StaleView, error) {
	var out []StaleView
	for _, id := range s.Order {
		v, _, ok, err := p.staleOf(s.Tasks[id], now)
		if err != nil {
			return nil, err
		}
		if ok && v.HasBackground() {
			out = append(out, v)
		}
	}
	return out, nil
}

// staleView returns the [StaleView] of t at time now. ok is false when t is
// not stale.
func (p *Project) staleView(t *Task, now time.Time) (StaleView, bool, error) {
	v, _, ok, err := p.staleOf(t, now)
	return v, ok && !v.HasBackground(), err
}

// staleOf is the rule of [Project.Stale] and [Project.Background] for one
// task. When t is not stale only because its silence is not long enough yet,
// due is the moment it can turn stale on the clock alone; otherwise due is
// zero.
func (p *Project) staleOf(t *Task, now time.Time) (v StaleView, due time.Time, ok bool, err error) {
	events, err := t.Events()
	if err != nil {
		return StaleView{}, time.Time{}, false, err
	}
	if len(events) == 0 {
		return StaleView{}, time.Time{}, false, nil
	}
	st := p.Status(t)
	agent, known := p.Profile.Agents[st.Owner]
	if st.Owner == "" || !known || agent.Scope == profile.ScopeProject {
		return StaleView{}, time.Time{}, false, nil
	}
	last := events[len(events)-1]
	due = last.Time.Add(agent.StaleAfterOrDefault())
	if now.Before(due) {
		return StaleView{}, due, false, nil
	}
	state, since, work, idle := p.staleSession(t, st.Owner)
	if !idle {
		return StaleView{}, time.Time{}, false, nil
	}
	return StaleView{
		Task: t.ID, Status: t.Status, Owner: st.Owner,
		Silent: now.Sub(last.Time), Since: last.Time, Seq: last.Seq(),
		Session: state, SessionSince: since, Background: work,
	}, time.Time{}, true, nil
}

// staleSession returns the state that [StaleView.Session] reports for owner's
// last session on t, and the work of [StaleView.Background]. ok is false
// when that session is at work.
func (p *Project) staleSession(t *Task, owner string) (state string, since time.Time, work []harness.BackgroundWork, ok bool) {
	var hook *hookSession
	for _, hs := range t.hooks.sessions() {
		if hs.agent == owner {
			hook = hs
		}
	}
	switch {
	case hook == nil:
		return staleNone, time.Time{}, nil, true
	case p.heartbeat(hook.id).LastActivity.After(hook.stateSince):
		return "", time.Time{}, nil, false
	case hook.state == "ended" && hook.message == reasonGone, p.harnessGone(hook):
		return staleGone, hook.stateSince, nil, true
	case hook.state == "ended":
		return staleEnded, hook.stateSince, nil, true
	case hook.state == "stopped" && len(p.heartbeat(hook.id).callsAfter(hook.stateSince)) > 0:
		return "", time.Time{}, nil, false
	case hook.state == "stopped":
		if hook.background.Known && !hook.background.BeforeTurn {
			work = hook.background.Work
		}
		if len(work) == 0 && p.heartbeat(hook.id).subagentAfter(hook.stateSince) {
			return "", time.Time{}, nil, false
		}
		return staleIdle, hook.stateSince, work, true
	}
	return "", time.Time{}, nil, false
}

// StaleDir is the directory, relative to [PromptDir], where the engine
// keeps, for each agent type, the last event of each task that a wait
// reported stale for it.
const StaleDir = "stale"

func (p *Project) stalePath(agent string) string {
	return filepath.Join(p.Root, PromptDir, StaleDir, agent+".json")
}

// readStaleReported returns, for agent, the sequence of the last event of
// each task that a wait already reported stale.
func (p *Project) readStaleReported(agent string) (map[string]int, error) {
	data, err := os.ReadFile(p.stalePath(agent))
	if errors.Is(err, os.ErrNotExist) {
		return map[string]int{}, nil
	}
	if err != nil {
		return nil, err
	}
	m := map[string]int{}
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, err
	}
	return m, nil
}

// writeStaleReported records that a wait for agent reported v stale, so
// that no later wait reports the same silence again.
func (p *Project) writeStaleReported(agent string, v []StaleView) error {
	m, err := p.readStaleReported(agent)
	if err != nil {
		return err
	}
	for _, sv := range v {
		m[sv.Task] = sv.Seq
	}
	dir := filepath.Join(p.Root, PromptDir, StaleDir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if err := ensureIgnored(p.Root, PromptDir); err != nil {
		return err
	}
	data, err := json.Marshal(m)
	if err != nil {
		return err
	}
	return writeFileAtomic(dir, p.stalePath(agent), data)
}

// unreportedStale returns the members of stale that reported does not
// cover: a task is reported again only when it has a newer last event.
func unreportedStale(stale []StaleView, reported map[string]int) []StaleView {
	var out []StaleView
	for _, v := range stale {
		if v.Seq > reported[v.Task] {
			out = append(out, v)
		}
	}
	return out
}
