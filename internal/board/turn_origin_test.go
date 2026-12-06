package board

import (
	"testing"

	"github.com/ditrytus/acs/internal/harness"
)

func TestSessionTurnOriginFollowsTheCurrentTurn(t *testing.T) {
	t.Parallel()
	p := personal(t)
	task := mustCreate(t, p, "work")
	mustMove(t, p, coordinator, task.ID, "in-progress")
	developer := Actor{Name: "developer", Session: sessionOf(t)}
	record := func(kind harness.HookKind, data harness.HookData) {
		t.Helper()
		data.SessionID = sessionOf(t)
		if err := p.RecordHook(developer, task.ID, kind, data); err != nil {
			t.Fatal(err)
		}
	}
	prompt := func(turn string, origin harness.TurnOrigin) {
		t.Helper()
		record(harness.HookTurnStart, harness.HookData{TurnID: turn, Origin: origin})
	}
	stop := func() { t.Helper(); record(harness.HookStop, harness.HookData{}) }
	tool := func() {
		t.Helper()
		if err := p.RecordToolUse(developer, task.ID, "Read", "u", ""); err != nil {
			t.Fatal(err)
		}
	}
	check := func(step string, want harness.TurnOrigin) {
		t.Helper()
		s, err := p.State()
		if err != nil {
			t.Fatal(err)
		}
		tt, err := s.Task(task.ID)
		if err != nil {
			t.Fatal(err)
		}
		v := mustTaskView(t, p, s, tt, &developer)
		if len(v.Sessions) != 1 || v.Sessions[0].TurnOrigin != want {
			t.Errorf("%s: sessions %+v, want one with origin %q", step, v.Sessions, want)
		}
	}

	record(harness.HookSessionStart, harness.HookData{})
	check("no turn yet", harness.OriginUnknown)
	prompt("1", harness.OriginHuman)
	check("a prompt of a human", harness.OriginHuman)
	stop()
	check("after its stop", harness.OriginHuman)
	prompt("2", harness.OriginBackground)
	check("a report of background work", harness.OriginBackground)
	prompt("2", harness.OriginHuman)
	check("a prompt queued during that turn", harness.OriginBackground)
	stop()
	prompt("3", "")
	check("a harness that says nothing", harness.OriginUnknown)
	stop()
	prompt("4", harness.OriginHuman)
	stop()
	tool()
	check("a turn that a tool call shows, with no prompt", harness.OriginUnknown)
	prompt("5", harness.OriginBackground)
	check("a prompt queued after a stop and a tool call", harness.OriginBackground)
	tool()
	check("a tool call of that turn", harness.OriginBackground)
	stop()
	check("the stop of that turn", harness.OriginBackground)
	stop()
	check("the stop of a turn with no prompt", harness.OriginUnknown)

	for _, order := range [][2]harness.TurnOrigin{
		{harness.OriginHuman, harness.OriginBackground},
		{harness.OriginBackground, harness.OriginHuman},
	} {
		tool()
		prompt("6", order[0])
		tool()
		prompt("6", order[1])
		check("two prompts queued after one stop", order[0])
		stop()
		check("the stop after two queued prompts", order[0])
	}

	wait := func() {
		t.Helper()
		record(harness.HookPermissionRequest, harness.HookData{ToolName: "Bash", WaitKind: harness.WaitPermission})
	}
	prompt("7", harness.OriginHuman)
	stop()
	wait()
	check("a wait after a stop, with no prompt", harness.OriginUnknown)
	tool()
	check("a tool call after that wait", harness.OriginUnknown)
	wait()
	prompt("8", harness.OriginBackground)
	check("a prompt queued after a stop and a wait", harness.OriginBackground)
	stop()
	prompt("9", harness.OriginHuman)
	stop()
	wait()
	stop()
	check("the stop of a turn that only a wait showed", harness.OriginUnknown)
}

func TestSessionTurnOriginOfALogWithNoOrigin(t *testing.T) {
	t.Parallel()
	p := personal(t)
	task := mustCreate(t, p, "work")
	id := sessionOf(t)
	check := func(step string) {
		t.Helper()
		s, err := p.State()
		if err != nil {
			t.Fatal(err)
		}
		tt, err := s.Task(task.ID)
		if err != nil {
			t.Fatal(err)
		}
		v := mustTaskView(t, p, s, tt, &coordinator)
		if len(v.Sessions) != 1 || v.Sessions[0].TurnOrigin != harness.OriginUnknown {
			t.Errorf("%s: sessions %+v, want one with origin unknown", step, v.Sessions)
		}
	}

	injectEvent(t, p, "developer", TypeSessionTurnStarted, task.ID, SessionTurnStarted{SessionID: id})
	check("a started turn")
	injectEvent(t, p, "developer", TypeSessionStopped, task.ID, SessionStopped{SessionID: id})
	injectEvent(t, p, "developer", TypeSessionPromptQueued, task.ID, SessionPromptQueued{SessionID: id})
	check("a prompt queued after a stop")
}
