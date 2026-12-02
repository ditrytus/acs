package board

import (
	"reflect"
	"testing"
	"time"
)

// TestFoldedHookStateEqualsTheHookSessionsOfTheRawEvents checks, for each
// prefix of a log that holds every hook event, that the hook state the fold
// keeps for a task and for the project is the one [hookSessions] works out
// from the raw events.
func TestFoldedHookStateEqualsTheHookSessionsOfTheRawEvents(t *testing.T) {
	t.Parallel()
	p := upProject(t)
	task := mustCreate(t, p, "hooks")
	other := mustCreate(t, p, "other")
	pidStarted := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)

	hook := func(actor, typ, subject string, data any) {
		injectEvent(t, p, actor, typ, subject, data)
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
