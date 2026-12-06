package board

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// SessionRecordDir is the directory, relative to [PromptDir], where a
// session started with its environment present records itself: one
// [SessionRecord] file named after its own harness session ID. A reader of
// the directory skips each name that [SessionIDFromRecordName] refuses, such
// as the temporary file of a write in progress.
const SessionRecordDir = "sessions"

// sessionRecordSuffix ends the name of each [SessionRecord] file.
const sessionRecordSuffix = ".json"

// SessionIDFromRecordName returns the session ID in name, the name of a file
// in [SessionRecordDir]. ok is false when name does not end in .json, such as
// the temporary file of a write in progress.
func SessionIDFromRecordName(name string) (session string, ok bool) {
	return strings.CutSuffix(name, sessionRecordSuffix)
}

// SessionRecordsDir returns [SessionRecordDir] of the project at root.
func SessionRecordsDir(root string) string {
	return filepath.Join(root, PromptDir, SessionRecordDir)
}

// A SessionRecord is what a session's SessionStart hook writes about
// itself while its environment (ACS_BOARD, ACS_AGENT, and ACS_TASK if it
// runs on a task) is present, so that a later hook of the same session,
// resumed by hand with none of that environment, can still find out who it
// is. Board is the ACS_BOARD value the session actually started with, an
// absolute path a later hook loads directly, rather than whatever directory
// a walk from its own cwd happens to land on first — the two need not agree
// once a worktree moves, or is reached through a different path than the
// one the session started from. Name is the project's own [Config.Name],
// kept only so a hook that must give up on Board itself (the record names a
// project that no longer loads) can still say which project it meant.
//
// LastActivity and LastTool are the session's heartbeat: the time of the
// session's last tool use, and the name of that tool ([Project.RecordToolUse]).
// RunningCalls lists the tool calls that started and reported no end
// ([Project.RecordToolStart]). RunningTool and RunningSince repeat the call
// that has run longest. A file with RunningTool and no RunningCalls lists one
// call ([SessionRecord.calls]). The heartbeat fields share the file because it
// is the one per-session file under [SessionRecordDir]; the log never holds
// them.
//
// SubagentActivity and SubagentCalls are the same for the calls that the
// harness labels as a subagent's. They are kept apart, because such a call says
// nothing about the turn of the session.
type SessionRecord struct {
	Agent        string        `json:"agent"`
	Board        string        `json:"board"`
	Task         string        `json:"task,omitempty"`
	Name         string        `json:"name"`
	LastActivity time.Time     `json:"last_activity,omitzero"`
	LastTool     string        `json:"last_tool,omitempty"`
	RunningTool  string        `json:"running_tool,omitempty"`
	RunningSince time.Time     `json:"running_since,omitzero"`
	RunningCalls []RunningCall `json:"running_calls,omitempty"`

	SubagentActivity time.Time     `json:"subagent_activity,omitzero"`
	SubagentCalls    []RunningCall `json:"subagent_calls,omitempty"`
}

// A RunningCall is one tool call of a session that started and reported no end.
// ID is the harness's own ID of the call; it is empty when the harness gives
// none. Subagent is the harness's ID of the subagent that makes the call, empty
// for a call of the session's own.
type RunningCall struct {
	ID    string    `json:"id,omitempty"`
	Tool  string    `json:"tool"`
	Since time.Time `json:"since"`

	Subagent string `json:"subagent,omitempty"`
}

// calls returns the running calls of r. A file with one mark and no call list
// gives that one mark as a call.
func (r SessionRecord) calls() []RunningCall {
	if len(r.RunningCalls) > 0 || r.RunningTool == "" {
		return r.RunningCalls
	}
	return []RunningCall{{Tool: r.RunningTool, Since: r.RunningSince}}
}

// callsAfter returns the running calls of r that started after t.
func (r SessionRecord) callsAfter(t time.Time) []RunningCall {
	return slices.DeleteFunc(slices.Clone(r.calls()), func(c RunningCall) bool {
		return !c.Since.After(t)
	})
}

// setCalls stores calls in r, with the call that has run longest in
// RunningTool and RunningSince.
func (r *SessionRecord) setCalls(calls []RunningCall) {
	r.RunningCalls = calls
	r.RunningTool, r.RunningSince = "", time.Time{}
	for _, c := range calls {
		if r.RunningSince.IsZero() || c.Since.Before(r.RunningSince) {
			r.RunningTool, r.RunningSince = c.Tool, c.Since
		}
	}
}

// subagentAfter reports whether a subagent of r used or started a tool after t.
func (r SessionRecord) subagentAfter(t time.Time) bool {
	return r.SubagentActivity.After(t) || slices.ContainsFunc(r.SubagentCalls, func(c RunningCall) bool { return c.Since.After(t) })
}

// lastToolUse returns the time of the last tool use of the session or of one of
// its subagents.
func (r SessionRecord) lastToolUse() time.Time {
	if r.SubagentActivity.After(r.LastActivity) {
		return r.SubagentActivity
	}
	return r.LastActivity
}

// endCall removes from r the session's own call that a tool end reports
// ([withoutCall]).
func (r *SessionRecord) endCall(id, tool string) {
	r.setCalls(withoutCall(r.calls(), "", id, tool))
}

// withoutCall returns calls without the one that a tool end reports: the call
// with id. When id is empty, it removes the oldest call of tool that subagent
// makes. When no call has id, it removes the oldest such call that has no ID:
// the call that a file with one mark and no call list gives.
func withoutCall(calls []RunningCall, subagent, id, tool string) []RunningCall {
	calls = slices.Clone(calls)
	at := -1
	if id != "" {
		at = slices.IndexFunc(calls, func(c RunningCall) bool { return c.ID == id })
	}
	if at < 0 {
		at = slices.IndexFunc(calls, func(c RunningCall) bool {
			return c.Subagent == subagent && c.Tool == tool && (id == "" || c.ID == "")
		})
	}
	if at >= 0 {
		calls = slices.Delete(calls, at, at+1)
	}
	return calls
}

// sessionRecordPath returns the file that records session under root, an
// existing project's own root.
func sessionRecordPath(root, session string) string {
	return filepath.Join(SessionRecordsDir(root), session+sessionRecordSuffix)
}

// readSessionRecord returns the [SessionRecord] stored under root for
// session. ok is false, with no error, when session is empty or has none
// stored: a session no version of acs ever started with its environment
// present, or one whose record [Project.removeSessionRecord] already
// cleared.
func readSessionRecord(root, session string) (rec SessionRecord, ok bool, err error) {
	if session == "" {
		return SessionRecord{}, false, nil
	}
	data, err := os.ReadFile(sessionRecordPath(root, session))
	if errors.Is(err, os.ErrNotExist) {
		return SessionRecord{}, false, nil
	}
	if err != nil {
		return SessionRecord{}, false, err
	}
	if err := json.Unmarshal(data, &rec); err != nil {
		return SessionRecord{}, false, err
	}
	return rec, true, nil
}

// findRecordedSession returns the [SessionRecord] for session. With boardDir
// set, it reads the record of the project that [FindRoot] gives for it.
// Without it, it reads the record of the project above cwd, the hook's own,
// and when that has none, the record of the board that the session index
// names. ok is false, with no error, when neither has a record: a session
// that no version of acs started with its environment present, the case
// [Hook] must stay quiet for.
func findRecordedSession(getenv func(string) string, boardDir, cwd, session string) (rec SessionRecord, ok bool, err error) {
	if session == "" {
		return SessionRecord{}, false, nil
	}
	seed := boardDir
	if seed == "" {
		seed = cwd
	}
	root, err := FindRoot(seed, getenv)
	if err == nil {
		if rec, ok, err = readSessionRecord(root, session); err != nil || ok {
			return rec, ok, err
		}
	}
	if boardDir != "" {
		return SessionRecord{}, false, nil
	}
	if root, ok := indexedBoardRoot(session); ok {
		return readSessionRecord(root, session)
	}
	return SessionRecord{}, false, nil
}

// writeSessionRecord stores a's own [SessionRecord] under p.Root, keyed by
// a.Session: Agent is a.Name, Board is p.Root, Task is the caller's own
// ACS_TASK (empty for a project session), and Name is [Config.Name]. It
// does nothing when a.Session is empty: there is no session for a later
// hook to ever look this up by.
func (p *Project) writeSessionRecord(a Actor, task string) error {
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
	rec := SessionRecord{Agent: a.Name, Board: p.Root, Task: task, Name: p.Config.Name}
	data, err := json.Marshal(rec)
	if err != nil {
		return err
	}
	if err := os.WriteFile(sessionRecordPath(p.Root, a.Session), data, 0o644); err != nil {
		return err
	}
	p.indexSession(a.Session)
	return nil
}

// removeSessionRecord removes the [SessionRecord] of session under p.Root
// and the session's entry of the session index. A missing one is no error.
// [Project.recordSessionEnd] calls it after the SessionEnd hook records its
// event, so that a session resumed by hand after this point finds none and
// stays quiet, the same as one that acs never started. An empty session does
// nothing.
func (p *Project) removeSessionRecord(session string) error {
	if session == "" {
		return nil
	}
	_ = os.Remove(sessionRecordPath(p.Root, session) + heartbeatLockSuffix)
	if err := os.Remove(sessionRecordPath(p.Root, session)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return p.unindexSession(session)
}

// PruneSessionRecords finds every [SessionRecord] under [SessionRecordDir]
// whose session ended or whose window closed, and that did not start again
// after that. The SessionEnd hook should have removed such a record already,
// so one still on disk only means its session ended without ever reaching
// that point — a crash, a kill, a machine that slept between the event and
// the file. It removes each one unless [Project.KeepsStaleRecords], and
// returns the file names of the stale records, in directory order, the way
// [Project.PruneWaitRecords] does for its own records, for `acs check` to
// report them the same way. Unless [Project.KeepsStaleRecords], it also adds
// each record of this board that is not stale to the session index, so that a
// session whose record is older than the index can be resumed.
func (p *Project) PruneSessionRecords(s *State) ([]string, error) {
	dir := SessionRecordsDir(p.Root)
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	ended, err := finishedSessionIDs(s)
	if err != nil {
		return nil, err
	}
	keep := p.KeepsStaleRecords()
	var stale []string
	for _, entry := range entries {
		session, isRecord := SessionIDFromRecordName(entry.Name())
		if entry.IsDir() || !isRecord {
			continue
		}
		if !ended[session] {
			if !keep {
				p.indexKeptRecord(session)
			}
			continue
		}
		if !keep {
			if err := p.removeSessionRecord(session); err != nil {
				return nil, err
			}
		}
		stale = append(stale, entry.Name())
	}
	return stale, nil
}

// indexKeptRecord adds session to the session index when its record names
// this board. A record of a copy of a board names the original.
func (p *Project) indexKeptRecord(session string) {
	if rec, ok, err := readSessionRecord(p.Root, session); err == nil && ok && rec.Board == p.Root {
		p.indexSession(session)
	}
}

// finishedSessionIDs returns the ID of every session of s that did not start
// again after it finished: its last session.started or session.ended event is
// an end, or the backend session of its latest start closed.
func finishedSessionIDs(s *State) (map[string]bool, error) {
	ended := map[string]bool{}
	lastStart := map[string]time.Time{}
	events, err := s.Events()
	if err != nil {
		return nil, err
	}
	for _, e := range events {
		switch e.ShortType() {
		case TypeSessionStarted:
			var d SessionStarted
			if err := e.DecodeData(&d); err != nil || d.SessionID == "" {
				continue
			}
			lastStart[d.SessionID] = e.Time
			delete(ended, d.SessionID)
		case TypeSessionEnded:
			var d SessionEnded
			if err := e.DecodeData(&d); err != nil || d.SessionID == "" {
				continue
			}
			ended[d.SessionID] = true
		}
	}
	// lastStart covers the whole log: a session can start again under another
	// task or agent than the one whose window closed.
	for _, id := range s.Order {
		hooks := map[string][]*hookSession{}
		for _, h := range s.Tasks[id].hooks.sessions() {
			hooks[h.agent] = append(hooks[h.agent], h)
		}
		spawns := map[string][]*spawnRecord{}
		taskEvents, err := s.Tasks[id].Events()
		if err != nil {
			return nil, err
		}
		for _, sp := range spawnRecords(taskEvents) {
			spawns[sp.Agent] = append(spawns[sp.Agent], sp)
		}
		for agent, own := range hooks {
			for i, sp := range matchLatestStarts(own, spawns[agent]) {
				session := own[i].id
				if sp != nil && sp.Closed && session != "" && !sp.closedAt.Before(lastStart[session]) {
					ended[session] = true
				}
			}
		}
	}
	return ended, nil
}
