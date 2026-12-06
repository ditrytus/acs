package board

import (
	"testing"

	"github.com/ditrytus/acs/internal/harness"
)

// promptSession records the hooks of kinds for the developer's session of t on
// task, then a prompt "next", and returns the task after them.
func promptSession(t *testing.T, p *Project, task string, kinds ...harness.HookKind) *Task {
	t.Helper()
	for _, k := range kinds {
		var err error
		if k == harness.HookToolUse {
			a := developer
			a.Session = sessionOf(t)
			err = p.RecordToolUse(a, task, "Read", "", "")
		} else {
			err = p.RecordHook(developer, task, k, harness.HookData{SessionID: sessionOf(t), Prompt: "go", WaitMessage: "needs your permission"})
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := p.RecordHook(developer, task, harness.HookTurnStart, harness.HookData{SessionID: sessionOf(t), Prompt: "next"}); err != nil {
		t.Fatal(err)
	}
	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	tt, err := s.Task(task)
	if err != nil {
		t.Fatal(err)
	}
	return tt
}

func TestPromptIsQueuedOnlyWhileATurnIsInFlight(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		before []harness.HookKind
		want   string
	}{
		"no event":        {nil, TypeSessionTurnStarted},
		"session start":   {[]harness.HookKind{harness.HookSessionStart}, TypeSessionTurnStarted},
		"turn start":      {[]harness.HookKind{harness.HookTurnStart}, TypeSessionPromptQueued},
		"waiting":         {[]harness.HookKind{harness.HookTurnStart, harness.HookWaiting}, TypeSessionPromptQueued},
		"queued twice":    {[]harness.HookKind{harness.HookTurnStart, harness.HookTurnStart}, TypeSessionPromptQueued},
		"stop":            {[]harness.HookKind{harness.HookTurnStart, harness.HookStop}, TypeSessionTurnStarted},
		"session end":     {[]harness.HookKind{harness.HookTurnStart, harness.HookSessionEnd}, TypeSessionTurnStarted},
		"stop, then tool": {[]harness.HookKind{harness.HookStop, harness.HookToolUse}, TypeSessionPromptQueued},
		"end, then tool":  {[]harness.HookKind{harness.HookSessionEnd, harness.HookToolUse}, TypeSessionTurnStarted},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			p := personal(t)
			task := mustCreate(t, p, "work")
			tt := promptSession(t, p, task.ID, tc.before...)
			if got := tt.events[len(tt.events)-1].ShortType(); got != tc.want {
				t.Errorf("a prompt after %v recorded %q, want %q", tc.before, got, tc.want)
			}
		})
	}
}

func TestPromptOfAProjectSessionIsQueuedWhileItsTurnRuns(t *testing.T) {
	t.Parallel()
	p := personal(t)
	for _, prompt := range []string{"go", "next"} {
		if err := p.RecordHook(coordinator, "", harness.HookTurnStart, harness.HookData{SessionID: "s-co", Prompt: prompt}); err != nil {
			t.Fatal(err)
		}
	}
	events, err := p.Log.ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if got := events[len(events)-1].ShortType(); got != TypeSessionPromptQueued {
		t.Errorf("the second prompt recorded %q, want %q", got, TypeSessionPromptQueued)
	}
}

func TestAQueuedPromptKeepsTheWaitingSession(t *testing.T) {
	t.Parallel()
	p := personal(t)
	task := mustCreate(t, p, "work")
	tt := promptSession(t, p, task.ID, harness.HookTurnStart, harness.HookWaiting)
	if tt.WaitingAgent != developer.Name || tt.WaitingMessage != "needs your permission" {
		t.Errorf("waiting = %q %q, want the developer's permission wait", tt.WaitingAgent, tt.WaitingMessage)
	}
	views := mustSessionViewsOf(t, tt)
	if len(views) != 1 || views[0].State != "waiting" || views[0].Message != "needs your permission" {
		t.Errorf("sessions = %+v, want one that waits", views)
	}
}

func TestAQueuedWakePointerConfirmsTheWake(t *testing.T) {
	t.Parallel()
	p := agentSpawnProject(t)
	task := mustCreate(t, p, "work")
	b := &fakeNudgeBackend{fakeWakeBackend: fakeWakeBackend{fakeBackend: fakeBackend{name: "fake", startRef: "workspace:1"}}}
	b.onWake = func(m string) {
		promptHook(t, p, task.ID, "go")
		promptHook(t, p, task.ID, m)
	}
	p.spawnBackend = b
	got := spawnedResult(t, p, &b.fakeBackend, task)
	if got.Spawned != "found and woken" || got.WakeError != "" {
		t.Errorf("got %+v, want found and woken", got)
	}
}

func TestAQueuedPromptCountsAsWorkForARestore(t *testing.T) {
	t.Parallel()
	p := upProject(t)
	task := mustCreate(t, p, "in progress")
	mustMove(t, p, coordinator, task.ID, "in-progress")
	seedSession(t, p, "developer", task.ID, true, false)
	injectEvent(t, p, "developer", TypeSessionPromptQueued, task.ID, SessionPromptQueued{SessionID: "s-developer" + task.ID, Text: "next"})

	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	tt, err := s.Task(task.ID)
	if err != nil {
		t.Fatal(err)
	}
	hooks := hookSessions(tt.events)
	if len(hooks) != 1 || !hooks[0].turned || hooks[0].state != "started" || hooks[0].message != "" {
		t.Errorf("session = %+v, want turned with its state unchanged", hooks[0])
	}
}
