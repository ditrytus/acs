package board

import (
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/ditrytus/acs/internal/harness"
)

func runningToolFixture(t *testing.T) (p *Project, now *time.Time, id string) {
	t.Helper()
	p = personal(t)
	now = staleClock(p)
	id = staleTask(t, p, "in-progress")
	injectEvent(t, p, "developer", TypeSessionStarted, id, SessionStarted{SessionID: sessionOf(t)})
	*now = now.Add(time.Minute)
	injectEvent(t, p, "developer", TypeSessionTurnStarted, id, SessionTurnStarted{SessionID: sessionOf(t), Text: "go"})
	*now = now.Add(time.Minute)
	return p, now, id
}

func toolHook(t *testing.T, p *Project, id string, kind harness.HookKind, tool, call string) {
	t.Helper()
	a := Actor{Name: "developer", Session: sessionOf(t)}
	var err error
	if kind == harness.HookToolStart {
		err = p.RecordToolStart(a, id, tool, call, "")
	} else {
		err = p.RecordToolUse(a, id, tool, call, "")
	}
	if err != nil {
		t.Fatal(err)
	}
}

func TestToolStartShowsTheToolUntilItEnds(t *testing.T) {
	t.Parallel()
	p, now, id := runningToolFixture(t)
	start := *now
	toolHook(t, p, id, harness.HookToolStart, "Bash", "")

	v := sessionState(t, p, id)
	if v.State != "started" || v.InTool != "Bash" || !v.InToolSince.Equal(start) || !v.LastActivity.IsZero() {
		t.Errorf("after a tool start: state %q in %q since %s activity %s", v.State, v.InTool, v.InToolSince, v.LastActivity)
	}

	*now = now.Add(time.Minute)
	toolHook(t, p, id, harness.HookToolUse, "Bash", "")
	if v := sessionState(t, p, id); v.InTool != "" || !v.InToolSince.IsZero() {
		t.Errorf("after the tool ends: in %q since %s, want neither", v.InTool, v.InToolSince)
	}
}

func TestToolStartDoesNotEndAWait(t *testing.T) {
	t.Parallel()
	p, now, id := runningToolFixture(t)
	injectEvent(t, p, "developer", TypeSessionWaiting, id, SessionWaiting{SessionID: sessionOf(t), Message: "may I"})
	*now = now.Add(time.Second)
	toolHook(t, p, id, harness.HookToolStart, "Bash", "")

	if v := sessionState(t, p, id); v.State != "waiting" || v.InTool != "" {
		t.Errorf("state %q in %q, want waiting and no tool", v.State, v.InTool)
	}
	s := mustState(t, p)
	task, err := s.Task(id)
	if err != nil {
		t.Fatal(err)
	}
	if !p.Waits(task) {
		t.Error("the task does not wait any more")
	}
}

// A tool that the human interrupts, or does not permit, reports no end.
func TestAToolWithNoEndIsOverAtTheNextHookEvent(t *testing.T) {
	t.Parallel()
	for name, next := range map[string]string{"a stop": TypeSessionStopped, "a new turn": TypeSessionTurnStarted} {
		t.Run(name, func(t *testing.T) {
			p, now, id := runningToolFixture(t)
			toolHook(t, p, id, harness.HookToolStart, "Bash", "")
			*now = now.Add(time.Minute)
			var data any = SessionStopped{SessionID: sessionOf(t)}
			if next == TypeSessionTurnStarted {
				data = SessionTurnStarted{SessionID: sessionOf(t), Text: "again"}
			}
			injectEvent(t, p, "developer", next, id, data)
			if v := sessionState(t, p, id); v.InTool != "" {
				t.Errorf("in %q, want no tool", v.InTool)
			}
		})
	}
}

func TestAToolStartAfterAStopIsATurn(t *testing.T) {
	t.Parallel()
	p, now, id := runningToolFixture(t)
	injectEvent(t, p, "developer", TypeSessionStopped, id, SessionStopped{SessionID: sessionOf(t)})
	*now = now.Add(time.Minute)
	toolHook(t, p, id, harness.HookToolStart, "Bash", "")

	if v := sessionState(t, p, id); v.State != "started" || v.InTool != "Bash" {
		t.Errorf("state %q in %q, want started in Bash", v.State, v.InTool)
	}
	*now = now.Add(24 * time.Hour)
	if stale, _ := mustStale(t, p, mustState(t, p), *now); len(stale) != 0 {
		t.Errorf("a task whose session runs a tool is stale: %+v", stale)
	}
	err := p.RecordHook(Actor{Name: "developer", Session: sessionOf(t)}, id, harness.HookTurnStart, harness.HookData{SessionID: sessionOf(t), Prompt: "later"})
	if err != nil {
		t.Fatal(err)
	}
	events := mustState(t, p).events
	if got := events[len(events)-1].ShortType(); got != TypeSessionPromptQueued {
		t.Errorf("a prompt during the tool records %s, want %s", got, TypeSessionPromptQueued)
	}
}

func TestHeartbeatFileWithNoRunningToolReadsAsBefore(t *testing.T) {
	t.Parallel()
	p, now, id := runningToolFixture(t)
	toolHook(t, p, id, harness.HookToolUse, "Read", "")
	old := `{"agent":"developer","board":"` + p.Root + `","task":"` + id + `","name":"t","last_activity":"` +
		now.Format(time.RFC3339Nano) + `","last_tool":"Read"}`
	if err := os.WriteFile(sessionRecordPath(p.Root, sessionOf(t)), []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	v := sessionState(t, p, id)
	if v.State != "started" || v.LastTool != "Read" || !v.LastActivity.Equal(*now) || v.InTool != "" {
		t.Errorf("state %q tool %q activity %s in %q", v.State, v.LastTool, v.LastActivity, v.InTool)
	}
}

func TestTheToolHooksSetAndClearTheMark(t *testing.T) {
	t.Parallel()
	for _, end := range []harness.HookKind{harness.HookToolUse, harness.HookToolFailure} {
		t.Run(string(end), func(t *testing.T) {
			p, id, env := permissionWaitBoard(t)
			stdin := fmt.Sprintf(`{"session_id":%q,"tool_name":"Bash"}`, sessionOf(t))

			mustHook(t, env, harness.HookToolStart, stdin)
			if v := sessionState(t, p, id); v.InTool != "Bash" {
				t.Fatalf("after %s: in %q, want Bash", harness.HookToolStart, v.InTool)
			}
			mustHook(t, env, end, stdin)
			if v := sessionState(t, p, id); v.InTool != "" || v.LastTool != "Bash" {
				t.Errorf("after %s: in %q, last tool %q, want none and Bash", end, v.InTool, v.LastTool)
			}
		})
	}
}

func TestTheEndOfOneParallelCallKeepsTheMarkOfTheOther(t *testing.T) {
	p, now, id := runningToolFixture(t)
	first := *now
	toolHook(t, p, id, harness.HookToolStart, "Bash", "c1")
	*now = now.Add(time.Second)
	toolHook(t, p, id, harness.HookToolStart, "Read", "c2")
	*now = now.Add(time.Second)

	toolHook(t, p, id, harness.HookToolUse, "Bash", "c1")
	if v := sessionState(t, p, id); v.InTool != "Read" || !v.InToolSince.Equal(first.Add(time.Second)) {
		t.Errorf("after the end of c1: in %q since %s, want Read since %s", v.InTool, v.InToolSince, first.Add(time.Second))
	}
	toolHook(t, p, id, harness.HookToolUse, "Read", "c2")
	if v := sessionState(t, p, id); v.InTool != "" {
		t.Errorf("after both ended: in %q, want none", v.InTool)
	}
}

func TestTheViewNamesTheCallThatRunsLongest(t *testing.T) {
	p, now, id := runningToolFixture(t)
	first := *now
	toolHook(t, p, id, harness.HookToolStart, "Bash", "c1")
	*now = now.Add(time.Minute)
	toolHook(t, p, id, harness.HookToolStart, "Read", "c2")

	if v := sessionState(t, p, id); v.InTool != "Bash" || !v.InToolSince.Equal(first) {
		t.Errorf("in %q since %s, want Bash since %s", v.InTool, v.InToolSince, first)
	}
}

func TestACallInsideASubagentDoesNotEndTheMarkOfTheCallThatStartedIt(t *testing.T) {
	p, now, id := runningToolFixture(t)
	toolHook(t, p, id, harness.HookToolStart, "Agent", "outer")
	*now = now.Add(time.Second)
	toolHook(t, p, id, harness.HookToolStart, "Grep", "inner")
	*now = now.Add(time.Second)
	toolHook(t, p, id, harness.HookToolUse, "Grep", "inner")

	if v := sessionState(t, p, id); v.InTool != "Agent" {
		t.Errorf("in %q, want Agent", v.InTool)
	}
}

func TestAnEndWithNoCallIDEndsTheOldestCallOfThatTool(t *testing.T) {
	p, now, id := runningToolFixture(t)
	toolHook(t, p, id, harness.HookToolStart, "Bash", "")
	*now = now.Add(time.Second)
	toolHook(t, p, id, harness.HookToolStart, "Read", "")
	*now = now.Add(time.Second)
	toolHook(t, p, id, harness.HookToolUse, "Bash", "")

	if v := sessionState(t, p, id); v.InTool != "Read" {
		t.Errorf("in %q, want Read", v.InTool)
	}
}

func TestAHeartbeatFileWithOneMarkAndNoCallListIsRead(t *testing.T) {
	p, now, id := runningToolFixture(t)
	toolHook(t, p, id, harness.HookToolUse, "Read", "")
	start := *now
	old := `{"agent":"developer","board":"` + p.Root + `","task":"` + id + `","name":"t","running_tool":"Bash","running_since":"` +
		start.Format(time.RFC3339Nano) + `"}`
	if err := os.WriteFile(sessionRecordPath(p.Root, sessionOf(t)), []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	if v := sessionState(t, p, id); v.InTool != "Bash" || !v.InToolSince.Equal(start) {
		t.Errorf("in %q since %s, want Bash since %s", v.InTool, v.InToolSince, start)
	}

	*now = now.Add(time.Second)
	toolHook(t, p, id, harness.HookToolStart, "Read", "c2")
	toolHook(t, p, id, harness.HookToolUse, "Bash", "c9")
	if v := sessionState(t, p, id); v.InTool != "Read" {
		t.Errorf("after a new call and the end of the old mark: in %q, want Read", v.InTool)
	}
}

func TestAPromptAfterAnInterruptEndsEveryMarkAndAQueuedPromptEndsNone(t *testing.T) {
	for name, tc := range map[string]struct{ turn, want string }{
		"a queued prompt":     {"turn-1", "Bash"},
		"an interrupted turn": {"turn-2", ""},
	} {
		t.Run(name, func(t *testing.T) {
			p, now, id := runningToolFixture(t)
			a := Actor{Name: "developer", Session: sessionOf(t)}
			err := p.RecordHook(a, id, harness.HookTurnStart, harness.HookData{SessionID: sessionOf(t), Prompt: "go", TurnID: "turn-1"})
			if err != nil {
				t.Fatal(err)
			}
			*now = now.Add(time.Second)
			toolHook(t, p, id, harness.HookToolStart, "Bash", "c1")
			toolHook(t, p, id, harness.HookToolStart, "Read", "c2")
			*now = now.Add(time.Second)
			err = p.RecordHook(a, id, harness.HookTurnStart, harness.HookData{SessionID: sessionOf(t), Prompt: "next", TurnID: tc.turn})
			if err != nil {
				t.Fatal(err)
			}
			if got := p.heartbeat(sessionOf(t)).calls(); (tc.want == "") != (len(got) == 0) {
				t.Errorf("marks in the heartbeat file: %+v", got)
			}
			if v := sessionState(t, p, id); v.InTool != tc.want {
				t.Errorf("in %q, want %q", v.InTool, tc.want)
			}
		})
	}
}

func TestParallelHooksOfOneSessionLoseNoCall(t *testing.T) {
	p, _, id := runningToolFixture(t)
	a := Actor{Name: "developer", Session: sessionOf(t)}
	const n = 20
	var wg sync.WaitGroup
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			call := fmt.Sprintf("c%d", i)
			if err := p.RecordToolStart(a, id, "Bash", call, ""); err != nil {
				t.Error(err)
			}
			if err := p.RecordToolUse(a, id, "Bash", call, ""); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if got := p.heartbeat(sessionOf(t)).calls(); len(got) != 0 {
		t.Errorf("calls left after every call ended: %+v", got)
	}
}

// A call that never reported its end must not hide that the session runs a
// later call: both readers ask for calls newer than the session's state.
func TestACallOfAnEarlierTurnDoesNotMakeALaterCallLookOld(t *testing.T) {
	p, now, id := runningToolFixture(t)
	toolHook(t, p, id, harness.HookToolStart, "Bash", "c0")
	*now = now.Add(time.Minute)
	injectEvent(t, p, "developer", TypeSessionStopped, id, SessionStopped{SessionID: sessionOf(t)})
	*now = now.Add(time.Minute)
	toolHook(t, p, id, harness.HookToolStart, "Read", "c2")

	*now = now.Add(24 * time.Hour)
	if stale, _ := mustStale(t, p, mustState(t, p), *now); len(stale) != 0 {
		t.Errorf("a session that runs a call is stale: %+v", stale)
	}
	a := Actor{Name: "developer", Session: sessionOf(t)}
	if err := p.RecordHook(a, id, harness.HookTurnStart, harness.HookData{SessionID: sessionOf(t), Prompt: "later"}); err != nil {
		t.Fatal(err)
	}
	events := mustState(t, p).events
	if got := events[len(events)-1].ShortType(); got != TypeSessionPromptQueued {
		t.Errorf("a prompt during the call records %s, want %s", got, TypeSessionPromptQueued)
	}
}

func TestAPromptThatStartsATurnEndsTheCallsOfTheEarlierTurn(t *testing.T) {
	p, now, id := runningToolFixture(t)
	toolHook(t, p, id, harness.HookToolStart, "Bash", "c0")
	*now = now.Add(time.Minute)
	injectEvent(t, p, "developer", TypeSessionStopped, id, SessionStopped{SessionID: sessionOf(t)})
	*now = now.Add(time.Minute)
	a := Actor{Name: "developer", Session: sessionOf(t)}
	if err := p.RecordHook(a, id, harness.HookTurnStart, harness.HookData{SessionID: sessionOf(t), Prompt: "next"}); err != nil {
		t.Fatal(err)
	}
	if got := p.heartbeat(sessionOf(t)).calls(); len(got) != 0 {
		t.Errorf("calls after a new turn: %+v", got)
	}
}
