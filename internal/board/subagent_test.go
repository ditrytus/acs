package board

import (
	"strings"
	"testing"
	"time"

	"github.com/ditrytus/acs/internal/harness"
)

// helperHarness is a second adapter, with its own words for a tool call: its
// input is the tool's name, and "helper:Tool" for a call of a subagent. A
// harness that marks no call is the same adapter with marks false.
type helperHarness struct {
	harness.Harness
	marks bool
}

func (h helperHarness) ParseHook(_ harness.HookKind, stdin []byte) (harness.HookData, error) {
	data := harness.HookData{ToolName: string(stdin)}
	if helper, tool, ok := strings.Cut(string(stdin), ":"); ok {
		data.ToolName = tool
		if h.marks {
			data.SubagentID = helper
		}
	}
	return data, nil
}

type subagentFixture struct {
	t    *testing.T
	p    *Project
	now  *time.Time
	task string
	a    Actor
}

// stoppedSession is a developer session whose turn ended with the subagent
// "h1" in the background.
func stoppedSession(t *testing.T) subagentFixture {
	t.Helper()
	p := personal(t)
	now := staleClock(p)
	f := subagentFixture{t: t, p: p, now: now, task: staleTask(t, p, "in-progress"), a: Actor{Name: "developer", Session: sessionOf(t)}}
	f.hook(harness.HookSessionStart, harness.HookData{})
	f.hook(harness.HookTurnStart, harness.HookData{Prompt: "go"})
	f.stop(harness.BackgroundWork{Kind: harness.WorkSubagent, ID: "h1"})
	return f
}

func (f subagentFixture) hook(kind harness.HookKind, data harness.HookData) {
	f.t.Helper()
	*f.now = f.now.Add(time.Minute)
	data.SessionID = f.a.Session
	if err := f.p.RecordHook(f.a, f.task, kind, data); err != nil {
		f.t.Fatal(err)
	}
}

func (f subagentFixture) stop(work ...harness.BackgroundWork) {
	f.t.Helper()
	f.hook(harness.HookStop, harness.HookData{BackgroundReported: true, Background: work})
}

func (f subagentFixture) tool(h harness.Harness, kind harness.HookKind, input string) {
	f.t.Helper()
	*f.now = f.now.Add(time.Minute)
	data, err := h.ParseHook(kind, []byte(input))
	if err != nil {
		f.t.Fatal(err)
	}
	if kind == harness.HookToolStart {
		err = f.p.recordToolStart(f.a, f.task, data.ToolName, data.ToolUseID, data.SubagentID)
	} else {
		err = f.p.recordToolUse(f.a, f.task, data.ToolName, data.ToolUseID, data.SubagentID)
	}
	if err != nil {
		f.t.Fatal(err)
	}
}

func (f subagentFixture) view() SessionView { return sessionState(f.t, f.p, f.task) }

func (f subagentFixture) history() string {
	f.t.Helper()
	s, err := f.p.State()
	if err != nil {
		f.t.Fatal(err)
	}
	task, err := s.Task(f.task)
	if err != nil {
		f.t.Fatal(err)
	}
	var types []string
	for _, e := range task.Events {
		types = append(types, e.ShortType())
	}
	return strings.Join(types, " ")
}

func TestASubagentsCallIsNoTurnOfItsSession(t *testing.T) {
	t.Parallel()
	f := stoppedSession(t)
	marked := helperHarness{marks: true}

	f.tool(marked, harness.HookToolStart, "h1:Bash")
	since := *f.now
	v := f.view()
	if v.State != "stopped" || v.InTool != "" || v.Subagent == nil || v.Subagent.InTool != "Bash" || !v.Subagent.InToolSince.Equal(since) {
		t.Fatalf("a subagent's call: state %q in %q subagent %+v, want stopped and the subagent in Bash", v.State, v.InTool, v.Subagent)
	}

	f.tool(marked, harness.HookToolUse, "h1:Bash")
	used := *f.now
	v = f.view()
	if v.State != "stopped" || v.LastTool != "" || v.Subagent.InTool != "" || !v.Subagent.LastActivity.Equal(used) {
		t.Fatalf("after the call: state %q last tool %q subagent %+v", v.State, v.LastTool, v.Subagent)
	}

	f.hook(harness.HookTurnStart, harness.HookData{Prompt: "result"})
	if got := f.history(); !strings.HasSuffix(got, TypeSessionStopped+" "+TypeSessionTurnStarted) {
		t.Errorf("history %q, want a started turn after the stop", got)
	}
}

func TestAHarnessThatMarksNoCallGivesNotKnown(t *testing.T) {
	t.Parallel()
	f := stoppedSession(t)

	f.tool(helperHarness{}, harness.HookToolStart, "h1:Bash")

	if v := f.view(); v.State != "started" || v.InTool != "Bash" || v.Subagent != nil {
		t.Errorf("a call with no mark: state %q in %q subagent %+v, want started, Bash, nil", v.State, v.InTool, v.Subagent)
	}
}

func TestAStopEndsTheCallsOfASubagentThatNoLongerRuns(t *testing.T) {
	t.Parallel()
	f := stoppedSession(t)
	marked := helperHarness{marks: true}
	f.tool(marked, harness.HookToolStart, "h1:Bash")
	f.tool(marked, harness.HookToolStart, "h2:Read")
	f.hook(harness.HookTurnStart, harness.HookData{Prompt: "next"})
	if v := f.view(); v.Subagent.InTool != "Bash" {
		t.Fatalf("a new turn: subagent %+v, want its calls to stay", v.Subagent)
	}

	f.stop(harness.BackgroundWork{Kind: harness.WorkSubagent, ID: "h2"})

	if v := f.view(); v.Subagent.InTool != "Read" {
		t.Errorf("a stop that lists h2 only: subagent %+v, want Read", v.Subagent)
	}
}

func TestASubagentsToolUseEndsAWait(t *testing.T) {
	t.Parallel()
	for name, midTurn := range map[string]bool{"after the turn": false, "in a turn": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := stoppedSession(t)
			if midTurn {
				f.hook(harness.HookTurnStart, harness.HookData{Prompt: "next"})
			}
			f.hook(harness.HookPermissionRequest, harness.HookData{ToolName: "Bash", WaitKind: harness.WaitPermission})

			f.tool(helperHarness{marks: true}, harness.HookToolUse, "h1:Bash")

			want, next := "stopped", TypeSessionTurnStarted
			if midTurn {
				want, next = "started", TypeSessionPromptQueued
			}
			if v := f.view(); v.State != want || v.Waits != "" {
				t.Errorf("state %q waits %q, want %s and no wait", v.State, v.Waits, want)
			}
			f.hook(harness.HookTurnStart, harness.HookData{Prompt: "result"})
			if got := f.history(); !strings.HasSuffix(got, next) {
				t.Errorf("history %q, want it to end with %s", got, next)
			}
		})
	}
}

func TestASubagentAtWorkWithNoReportedBackgroundIsNotStale(t *testing.T) {
	t.Parallel()
	f := stoppedSession(t)
	f.hook(harness.HookTurnStart, harness.HookData{Prompt: "next"})
	f.hook(harness.HookStop, harness.HookData{})
	f.tool(helperHarness{marks: true}, harness.HookToolUse, "h1:Bash")
	s, err := f.p.State()
	if err != nil {
		t.Fatal(err)
	}

	if stale, _ := f.p.Stale(s, f.now.Add(24*time.Hour)); len(stale) != 0 {
		t.Errorf("stale = %+v, want none", stale)
	}
}
