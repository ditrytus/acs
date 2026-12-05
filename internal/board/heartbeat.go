package board

import (
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"syscall"
	"time"

	"github.com/ditrytus/acs/internal/harness"
)

// RecordToolUse writes the heartbeat of a's session: the time of now, and
// the name of the tool the session just used, into the session's own
// [SessionRecord] file. It ends the mark of the call that callID names
// ([Project.RecordToolStart]); with no callID, it ends the oldest mark of tool.
// The marks of other running calls stay. It never takes the log's lock and never
// appends to the log, because a session makes a tool call very often. The
// file is replaced with a rename, so a reader never sees half of it. A record
// that already exists keeps its own fields; with none, RecordToolUse writes
// one the way [Project.writeSessionRecord] does. a.Session empty does nothing.
func (p *Project) RecordToolUse(a Actor, task, tool, callID string) error {
	return p.recordToolUse(a, task, tool, callID, "")
}

// recordToolUse is [Project.RecordToolUse] for a call of subagent, or of the
// session itself when subagent is empty.
func (p *Project) recordToolUse(a Actor, task, tool, callID, subagent string) error {
	return p.writeHeartbeat(a, task, func(rec *SessionRecord, now time.Time) {
		if subagent != "" {
			rec.SubagentActivity = now
			rec.SubagentCalls = withoutCall(rec.SubagentCalls, subagent, callID, tool)
			return
		}
		rec.LastActivity, rec.LastTool = now, tool
		rec.endCall(callID, tool)
	})
}

// endRunningCalls ends every mark of a running call in the heartbeat of a's
// session. A record that does not exist stays so.
func (p *Project) endRunningCalls(a Actor) error {
	if a.Session == "" {
		return nil
	}
	if _, ok, err := readSessionRecord(p.Root, a.Session); err != nil || !ok {
		return err
	}
	return p.writeHeartbeat(a, "", func(rec *SessionRecord, _ time.Time) { rec.setCalls(nil) })
}

// RecordToolStart marks in the heartbeat of a's session that the tool call
// callID, the harness's ID of the call, runs since now. A session has one mark
// for each running call. It leaves the last tool use as it is, so a session
// that waits continues to wait. Like [Project.RecordToolUse], it never appends
// to the log. An empty tool does nothing.
func (p *Project) RecordToolStart(a Actor, task, tool, callID string) error {
	return p.recordToolStart(a, task, tool, callID, "")
}

// recordToolStart is [Project.RecordToolStart] for a call of subagent, or of
// the session itself when subagent is empty.
func (p *Project) recordToolStart(a Actor, task, tool, callID, subagent string) error {
	if tool == "" {
		return nil
	}
	return p.writeHeartbeat(a, task, func(rec *SessionRecord, now time.Time) {
		call := RunningCall{ID: callID, Tool: tool, Since: now, Subagent: subagent}
		if subagent != "" {
			rec.SubagentCalls = append(rec.SubagentCalls, call)
			return
		}
		rec.setCalls(append(slices.Clone(rec.calls()), call))
	})
}

// endSubagentCalls ends the marks of each subagent that work, the background
// work that a stop reports, does not list as running: its calls are over, also
// one that reported no end.
func (p *Project) endSubagentCalls(a Actor, work []harness.BackgroundWork) error {
	if a.Session == "" || len(p.heartbeat(a.Session).SubagentCalls) == 0 {
		return nil
	}
	return p.writeHeartbeat(a, "", func(rec *SessionRecord, _ time.Time) {
		rec.SubagentCalls = slices.DeleteFunc(rec.SubagentCalls, func(c RunningCall) bool {
			return !slices.ContainsFunc(work, func(w harness.BackgroundWork) bool {
				return w.Kind == harness.WorkSubagent && w.ID == c.Subagent
			})
		})
	})
}

func (p *Project) writeHeartbeat(a Actor, task string, set func(*SessionRecord, time.Time)) error {
	if a.Session == "" {
		return nil
	}
	dir := SessionRecordsDir(p.Root)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if err := ensureIgnored(p.Root, PromptDir); err != nil {
		return err
	}
	lock, err := os.OpenFile(sessionRecordPath(p.Root, a.Session)+heartbeatLockSuffix, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return err
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		return fmt.Errorf("lock %s: %w", lock.Name(), err)
	}
	defer func() { _ = syscall.Flock(int(lock.Fd()), syscall.LOCK_UN) }()
	rec, ok, err := readSessionRecord(p.Root, a.Session)
	if err != nil || !ok {
		rec = SessionRecord{Agent: a.Name, Board: p.Root, Task: task, Name: p.Config.Name}
	}
	set(&rec, p.Log.Now())
	data, err := json.Marshal(rec)
	if err != nil {
		return err
	}
	if err := writeFileAtomic(dir, sessionRecordPath(p.Root, a.Session), data); err != nil {
		return err
	}
	p.indexSession(a.Session)
	return nil
}

// heartbeatLockSuffix ends the name of the lock file of a [SessionRecord] file.
// Hooks of parallel tool calls run at the same time, and each reads the file,
// changes its list of running calls and replaces it; the lock makes each of
// them see the write of the one before.
const heartbeatLockSuffix = ".lock"

// Waits reports whether the session that last reported a wait on t still
// waits: t carries the mark ([Task.WaitingSince]), and the session and its
// subagents used no tool since.
func (p *Project) Waits(t *Task) bool {
	if t.WaitingSince.IsZero() {
		return false
	}
	return t.WaitingSession == "" || !p.heartbeat(t.WaitingSession).lastToolUse().After(t.WaitingSince)
}

// showTurn sets the origin of a turn that a tool call shows: unknown when no
// recorded prompt started it.
func (v *SessionView) showTurn() {
	if v.unprompted {
		v.TurnOrigin = harness.OriginUnknown
	}
}

// applyHeartbeats sets [SessionView.LastActivity], [SessionView.LastTool],
// [SessionView.InTool] and [SessionView.InToolSince] of each of views from its
// session's heartbeat file. A tool use newer than the view's own state means
// the session is at work, whatever that state says: a tool call proves a turn.
// The view is then "started", since the time of the tool use. A closed session
// stays closed.
//
// A running call counts only when it started after the view's state in the
// log, which is the time of the latest hook event of the session. A tool use
// in the heartbeat file does not move that time for this rule, so it ends no
// other call. A tool that the human interrupts or does not permit reports no
// end, and the next hook event ends its call. The view names the call that has
// run longest. A call makes a stopped view "started", but it does not end a
// wait.
//
// A subagent's call or tool use is no turn of the session. It only sets
// [SessionView.Subagent], with one exception: a tool use of a subagent ends a
// wait, as the sign that the dialog was answered. A wait that began after the
// turn ended then gives "stopped", and any other wait "started".
func (p *Project) applyHeartbeats(views []SessionView) {
	for i := range views {
		v := &views[i]
		if v.SessionID == "" {
			continue
		}
		rec, ok, err := readSessionRecord(p.Root, v.SessionID)
		if err != nil || !ok {
			continue
		}
		loggedSince := v.StateSince
		if !rec.LastActivity.IsZero() {
			v.LastActivity, v.LastTool = rec.LastActivity, rec.LastTool
			if v.State != "closed" && rec.LastActivity.After(v.StateSince) {
				v.showTurn()
				v.State, v.StateSince, v.Message = "started", rec.LastActivity, ""
				v.Waits = ""
			}
		}
		if v.State == "waiting" && rec.SubagentActivity.After(v.StateSince) {
			v.State, v.StateSince, v.Message, v.Waits = "started", rec.SubagentActivity, "", ""
			if v.unprompted {
				v.State = "stopped"
			}
		}
		v.Subagent = subagentView(rec, v.State)
		calls := rec.callsAfter(loggedSince)
		if len(calls) == 0 {
			continue
		}
		longest := longestCall(calls)
		if v.State == "stopped" {
			v.State, v.StateSince, v.Message = "started", longest.Since, ""
			v.showTurn()
		}
		if v.State == "started" {
			v.InTool, v.InToolSince = longest.Tool, longest.Since
		}
	}
}

// longestCall returns the call of calls, which is not empty, that has run
// longest.
func longestCall(calls []RunningCall) RunningCall {
	return slices.MinFunc(calls, func(x, y RunningCall) int { return x.Since.Compare(y.Since) })
}

// subagentView returns what rec holds about the subagents of a session in
// state, nil when no call of a subagent was reported.
func subagentView(rec SessionRecord, state string) *SubagentView {
	if rec.SubagentActivity.IsZero() && len(rec.SubagentCalls) == 0 {
		return nil
	}
	v := &SubagentView{LastActivity: rec.SubagentActivity}
	if len(rec.SubagentCalls) > 0 && state != "closed" && state != "ended" {
		longest := longestCall(rec.SubagentCalls)
		v.InTool, v.InToolSince = longest.Tool, longest.Since
	}
	return v
}

// SessionViews returns the sessions of t, each with its heartbeat applied
// ([Project.applyHeartbeats]) and its prompt marked
// ([Project.fillPromptStates]).
func (p *Project) SessionViews(t *Task) []SessionView {
	views := sessionViews(t)
	p.applyHeartbeats(views)
	p.fillPromptStates(views, t)
	return views
}

// FormatAge writes d in whole seconds below a minute, then as [formatSilent]
// does: "12s", "5m", "1h5m".
func FormatAge(d time.Duration) string {
	if d < time.Minute {
		return fmt.Sprintf("%ds", max(int(d/time.Second), 0))
	}
	return formatSilent(d)
}

// heartbeat returns the record that holds session's heartbeat, zero when it
// has none.
func (p *Project) heartbeat(session string) SessionRecord {
	rec, ok, err := readSessionRecord(p.Root, session)
	if err != nil || !ok {
		return SessionRecord{}
	}
	return rec
}
