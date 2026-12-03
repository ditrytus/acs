package board

import (
	"reflect"
	"testing"
	"time"
)

// TestFoldedHookStateEqualsTheHookSessionsOfTheRawEvents checks, for each
// prefix of a log that holds every hook event, that the hook state the fold
// keeps for a task and for the project is the one [hookSessions] works out
// from the raw events, and that the fold of the prefix plus the rest keeps
// what one fold of the whole log keeps.
func TestFoldedHookStateEqualsTheHookSessionsOfTheRawEvents(t *testing.T) {
	t.Parallel()
	p := upProject(t)
	task := mustCreate(t, p, "hooks")
	other := mustCreate(t, p, "other")
	pidStarted := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)

	when := time.Date(2026, 1, 2, 4, 0, 0, 0, time.UTC)
	hook := func(actor, session, typ, subject string, data any) {
		mustRawEvent(t, p, Actor{Name: actor, Session: session}, when, typ, subject, data)
	}
	hook("developer", "d1", TypeSessionPromptQueued, task.ID, SessionPromptQueued{SessionID: "d1", Text: "before any start"})
	hook("developer", "d1", TypeSessionStarted, task.ID, SessionStarted{SessionID: "d1", PID: 11, PIDStarted: pidStarted})
	hook("developer", "d1", TypeSessionTurnStarted, task.ID, SessionTurnStarted{SessionID: "d1", Text: "go", TurnID: "t1"})
	hook("reviewer", "r1", TypeSessionStarted, task.ID, SessionStarted{SessionID: "r1"})
	hook("reviewer", "r1", TypeSessionTurnStarted, task.ID, SessionTurnStarted{SessionID: "r1", Text: "review"})
	hook("developer", "d1", TypeSessionPromptQueued, task.ID, SessionPromptQueued{SessionID: "d1", Text: "next"})
	hook("developer", "d1", TypeSessionWaiting, task.ID, SessionWaiting{SessionID: "d1", Tool: "Bash", Kind: "permission"})
	hook("developer", "d1", TypeSessionStopped, task.ID, SessionStopped{SessionID: "d1", MessageTail: "done"})
	hook("developer", "d1", TypeSessionStarted, task.ID, SessionStarted{SessionID: "d1", PID: 12, PIDStarted: pidStarted})
	hook("developer", "d1", TypeSessionEnded, task.ID, SessionEnded{SessionID: "d1", Reason: "exit"})
	hook("developer", "d2", TypeSessionStarted, task.ID, SessionStarted{SessionID: "d2"})
	hook("developer", "d1", TypeSessionStarted, other.ID, SessionStarted{SessionID: "d1"})
	hook("coordinator", "c1", TypeSessionStarted, "", SessionStarted{SessionID: "c1", PID: 21, PIDStarted: pidStarted})
	hook("coordinator", "c1", TypeSessionTurnStarted, "", SessionTurnStarted{SessionID: "c1", Text: "watch"})
	hook("coordinator", "c1", TypeSessionPromptQueued, "", SessionPromptQueued{SessionID: "c1", Text: "again"})
	hook("coordinator", "c1", TypeSessionWaiting, "", SessionWaiting{SessionID: "c1", Message: "needs input"})
	hook("coordinator", "c1", TypeSessionStopped, "", SessionStopped{SessionID: "c1"})
	hook("coordinator", "c1", TypeSessionEnded, "", SessionEnded{SessionID: "c1"})
	hook("developer", "d3", TypeSessionTurnStarted, task.ID, SessionTurnStarted{SessionID: "d3", TurnID: "t2"})
	hook("developer", "d3", TypeSessionWaiting, task.ID, SessionWaiting{SessionID: "d3"})
	hook("coordinator", "c2", TypeSessionTurnStarted, "", SessionTurnStarted{SessionID: "c2", TurnID: "t3"})
	hook("coordinator", "c2", TypeSessionWaiting, "", SessionWaiting{SessionID: "c2"})

	full, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	// The log ends with open turns and waits, so that a fold that loses a fact
	// between a prefix and the rest differs from the whole one.
	for _, c := range []struct {
		hooks *hookFold
		key   hookKey
		turn  string
	}{
		{&full.Tasks[task.ID].hooks, hookKey{"developer", "d3"}, "t2"},
		{&full.projectHooks, hookKey{"coordinator", "c2"}, "t3"},
	} {
		if got := c.hooks.tails[c.key]; got.openTurn != c.turn || !got.waitingSince.Equal(when) {
			t.Fatalf("%v: got %+v, want open turn %s and a wait at %s", c.key, got, c.turn, when)
		}
	}
	for n := 1; n <= len(full.Events); n++ {
		s, err := Fold(full.Events[:n])
		if err != nil {
			t.Fatalf("prefix %d: %v", n, err)
		}
		for _, id := range s.Order {
			assertSameHooks(t, n, id, s.Tasks[id].hooks.sessions(), hookSessions(s.Tasks[id].Events))
		}
		assertSameHooks(t, n, "project", s.projectHooks.sessions(), hookSessions(projectEvents(s.Events)))

		for _, e := range full.Events[n:] {
			if err := s.apply(e); err != nil {
				t.Fatalf("prefix %d, apply %s: %v", n, e.ShortType(), err)
			}
		}
		for _, id := range full.Order {
			if got, want := s.Tasks[id].hooks, full.Tasks[id].hooks; !reflect.DeepEqual(got, want) {
				t.Errorf("prefix %d plus the rest, %s: got %+v, want %+v", n, id, got, want)
			}
		}
		if got, want := s.projectHooks, full.projectHooks; !reflect.DeepEqual(got, want) {
			t.Errorf("prefix %d plus the rest, project: got %+v, want %+v", n, got, want)
		}
	}
}

// TestTheFoldKeepsTheOpenTurnAndTheLastWaitOfEachSession checks, after each
// event of a log, the two facts that the hook path reads for one session.
func TestTheFoldKeepsTheOpenTurnAndTheLastWaitOfEachSession(t *testing.T) {
	t.Parallel()
	p := upProject(t)
	task := mustCreate(t, p, "facts")

	steps := []struct {
		name        string
		session     string
		typ         string
		data        any
		wantTurn    string
		wantWaiting string // the name of the step whose wait is the latest event
	}{
		{name: "start", session: "d1", typ: TypeSessionStarted, data: SessionStarted{SessionID: "d1"}},
		{name: "turn", session: "d1", typ: TypeSessionTurnStarted, data: SessionTurnStarted{SessionID: "d1", TurnID: "t1"}, wantTurn: "t1"},
		{name: "compaction", session: "d1", typ: TypeSessionStarted, data: SessionStarted{SessionID: "d1"}, wantTurn: "t1"},
		{name: "wait", session: "d1", typ: TypeSessionWaiting, data: SessionWaiting{SessionID: "d1"}, wantTurn: "t1", wantWaiting: "wait"},
		{name: "another session", session: "d2", typ: TypeSessionStopped, data: SessionStopped{SessionID: "d2"}, wantTurn: "t1", wantWaiting: "wait"},
		{name: "another actor session", session: "d2", typ: TypeSessionTurnStarted, data: SessionTurnStarted{SessionID: "d1", TurnID: "t9"}, wantTurn: "t1", wantWaiting: "wait"},
		{name: "note", session: "d1", typ: TypeTaskNoted, data: TaskNoted{Text: "n"}, wantTurn: "t1"},
		{name: "second wait", session: "d1", typ: TypeSessionWaiting, data: SessionWaiting{SessionID: "d1"}, wantTurn: "t1", wantWaiting: "second wait"},
		{name: "queued prompt", session: "d1", typ: TypeSessionPromptQueued, data: SessionPromptQueued{SessionID: "d1", TurnID: "t2"}, wantTurn: "t2"},
		{name: "stop", session: "d1", typ: TypeSessionStopped, data: SessionStopped{SessionID: "d1"}},
		{name: "next turn", session: "d1", typ: TypeSessionTurnStarted, data: SessionTurnStarted{SessionID: "d1", TurnID: "t3"}, wantTurn: "t3"},
		{name: "end", session: "d1", typ: TypeSessionEnded, data: SessionEnded{SessionID: "d1"}},
	}
	when := time.Date(2026, 1, 2, 4, 0, 0, 0, time.UTC)
	for _, subject := range []string{task.ID, ""} {
		waitedAt := map[string]time.Time{}
		for _, step := range steps {
			if subject == "" && step.typ == TypeTaskNoted {
				step.typ, step.data = TypeSessionUnwatched, SessionUnwatched{SessionID: step.session}
			}
			when = when.Add(time.Second)
			mustRawEvent(t, p, Actor{Name: "developer", Session: step.session}, when, step.typ, subject, step.data)
			s, err := p.State()
			if err != nil {
				t.Fatal(err)
			}
			waitedAt[step.name] = when
			got := sessionHooks(s, subject).tails[hookKey{"developer", "d1"}]
			want := sessionTail{openTurn: step.wantTurn}
			if step.wantWaiting != "" {
				want.waitingSince = waitedAt[step.wantWaiting]
			}
			if got.openTurn != want.openTurn || !got.waitingSince.Equal(want.waitingSince) {
				t.Errorf("subject %q, after %s: got %+v, want %+v", subject, step.name, got, want)
			}
		}
	}
}

func assertSameHooks(t *testing.T, prefix int, subject string, got, want []*hookSession) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("prefix %d, %s: %d sessions, want %d", prefix, subject, len(got), len(want))
	}
	for i := range want {
		if !reflect.DeepEqual(*got[i], *want[i]) {
			t.Errorf("prefix %d, %s, session %d: got %+v, want %+v", prefix, subject, i, *got[i], *want[i])
		}
	}
}
