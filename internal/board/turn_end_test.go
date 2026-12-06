package board

import (
	"context"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/ditrytus/acs/internal/harness"
)

// turnProject returns a task of the personal profile and the function that
// sends a hook of its developer's session.
func turnProject(t *testing.T) (*Project, string, func(harness.HookKind, string)) {
	t.Helper()
	p := personal(t)
	task := mustCreate(t, p, "work")
	mustMove(t, p, coordinator, task.ID, "in-progress")
	env := fullHookEnv(t, p, task.ID, "developer")
	return p, task.ID, func(kind harness.HookKind, stdin string) {
		t.Helper()
		if _, err := Hook(hookEnv(env), kind, []byte(stdin)); err != nil {
			t.Fatal(err)
		}
	}
}

func promptStdin(t testing.TB, turn string) string {
	return fmt.Sprintf(`{"session_id":%q,"prompt":"p","prompt_id":%q}`, sessionOf(t), turn)
}

// turnEvents returns the turn events of the task, each as its short type
// and, for an end with a reason, the reason.
func turnEvents(t *testing.T, p *Project, task string) []string {
	t.Helper()
	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	tt, err := s.Task(task)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range tt.events {
		switch typ := e.ShortType(); typ {
		case TypeSessionTurnStarted, TypeSessionPromptQueued:
			out = append(out, typ)
		case TypeSessionStopped:
			if reason := stopReason(e); reason != "" {
				typ += " " + reason
			}
			out = append(out, typ)
		}
	}
	return out
}

func TestAPromptWithTheRunningTurnsIDIsQueued(t *testing.T) {
	t.Parallel()
	p, task, hook := turnProject(t)
	hook(harness.HookTurnStart, promptStdin(t, "a"))
	hook(harness.HookTurnStart, promptStdin(t, "a"))

	want := []string{TypeSessionTurnStarted, TypeSessionPromptQueued}
	if got := turnEvents(t, p, task); !slices.Equal(got, want) {
		t.Errorf("events = %q, want %q", got, want)
	}
}

func TestAPromptWithANewTurnIDEndsTheInterruptedTurn(t *testing.T) {
	t.Parallel()
	p, task, hook := turnProject(t)
	hook(harness.HookTurnStart, promptStdin(t, "a"))
	hook(harness.HookWaiting, permissionPromptStdin(t))
	hook(harness.HookTurnStart, promptStdin(t, "b"))
	hook(harness.HookTurnStart, promptStdin(t, "b"))

	want := []string{TypeSessionTurnStarted, TypeSessionStopped + " interrupted", TypeSessionTurnStarted, TypeSessionPromptQueued}
	if got := turnEvents(t, p, task); !slices.Equal(got, want) {
		t.Errorf("events = %q, want %q", got, want)
	}
}

// A compaction in the middle of a turn records a session.started, and the turn
// goes on with its ID.
func TestAnInterruptAfterACompactionIsRecorded(t *testing.T) {
	t.Parallel()
	p, task, hook := turnProject(t)
	hook(harness.HookTurnStart, promptStdin(t, "a"))
	hook(harness.HookSessionStart, fmt.Sprintf(`{"session_id":%q,"source":"compact"}`, sessionOf(t)))
	hook(harness.HookTurnStart, promptStdin(t, "b"))

	want := []string{TypeSessionTurnStarted, TypeSessionStopped + " interrupted", TypeSessionTurnStarted}
	if got := turnEvents(t, p, task); !slices.Equal(got, want) {
		t.Errorf("events = %q, want %q", got, want)
	}
}

// A queued prompt can start a turn with no prompt hook. The next prompt in
// that turn is then the first to carry its ID.
func TestAnInterruptOfATurnKnownOnlyFromAQueuedPromptIsRecorded(t *testing.T) {
	t.Parallel()
	p, task, hook := turnProject(t)
	hook(harness.HookTurnStart, promptStdin(t, "a"))
	hook(harness.HookStop, fmt.Sprintf(`{"session_id":%q}`, sessionOf(t)))
	hook(harness.HookToolStart, fmt.Sprintf(`{"session_id":%q,"tool_name":"Bash"}`, sessionOf(t)))
	hook(harness.HookTurnStart, promptStdin(t, "b"))
	hook(harness.HookTurnStart, promptStdin(t, "c"))

	want := []string{TypeSessionTurnStarted, TypeSessionStopped, TypeSessionPromptQueued, TypeSessionStopped + " interrupted", TypeSessionTurnStarted}
	if got := turnEvents(t, p, task); !slices.Equal(got, want) {
		t.Errorf("events = %q, want %q", got, want)
	}
}

func TestAPromptAfterAnEndedTurnRecordsNoInterrupt(t *testing.T) {
	t.Parallel()
	for kind, end := range map[harness.HookKind]string{
		harness.HookStop:        TypeSessionStopped,
		harness.HookStopFailure: TypeSessionStopped + " error",
	} {
		p, task, hook := turnProject(t)
		hook(harness.HookTurnStart, promptStdin(t, "a"))
		hook(kind, fmt.Sprintf(`{"session_id":%q}`, sessionOf(t)))
		hook(harness.HookTurnStart, promptStdin(t, "b"))

		want := []string{TypeSessionTurnStarted, end, TypeSessionTurnStarted}
		if got := turnEvents(t, p, task); !slices.Equal(got, want) {
			t.Errorf("%s: events = %q, want %q", kind, got, want)
		}
	}
}

func TestAStopFailureOfAWatchingSessionIsNotRefused(t *testing.T) {
	t.Parallel()
	p := watchProject(t)
	env := fakeHookEnv(p, "", "coordinator", "s-watch-err")

	output, err := Hook(hookEnv(env), harness.HookStopFailure, []byte(stopStdin(t, "s-watch-err", false, false)))
	if err != nil {
		t.Fatal(err)
	}
	if output != nil {
		t.Errorf("output = %q, want nil", output)
	}
	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	if last := s.events[len(s.events)-1]; last.ShortType() != TypeSessionStopped {
		t.Errorf("last event type = %q, want %q", last.ShortType(), TypeSessionStopped)
	}
}

func TestAStopFailureDoesNotClearTheUnwatchedMark(t *testing.T) {
	t.Parallel()
	p := watchProject(t)
	injectEvent(t, p, "coordinator", TypeSessionUnwatched, "", SessionUnwatched{SessionID: "s"})
	injectEvent(t, p, "coordinator", TypeSessionStopped, "", SessionStopped{SessionID: "s", Reason: StopError})
	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := mustUnwatchedSince(t, p, s)["coordinator"]; !ok {
		t.Error("an end with a reason cleared the unwatched mark")
	}
}

func TestAnInterruptedEndDoesNotWake(t *testing.T) {
	t.Parallel()
	p, task, hook := turnProject(t)
	hook(harness.HookTurnStart, promptStdin(t, "a"))
	hook(harness.HookTurnStart, promptStdin(t, "b"))
	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	tt, _ := s.Task(task)
	for _, e := range tt.events {
		if e.ShortType() == TypeSessionStopped && mustStoppedIsWaking(t, p, s, e) {
			t.Error("the end of an interrupted turn wakes, although the session runs a new turn")
		}
	}
}

// The handoff request is itself the prompt that records the interrupted
// turn's end, so that end must not close the wait for the note.
func TestAnInterruptedEndDoesNotEndTheHandoffWait(t *testing.T) {
	t.Parallel()
	p := spawnProject(t)
	p.HandoffTimeout = 2 * time.Second
	task, b := liveHandoffTask(t, p)
	b.onWake = func(m string) {
		injectEvent(t, p, "developer", TypeSessionStopped, task.ID, SessionStopped{SessionID: "s-dev", Reason: StopInterrupted})
		tookRequest(t, p, "developer", task.ID, m)
	}

	start := time.Now()
	if _, err := p.Spawn(context.Background(), human, b, task, t.TempDir(), "", true); err != nil {
		t.Fatal(err)
	}
	if got := time.Since(start); got < p.HandoffTimeout {
		t.Errorf("the spawn took %s, want the full wait of %s for the note", got, p.HandoffTimeout)
	}
}
