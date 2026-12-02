package board

import (
	"encoding/json"
	"reflect"
	"testing"
	"time"

	"github.com/ditrytus/acs/internal/eventlog"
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

	hook := func(actor, typ, subject string, data any) {
		var d struct {
			SessionID string `json:"session_id"`
		}
		raw, err := json.Marshal(data)
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(raw, &d); err != nil {
			t.Fatal(err)
		}
		injectSessionEvent(t, p, actor, d.SessionID, typ, subject, data)
	}
	hook("developer", TypeSessionPromptQueued, task.ID, SessionPromptQueued{SessionID: "d1", Text: "before any start"})
	hook("developer", TypeSessionStarted, task.ID, SessionStarted{SessionID: "d1", PID: 11, PIDStarted: pidStarted})
	hook("developer", TypeSessionTurnStarted, task.ID, SessionTurnStarted{SessionID: "d1", Text: "go", TurnID: "t1"})
	hook("reviewer", TypeSessionStarted, task.ID, SessionStarted{SessionID: "r1"})
	hook("reviewer", TypeSessionTurnStarted, task.ID, SessionTurnStarted{SessionID: "r1", Text: "review"})
	hook("developer", TypeSessionPromptQueued, task.ID, SessionPromptQueued{SessionID: "d1", Text: "next"})
	hook("developer", TypeSessionWaiting, task.ID, SessionWaiting{SessionID: "d1", Tool: "Bash", Kind: "permission"})
	hook("developer", TypeSessionStopped, task.ID, SessionStopped{SessionID: "d1", MessageTail: "done"})
	hook("developer", TypeSessionStarted, task.ID, SessionStarted{SessionID: "d1", PID: 12, PIDStarted: pidStarted})
	hook("developer", TypeSessionEnded, task.ID, SessionEnded{SessionID: "d1", Reason: "exit"})
	hook("developer", TypeSessionStarted, task.ID, SessionStarted{SessionID: "d2"})
	hook("developer", TypeSessionStarted, other.ID, SessionStarted{SessionID: "d1"})
	hook("coordinator", TypeSessionStarted, "", SessionStarted{SessionID: "c1", PID: 21, PIDStarted: pidStarted})
	hook("coordinator", TypeSessionTurnStarted, "", SessionTurnStarted{SessionID: "c1", Text: "watch"})
	hook("coordinator", TypeSessionPromptQueued, "", SessionPromptQueued{SessionID: "c1", Text: "again"})
	hook("coordinator", TypeSessionWaiting, "", SessionWaiting{SessionID: "c1", Message: "needs input"})
	hook("coordinator", TypeSessionStopped, "", SessionStopped{SessionID: "c1"})
	hook("coordinator", TypeSessionEnded, "", SessionEnded{SessionID: "c1"})

	full, err := p.State()
	if err != nil {
		t.Fatal(err)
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
// event of one session, the two facts that the hook path reads.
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
	for _, subject := range []string{task.ID, ""} {
		waitedAt := map[string]time.Time{}
		for _, step := range steps {
			if subject == "" && step.typ == TypeTaskNoted {
				step.typ, step.data = TypeSessionUnwatched, SessionUnwatched{SessionID: step.session}
			}
			injectSessionEvent(t, p, "developer", step.session, step.typ, subject, step.data)
			s, err := p.State()
			if err != nil {
				t.Fatal(err)
			}
			waitedAt[step.name] = s.Events[len(s.Events)-1].Time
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

func injectSessionEvent(t *testing.T, p *Project, actor, session, typ, subject string, data any) {
	t.Helper()
	_, err := p.Log.Transact(func([]eventlog.Event) ([]eventlog.Event, error) {
		e, err := eventlog.New(typ, subject, data)
		if err != nil {
			return nil, err
		}
		e.Actor, e.ActorSession = actor, session
		return []eventlog.Event{e}, nil
	})
	if err != nil {
		t.Fatal(err)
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
