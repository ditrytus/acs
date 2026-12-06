package board

import (
	"reflect"
	"testing"
	"time"

	"github.com/ditrytus/acs/internal/harness"
)

func TestSessionBackgroundWorkFollowsTheLastStop(t *testing.T) {
	t.Parallel()
	p := personal(t)
	task := mustCreate(t, p, "work")
	mustMove(t, p, coordinator, task.ID, "in-progress")
	developer := Actor{Name: "developer", Session: sessionOf(t)}
	work := []harness.BackgroundWork{
		{Kind: harness.WorkCommand, ID: "c", Text: "make build"},
		{Kind: harness.WorkMonitor, ID: "m", Text: "tail -f build.log"},
		{Kind: harness.WorkSubagent, ID: "a", Text: "read the code"},
		{Kind: harness.WorkScheduled, ID: "s", Text: "look again", Schedule: "*/5 * * * *"},
	}
	record := func(kind harness.HookKind, data harness.HookData) {
		t.Helper()
		data.SessionID = sessionOf(t)
		if err := p.RecordHook(developer, task.ID, kind, data); err != nil {
			t.Fatal(err)
		}
	}
	check := func(step string, want SessionBackground) {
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
		if len(v.Sessions) != 1 || !reflect.DeepEqual(v.Sessions[0].Background, want) {
			t.Errorf("%s: sessions %+v, want one with %+v", step, v.Sessions, want)
		}
	}

	record(harness.HookSessionStart, harness.HookData{})
	record(harness.HookTurnStart, harness.HookData{TurnID: "1"})
	check("a first turn", SessionBackground{})
	record(harness.HookStop, harness.HookData{BackgroundReported: true, Background: work})
	check("a stop with work", SessionBackground{Known: true, Work: work})
	record(harness.HookTurnStart, harness.HookData{TurnID: "2"})
	check("a new turn", SessionBackground{Known: true, Work: work, BeforeTurn: true})
	record(harness.HookTurnStart, harness.HookData{TurnID: "3"})
	check("an interrupted turn", SessionBackground{Known: true, Work: work, BeforeTurn: true})
	record(harness.HookStop, harness.HookData{BackgroundReported: true})
	check("a stop with nothing", SessionBackground{Known: true})
	record(harness.HookTurnStart, harness.HookData{TurnID: "4"})
	record(harness.HookStop, harness.HookData{})
	check("a stop of a harness that reports nothing", SessionBackground{})
}

func TestSessionBackgroundWorkEndsWithItsHarnessProcess(t *testing.T) {
	t.Parallel()
	p := personal(t)
	developer := Actor{Name: "developer", Session: "s"}
	born := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	var f hookFold
	apply := func(typ string, data any) {
		t.Helper()
		e, err := p.event(developer, typ, "", data)
		if err != nil {
			t.Fatal(err)
		}
		f.apply(e)
	}

	apply(TypeSessionStarted, SessionStarted{SessionID: "s", PID: 10, PIDStarted: born})
	apply(TypeSessionStopped, SessionStopped{SessionID: "s", Background: &[]harness.BackgroundWork{}})
	apply(TypeSessionPromptQueued, SessionPromptQueued{SessionID: "s"})
	if got := f.session("developer", "s").background; !got.BeforeTurn {
		t.Errorf("after a prompt queued at a stop: %+v, want it from before this turn", got)
	}
	apply(TypeSessionStarted, SessionStarted{SessionID: "s", PID: 10, PIDStarted: born})
	if got := f.session("developer", "s").background; !got.Known {
		t.Errorf("after a start in the same process: %+v, want it kept", got)
	}
	apply(TypeSessionStarted, SessionStarted{SessionID: "s", PID: 11, PIDStarted: born})
	if got := f.session("developer", "s").background; got.Known {
		t.Errorf("after a start in a new process: %+v, want not known", got)
	}
	apply(TypeSessionStopped, SessionStopped{SessionID: "s", Background: &[]harness.BackgroundWork{}})
	apply(TypeSessionEnded, SessionEnded{SessionID: "s"})
	if got := f.session("developer", "s").background; got.Known {
		t.Errorf("after the end of the session: %+v, want not known", got)
	}
}

func TestAPromptQueuedAfterAStopMarksTheBackgroundRecordAsOld(t *testing.T) {
	t.Parallel()
	p := personal(t)
	developer := Actor{Name: "developer", Session: "s"}
	work := []harness.BackgroundWork{{Kind: harness.WorkCommand}}
	stopped := SessionStopped{SessionID: "s", Background: &work}
	turn := SessionTurnStarted{SessionID: "s"}
	waiting := SessionWaiting{SessionID: "s"}
	old := SessionBackground{Known: true, Work: work, BeforeTurn: true}
	type step struct {
		typ  string
		data any
	}
	for name, tc := range map[string]struct {
		steps []step
		want  SessionBackground
	}{
		"after a stop": {[]step{{TypeSessionStopped, stopped}}, old},
		"after a stop and a wait": {
			[]step{{TypeSessionStopped, stopped}, {TypeSessionWaiting, waiting}}, old,
		},
		"in a running turn, whose start marked the record": {
			[]step{{TypeSessionStopped, stopped}, {TypeSessionTurnStarted, turn}}, old,
		},
		"after a stop that reports nothing": {
			[]step{{TypeSessionStopped, SessionStopped{SessionID: "s"}}, {TypeSessionWaiting, waiting}},
			SessionBackground{},
		},
	} {
		var f hookFold
		for _, s := range append(tc.steps, step{TypeSessionPromptQueued, SessionPromptQueued{SessionID: "s"}}) {
			e, err := p.event(developer, s.typ, "", s.data)
			if err != nil {
				t.Fatal(err)
			}
			f.apply(e)
		}
		if got := f.session("developer", "s").background; !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: %+v, want %+v", name, got, tc.want)
		}
	}
}

func TestAClosedOrGoneSessionHasNoKnownBackgroundWork(t *testing.T) {
	t.Parallel()
	known := SessionBackground{Known: true, Work: []harness.BackgroundWork{{Kind: harness.WorkCommand}}}

	gone := SessionView{State: "stopped", Background: known}
	gone.MarkGone(time.Time{})
	if !gone.ProcessGone || gone.Background.Known {
		t.Errorf("a gone process: %+v, want it marked gone and not known", gone)
	}

	closed := SessionView{State: "stopped", Background: known}
	applySpawn(&closed, &spawnRecord{Session: Session{Closed: true}}, "developer")
	if closed.Background.Known {
		t.Errorf("a closed session: %+v, want not known", closed.Background)
	}
}
