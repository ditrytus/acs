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
		if err := p.RecordToolUse(developer, task.ID, "Read", "u"); err != nil {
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
		v := p.TaskView(s, tt, &developer)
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
}
