package board

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"
)

// liveHandoffTask seeds a task with a developer session whose harness
// process runs, and returns the task and the fake backend that can type
// into it.
func liveHandoffTask(t *testing.T, p *Project) (*Task, *fakeWakeBackend) {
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

func TestForcedSpawnAsksForAHandoffNoteAndPointsAtIt(t *testing.T) {
	p := spawnProject(t)
	p.HandoffTimeout = 5 * time.Second
	task, b := liveHandoffTask(t, p)
	b.onWake = func(string) {
		injectEvent(t, p, "developer", TypeTaskNoted, task.ID, TaskNoted{Text: "handoff: tried X"})
		injectEvent(t, p, "developer", TypeSessionStopped, task.ID, SessionStopped{SessionID: "s-dev"})
	}
	b.onStart = func(SpawnPlan) {
		if !b.wakeCalled {
			t.Error("the replacement started before the request")
		}
	}

	if _, err := p.Spawn(context.Background(), human, b, task, t.TempDir(), "", true); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(b.wakeMessage, "handoff:") || !strings.Contains(b.wakeMessage, task.ID) {
		t.Errorf("request = %q, want it to name handoff: and the task", b.wakeMessage)
	}
	if msg := b.startPlan.Message; !strings.Contains(msg, "handoff note, sequence ") {
		t.Errorf("first message = %q, want the note's sequence", msg)
	}
}

func TestForcedSpawnSaysWhenNoHandoffNoteCame(t *testing.T) {
	p := spawnProject(t)
	p.HandoffTimeout = 300 * time.Millisecond
	task, b := liveHandoffTask(t, p)

	if _, err := p.Spawn(context.Background(), human, b, task, t.TempDir(), "", true); err != nil {
		t.Fatal(err)
	}
	if msg := b.startPlan.Message; !strings.Contains(msg, "No handoff note came within 300ms") {
		t.Errorf("first message = %q, want it to say that no note came", msg)
	}
}

func TestAWaitingSessionEndsItsTurnForTheHandoff(t *testing.T) {
	p := spawnProject(t)
	p.HandoffTimeout = time.Minute
	task, b := liveHandoffTask(t, p)
	b.onWake = func(string) {
		injectEvent(t, p, "developer", TypeSessionWaiting, task.ID, SessionWaiting{SessionID: "s-dev", Message: "armed"})
	}

	start := time.Now()
	if _, err := p.Spawn(context.Background(), human, b, task, t.TempDir(), "", true); err != nil {
		t.Fatal(err)
	}
	if time.Since(start) > 10*time.Second {
		t.Error("a session.waiting did not end the wait")
	}
}

func TestAZeroHandoffTimeoutSendsNothing(t *testing.T) {
	p := spawnProject(t)
	p.HandoffTimeout = 0
	task, b := liveHandoffTask(t, p)

	if _, err := p.Spawn(context.Background(), human, b, task, t.TempDir(), "", true); err != nil {
		t.Fatal(err)
	}
	if b.wakeCalled {
		t.Error("a zero timeout must send no request")
	}
	if strings.Contains(b.startPlan.Message, "andoff note") {
		t.Errorf("first message = %q, want no handoff line", b.startPlan.Message)
	}
}

func TestAGoneHarnessIsNotAskedForAHandoff(t *testing.T) {
	p := spawnProject(t)
	p.HandoffTimeout = 5 * time.Second
	task, b := liveHandoffTask(t, p)
	p.processStartTimeFunc = fakeProcessTable(map[int]time.Time{})

	if _, err := p.Spawn(context.Background(), human, b, task, t.TempDir(), "", true); err != nil {
		t.Fatal(err)
	}
	if b.wakeCalled || !b.startCalled {
		t.Errorf("wake = %v, start = %v, want no request and a start", b.wakeCalled, b.startCalled)
	}
}

func TestAgentsCloseAsksForAHandoffBeforeItCloses(t *testing.T) {
	p := closeProject(t)
	p.HandoffTimeout = 5 * time.Second
	task := mustCreate(t, p, "work")
	recordTestSession(t, p, task.ID, "developer", "n-dev", "fake", "ref-dev")
	started := time.Now().Add(-time.Hour)
	p.processStartTimeFunc = fakeProcessTable(map[int]time.Time{4242: started})
	injectEvent(t, p, "developer", TypeSessionStarted, task.ID, SessionStarted{SessionID: "s-dev", PID: 4242, PIDStarted: started})
	recordTestSession(t, p, task.ID, "deployer", "n-deploy", "fake", "ref-deploy")

	fb := &fakeWakeBackend{fakeBackend: fakeBackend{name: "fake", closeResult: CloseClosed}}
	closedAtWake := true
	fb.onWake = func(string) {
		closedAtWake = fb.closeCalled
		injectEvent(t, p, "developer", TypeSessionStopped, task.ID, SessionStopped{SessionID: "s-dev"})
	}
	p.backendByName = func(string) (Backend, error) { return fb, nil }

	if _, err := p.MoveTask(Actor{Name: "deployer", Session: "sess-deploy"}, Move{ID: task.ID, To: "done"}); err != nil {
		t.Fatal(err)
	}
	if !fb.wakeCalled || closedAtWake || fb.closeRef != "ref-dev" {
		t.Errorf("wake = %v, closed before the wake = %v, close ref = %q, want the request first, then the close", fb.wakeCalled, closedAtWake, fb.closeRef)
	}
}

func TestRetireDeadAsksForAHandoffBeforeItCloses(t *testing.T) {
	p := spawnProject(t)
	p.HandoffTimeout = 5 * time.Second
	task, b := liveHandoffTask(t, p)
	mustRawEvent(t, p, developer, reviveBase.Add(30*time.Second), TypeSessionEnded, task.ID, SessionEnded{SessionID: "s-dev", Reason: "other"})
	p.Log.Now = func() time.Time { return reviveBase.Add(time.Minute) }
	b.onWake = func(string) {
		if b.closeCalled {
			t.Error("the close came before the request")
		}
		injectEvent(t, p, "developer", TypeSessionStopped, task.ID, SessionStopped{SessionID: "s-dev"})
	}
	b.onStart = reportSessionStart(t, p, developer, task.ID)

	if _, err := p.Spawn(context.Background(), developer, b, task, t.TempDir(), "", false); err != nil {
		t.Fatal(err)
	}
	if !b.wakeCalled || !slices.Contains(b.calls, "close:workspace:9") {
		t.Errorf("wake = %v, calls = %v, want a request and then a close", b.wakeCalled, b.calls)
	}
}
