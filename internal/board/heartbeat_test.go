package board

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/ditrytus/acs/internal/harness"
)

// sessionState returns the state and heartbeat of the first session on id.
func sessionState(t *testing.T, p *Project, id string) SessionView {
	t.Helper()
	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	task, err := s.Task(id)
	if err != nil {
		t.Fatal(err)
	}
	v := mustTaskView(t, p, s, task, nil)
	if len(v.Sessions) == 0 {
		t.Fatal("the task has no session")
	}
	return v.Sessions[0]
}

func TestTurnStartedFoldsAsRunning(t *testing.T) {
	t.Parallel()
	p := personal(t)
	now := staleClock(p)
	id := staleTask(t, p, "in-progress")
	injectEvent(t, p, "developer", TypeSessionStarted, id, SessionStarted{SessionID: sessionOf(t)})
	*now = now.Add(time.Minute)
	injectEvent(t, p, "developer", TypeSessionStopped, id, SessionStopped{SessionID: sessionOf(t), MessageTail: "done"})
	*now = now.Add(time.Minute)
	turn := *now
	injectEvent(t, p, "developer", TypeSessionTurnStarted, id, SessionTurnStarted{SessionID: sessionOf(t), Text: "next step"})

	v := sessionState(t, p, id)
	if v.State != "started" || !v.StateSince.Equal(turn) || v.Message != "next step" {
		t.Errorf("after a new turn: state %q since %s message %q, want started since %s, next step", v.State, v.StateSince, v.Message, turn)
	}

	*now = now.Add(time.Minute)
	injectEvent(t, p, "developer", TypeSessionStopped, id, SessionStopped{SessionID: sessionOf(t)})
	if v := sessionState(t, p, id); v.State != "stopped" {
		t.Errorf("a stop after the turn: state %q, want stopped", v.State)
	}
}

func TestHeartbeatOverridesAStopButNotAnEnd(t *testing.T) {
	t.Parallel()
	p := personal(t)
	now := staleClock(p)
	id := staleTask(t, p, "in-progress")
	injectEvent(t, p, "developer", TypeSessionStarted, id, SessionStarted{SessionID: sessionOf(t)})
	*now = now.Add(time.Minute)
	injectEvent(t, p, "developer", TypeSessionStopped, id, SessionStopped{SessionID: sessionOf(t)})

	*now = now.Add(time.Minute)
	beat := *now
	if err := p.RecordToolUse(Actor{Name: "developer", Session: sessionOf(t)}, id, "Read", "", ""); err != nil {
		t.Fatal(err)
	}
	v := sessionState(t, p, id)
	if v.State != "started" || !v.LastActivity.Equal(beat) || v.LastTool != "Read" {
		t.Errorf("heartbeat newer than a stop: state %q activity %s tool %q, want started, %s, Read", v.State, v.LastActivity, v.LastTool, beat)
	}

	*now = now.Add(time.Minute)
	injectEvent(t, p, "developer", TypeSessionEnded, id, SessionEnded{SessionID: sessionOf(t), Reason: "exit"})
	v = sessionState(t, p, id)
	if v.State != "ended" || !v.LastActivity.Equal(beat) {
		t.Errorf("heartbeat older than an end: state %q activity %s, want ended, %s", v.State, v.LastActivity, beat)
	}
}

func TestToolUseHookNeverTouchesTheLog(t *testing.T) {
	t.Parallel()
	p := personal(t)
	staleClock(p)
	id := staleTask(t, p, "in-progress")
	before, err := os.Stat(p.Log.Path())
	if err != nil {
		t.Fatal(err)
	}

	env := hookEnv(fullHookEnv(t, p, id, "developer"))
	stdin := []byte(fmt.Sprintf(`{"session_id":%q,"cwd":"/work","tool_name":"Bash"}`, sessionOf(t)))
	for range 3 {
		if _, err := Hook(env, harness.HookToolUse, stdin); err != nil {
			t.Fatal(err)
		}
	}

	after, err := os.Stat(p.Log.Path())
	if err != nil {
		t.Fatal(err)
	}
	if after.Size() != before.Size() || !after.ModTime().Equal(before.ModTime()) {
		t.Errorf("the log changed: %d bytes at %s, then %d bytes at %s", before.Size(), before.ModTime(), after.Size(), after.ModTime())
	}
	rec, ok, err := readSessionRecord(p.Root, sessionOf(t))
	if err != nil || !ok {
		t.Fatalf("no session file: ok %v, err %v", ok, err)
	}
	if rec.Agent != "developer" || rec.Task != id || rec.LastTool != "Bash" || rec.LastActivity.IsZero() {
		t.Errorf("session file = %+v", rec)
	}
	entries, err := os.ReadDir(p.Root + "/" + PromptDir + "/" + SessionRecordDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".tmp-") {
			t.Errorf("a temporary file stayed: %s", e.Name())
		}
	}
}

func TestToolUseKeepsTheSessionRecordsOwnFields(t *testing.T) {
	t.Parallel()
	p := personal(t)
	if err := p.writeSessionRecord(Actor{Name: "developer", Session: sessionOf(t)}, "T-1"); err != nil {
		t.Fatal(err)
	}
	if err := p.RecordToolUse(Actor{Name: "developer", Session: sessionOf(t)}, "T-9", "Edit", "", ""); err != nil {
		t.Fatal(err)
	}
	rec, _, err := readSessionRecord(p.Root, sessionOf(t))
	if err != nil {
		t.Fatal(err)
	}
	if rec.Task != "T-1" || rec.Board != p.Root || rec.LastTool != "Edit" {
		t.Errorf("record = %+v, want the task and board it had, and the tool", rec)
	}
}

func TestPruneSessionRecordsRemovesTheFileOfAnEndedSession(t *testing.T) {
	t.Parallel()
	p := personal(t)
	id := staleTask(t, p, "in-progress")
	injectEvent(t, p, "developer", TypeSessionStarted, id, SessionStarted{SessionID: "s-gone"})
	injectEvent(t, p, "developer", TypeSessionEnded, id, SessionEnded{SessionID: "s-gone"})
	injectEvent(t, p, "developer", TypeSessionStarted, id, SessionStarted{SessionID: sessionOf(t) + "-live"})
	for _, session := range []string{"s-gone", sessionOf(t) + "-live"} {
		if err := p.RecordToolUse(Actor{Name: "developer", Session: session}, id, "Read", "", ""); err != nil {
			t.Fatal(err)
		}
	}
	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	removed, err := p.PruneSessionRecords(s)
	if err != nil {
		t.Fatal(err)
	}
	if len(removed) != 1 || removed[0] != "s-gone.json" {
		t.Errorf("removed = %v, want only s-gone.json", removed)
	}
}

func TestHeartbeatKeepsATaskFromGoingStale(t *testing.T) {
	t.Parallel()
	p := personal(t)
	now := staleClock(p)
	id := staleTask(t, p, "in-progress")
	injectEvent(t, p, "developer", TypeSessionStarted, id, SessionStarted{SessionID: sessionOf(t)})
	injectEvent(t, p, "developer", TypeSessionStopped, id, SessionStopped{SessionID: sessionOf(t)})
	*now = now.Add(25 * time.Minute)

	stale := func() (StaleView, bool) {
		s, err := p.State()
		if err != nil {
			t.Fatal(err)
		}
		views, _ := mustStale(t, p, s, *now)
		if len(views) == 0 {
			return StaleView{}, false
		}
		return views[0], true
	}
	if v, ok := stale(); !ok || v.Session != "idle" {
		t.Fatalf("no heartbeat after the stop: stale %v, %+v; want stale and idle", ok, v)
	}

	// The session works in a turn that never recorded a turn-started event.
	*now = now.Add(20 * time.Minute)
	if err := p.RecordToolUse(Actor{Name: "developer", Session: sessionOf(t)}, id, "Grep", "", ""); err != nil {
		t.Fatal(err)
	}
	*now = now.Add(5 * time.Minute)
	if _, ok := stale(); ok {
		t.Error("a heartbeat 5 minutes ago: the task is stale")
	}

	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	if got := mustTaskView(t, p, s, s.Tasks[id], nil).Stale; got != nil {
		t.Errorf("task view carries Stale %+v for a task that runs tools", got)
	}
	if got := mustNeedsYouView(t, p, s).Silent; len(got) != 0 {
		t.Errorf("needs view lists %+v as silent", got)
	}
}

func TestStaleTaskIsInTheViewAndUnderSilent(t *testing.T) {
	t.Parallel()
	p := personal(t)
	now := staleClock(p)
	id := staleTask(t, p, "in-progress")
	injectEvent(t, p, "developer", TypeSessionStarted, id, SessionStarted{SessionID: sessionOf(t)})
	last := *now
	injectEvent(t, p, "developer", TypeSessionStopped, id, SessionStopped{SessionID: sessionOf(t)})
	*now = now.Add(25 * time.Minute)

	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	v := mustTaskView(t, p, s, s.Tasks[id], nil)
	if v.Stale == nil || v.Stale.Session != "idle" || !v.Stale.Since.Equal(last) {
		t.Errorf("task view Stale = %+v, want idle since %s", v.Stale, last)
	}
	silent := mustNeedsYouView(t, p, s).Silent
	if len(silent) != 1 || silent[0].ID != id || silent[0].Agent != "developer" || silent[0].State != "idle" {
		t.Errorf("Silent = %+v, want the task, developer, idle", silent)
	}
	if got := mustWorkflowCounts(t, p, s)[s.Tasks[id].Workflow].NeedsYou; got != 1 {
		t.Errorf("the workflow's need-you count = %d, want 1", got)
	}
}
