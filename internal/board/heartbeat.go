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
// [SessionRecord] file. It never takes the log's lock and never appends to
// the log, because a session makes a tool call very often. The file is
// replaced with a rename, so a reader never sees half of it. A record that
// already exists keeps its own fields; with none, RecordToolUse writes one
// the way [Project.writeSessionRecord] does. a.Session empty does nothing.
func (p *Project) RecordToolUse(a Actor, task, tool string) error {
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
	rec.LastActivity, rec.LastTool = p.Log.Now(), tool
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

// applyHeartbeats sets [SessionView.LastActivity] and [SessionView.LastTool]
// of each of views from its session's heartbeat file. A heartbeat newer than
// the view's own state means the session is at work, whatever that state
// says: a tool call proves a turn. The view is then "started", since the
// heartbeat's time. A closed session stays closed, and a heartbeat that is
// not newer than the state changes nothing.
func (p *Project) applyHeartbeats(views []SessionView) {
	for i := range views {
		v := &views[i]
		if v.SessionID == "" {
			continue
		}
		rec, ok, err := readSessionRecord(p.Root, v.SessionID)
		if err != nil || !ok || rec.LastActivity.IsZero() {
			continue
		}
		v.LastActivity, v.LastTool = rec.LastActivity, rec.LastTool
		if v.State != "closed" && rec.LastActivity.After(v.StateSince) {
			v.State, v.StateSince, v.Message = "started", rec.LastActivity, ""
			v.Waits = ""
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
