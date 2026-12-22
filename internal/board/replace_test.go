package board

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ditrytus/acs/internal/harness"
)

// liveDeveloperTask seeds a task with a developer session whose harness
// process runs, and returns the task and the fake backend that can type
// into it.
func liveDeveloperTask(t *testing.T, p *Project) (*Task, *fakeWakeBackend) {
	t.Helper()
	task := spawnableTask(t, p, "in-progress")
	started := reviveBase.Add(-time.Hour)
	p.processStartTimeFunc = fakeProcessTable(map[int]time.Time{4242: started})
	mustRawEvent(t, p, coordinator, reviveBase, TypeSessionSpawned, task.ID, SessionSpawned{Agent: "developer", Name: "acs-test-" + task.ID + "-developer", Backend: "fake", Ref: "workspace:9"})
	mustRawEvent(t, p, developer, reviveBase.Add(time.Second), TypeSessionStarted, task.ID, SessionStarted{SessionID: "s-dev", PID: 4242, PIDStarted: started})
	p.Log.Now = func() time.Time { return reviveBase.Add(time.Minute) }
	b := &fakeWakeBackend{fakeBackend: fakeBackend{name: "fake", startRef: "workspace:30", closeResult: CloseClosed}}
	return task, b
}

func TestForcedSpawnTypesNothingIntoTheLiveSession(t *testing.T) {
	t.Parallel()
	p := spawnProject(t)
	task, b := liveDeveloperTask(t, p)

	if _, err := p.Spawn(context.Background(), human, b, task, t.TempDir(), "", true); err != nil {
		t.Fatal(err)
	}
	if b.wakeCalled {
		t.Errorf("wake = %q, want nothing typed", b.wakeMessage)
	}
	if !b.startCalled || strings.Contains(b.startPlan.Message, "predecessor") {
		t.Errorf("started = %v, first message = %q, want a replacement that says nothing about the old session", b.startCalled, b.startPlan.Message)
	}
}

func TestRetiringADeadSessionTypesNothingIntoIt(t *testing.T) {
	t.Parallel()
	p := spawnProject(t)
	task, b := liveDeveloperTask(t, p)
	mustRawEvent(t, p, developer, reviveBase.Add(30*time.Second), TypeSessionEnded, task.ID, SessionEnded{SessionID: "s-dev", Reason: "other"})
	b.onStart = reportSessionStart(t, p, developer, task.ID)

	if _, err := p.Spawn(context.Background(), developer, b, task, t.TempDir(), "", false); err != nil {
		t.Fatal(err)
	}
	if b.wakeCalled || !slices.Contains(b.calls, "close:workspace:9") {
		t.Errorf("wake = %v, calls = %v, want a close and nothing typed", b.wakeCalled, b.calls)
	}
}

func TestAgentsCloseTypesNothingIntoTheSessions(t *testing.T) {
	t.Parallel()
	p := closeProject(t)
	task := mustCreate(t, p, "work")
	started := time.Now().Add(-time.Hour)
	p.processStartTimeFunc = fakeProcessTable(map[int]time.Time{4242: started})
	recordTestSession(t, p, task.ID, "developer", "n-dev", "fake", "ref-dev")
	injectEvent(t, p, "developer", TypeSessionStarted, task.ID, SessionStarted{SessionID: "s-dev", PID: 4242, PIDStarted: started})
	recordTestSession(t, p, task.ID, "deployer", "n-deploy", "fake", "ref-deploy")
	fb := &fakeWakeBackend{fakeBackend: fakeBackend{name: "fake", closeResult: CloseClosed}}
	p.backendByName = func(string) (Backend, error) { return fb, nil }

	if _, err := p.MoveTask(Actor{Name: "deployer", Session: "sess-deploy"}, Move{ID: task.ID, To: "done"}); err != nil {
		t.Fatal(err)
	}
	if fb.wakeCalled || fb.closeRef != "ref-dev" {
		t.Errorf("wake = %q, close ref = %q, want the close and nothing typed", fb.wakeMessage, fb.closeRef)
	}
}

// The log holds the first line of a prompt, cut, so a long message is
// confirmed by that cut.
func TestALongWakeIsConfirmedByTheCutTurnText(t *testing.T) {
	t.Parallel()
	p := spawnProject(t)
	task, b := liveDeveloperTask(t, p)
	message := strings.Repeat("long ", 100)
	b.onWake = func(m string) {
		injectEvent(t, p, "developer", TypeSessionTurnStarted, task.ID, SessionTurnStarted{SessionID: "s-dev", Text: harness.FirstLine(m)})
	}

	seen, err := p.deliverWake(b, "workspace:9", Place{}, "developer", task.ID, message)
	if err != nil {
		t.Fatal(err)
	}
	if !seen {
		t.Error("the wake is not confirmed by the cut text of its turn")
	}
}
