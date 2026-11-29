package board

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// RecordToolUse writes the heartbeat of a's session: the time of now, and
// the name of the tool the session just used, into the session's own
// [SessionRecord] file. It clears the mark of a running tool
// ([Project.RecordToolStart]). It never takes the log's lock and never appends to
// the log, because a session makes a tool call very often. The file is
// replaced with a rename, so a reader never sees half of it. A record that
// already exists keeps its own fields; with none, RecordToolUse writes one
// the way [Project.writeSessionRecord] does. a.Session empty does nothing.
func (p *Project) RecordToolUse(a Actor, task, tool string) error {
	return p.writeHeartbeat(a, task, func(rec *SessionRecord, now time.Time) {
		rec.LastActivity, rec.LastTool = now, tool
		rec.RunningTool, rec.RunningSince = "", time.Time{}
	})
}

// RecordToolStart marks in the heartbeat of a's session that the tool runs
// since now. It leaves the last tool use as it is, so a session that waits
// continues to wait. Like [Project.RecordToolUse], it never appends to the
// log. An empty tool does nothing.
func (p *Project) RecordToolStart(a Actor, task, tool string) error {
	if tool == "" {
		return nil
	}
	return p.writeHeartbeat(a, task, func(rec *SessionRecord, now time.Time) {
		rec.RunningTool, rec.RunningSince = tool, now
	})
}

func (p *Project) writeHeartbeat(a Actor, task string, set func(*SessionRecord, time.Time)) error {
	if a.Session == "" {
		return nil
	}
	dir := filepath.Join(p.Root, PromptDir, SessionRecordDir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if err := ensureIgnored(p.Root, PromptDir); err != nil {
		return err
	}
	rec, ok, err := readSessionRecord(p.Root, a.Session)
	if err != nil || !ok {
		rec = SessionRecord{Agent: a.Name, Board: p.Root, Task: task, Name: p.Config.Name}
	}
	set(&rec, p.Log.Now())
	data, err := json.Marshal(rec)
	if err != nil {
		return err
	}
	return writeFileAtomic(dir, sessionRecordPath(p.Root, a.Session), data)
}

// Waits reports whether the session that last reported a wait on t still
// waits: t carries the mark ([Task.WaitingSince]), and the session used no
// tool since.
func (p *Project) Waits(t *Task) bool {
	if t.WaitingSince.IsZero() {
		return false
	}
	return t.WaitingSession == "" || !p.heartbeat(t.WaitingSession).After(t.WaitingSince)
}

// applyHeartbeats sets [SessionView.LastActivity], [SessionView.LastTool],
// [SessionView.InTool] and [SessionView.InToolSince] of each of views from its
// session's heartbeat file. A tool use newer than the view's own state means
// the session is at work, whatever that state says: a tool call proves a turn.
// The view is then "started", since the time of the tool use. A closed session
// stays closed.
//
// A running tool counts only when it started after the view's state, because
// a tool that the human interrupts or does not permit reports no end. It makes
// a stopped view "started", but it does not end a wait.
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
		if !rec.LastActivity.IsZero() {
			v.LastActivity, v.LastTool = rec.LastActivity, rec.LastTool
			if v.State != "closed" && rec.LastActivity.After(v.StateSince) {
				v.State, v.StateSince, v.Message = "started", rec.LastActivity, ""
				v.Waits = ""
			}
		}
		if rec.RunningTool == "" || !rec.RunningSince.After(v.StateSince) {
			continue
		}
		if v.State == "stopped" {
			v.State, v.StateSince, v.Message = "started", rec.RunningSince, ""
		}
		if v.State == "started" {
			v.InTool, v.InToolSince = rec.RunningTool, rec.RunningSince
		}
	}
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

// heartbeat returns the time of session's last tool use, zero when it has
// none.
func (p *Project) heartbeat(session string) time.Time {
	rec, ok, err := readSessionRecord(p.Root, session)
	if err != nil || !ok {
		return time.Time{}
	}
	return rec.LastActivity
}

// runningSince returns the start of the tool that session's heartbeat marks as
// running, zero when it marks none.
func (p *Project) runningSince(session string) time.Time {
	rec, ok, err := readSessionRecord(p.Root, session)
	if err != nil || !ok {
		return time.Time{}
	}
	return rec.RunningSince
}
