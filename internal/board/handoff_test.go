package board

import (
	"context"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ditrytus/acs/internal/harness"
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

func TestTheHandoffRequestTellsTheSessionToStartFromAcsShow(t *testing.T) {
	t.Parallel()
	want := "Start from `acs show T-7`: take the status from its status line, not from your memory. Say in the note what is in flight"

	if got := handoffRequest("T-7"); !strings.Contains(got, want) {
		t.Errorf("handoffRequest = %q, want it to contain %q", got, want)
	}
}

func TestForcedSpawnAsksForAHandoffNoteAndPointsAtIt(t *testing.T) {
	t.Parallel()
	p := spawnProject(t)
	p.HandoffTimeout = 5 * time.Second
	task, b := liveHandoffTask(t, p)
	b.onWake = func(m string) {
		tookRequest(t, p, "developer", task.ID, m)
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
	t.Parallel()
	p := spawnProject(t)
	p.HandoffTimeout = 300 * time.Millisecond
	task, b := liveHandoffTask(t, p)
	b.onWake = func(m string) { tookRequest(t, p, "developer", task.ID, m) }

	if _, err := p.Spawn(context.Background(), human, b, task, t.TempDir(), "", true); err != nil {
		t.Fatal(err)
	}
	if msg := b.startPlan.Message; !strings.Contains(msg, "No handoff note came within 300ms") {
		t.Errorf("first message = %q, want it to say that no note came", msg)
	}
}

func TestAWaitingSessionEndsItsTurnForTheHandoff(t *testing.T) {
	t.Parallel()
	p := spawnProject(t)
	p.HandoffTimeout = time.Minute
	task, b := liveHandoffTask(t, p)
	b.onWake = func(m string) {
		tookRequest(t, p, "developer", task.ID, m)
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
	t.Parallel()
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
	t.Parallel()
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
	t.Parallel()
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
	fb.onWake = func(m string) {
		tookRequest(t, p, "developer", task.ID, m)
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
	t.Parallel()
	p := spawnProject(t)
	p.HandoffTimeout = 5 * time.Second
	task, b := liveHandoffTask(t, p)
	mustRawEvent(t, p, developer, reviveBase.Add(30*time.Second), TypeSessionEnded, task.ID, SessionEnded{SessionID: "s-dev", Reason: "other"})
	p.Log.Now = func() time.Time { return reviveBase.Add(time.Minute) }
	b.onWake = func(m string) {
		tookRequest(t, p, "developer", task.ID, m)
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

func TestLoadGivesTheDefaultHandoffTimeout(t *testing.T) {
	t.Parallel()
	p := spawnProject(t)
	loaded, err := Load(p.Root)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.HandoffTimeout != DefaultHandoffTimeout {
		t.Errorf("HandoffTimeout = %v, want %v on every path that loads a project", loaded.HandoffTimeout, DefaultHandoffTimeout)
	}
}

func TestAgentsCloseAsksAllLiveSessionsAtOnce(t *testing.T) {
	t.Parallel()
	p := closeProject(t)
	p.HandoffTimeout = 5 * time.Second
	task := mustCreate(t, p, "work")
	started := time.Now().Add(-time.Hour)
	p.processStartTimeFunc = fakeProcessTable(map[int]time.Time{4242: started})
	for _, agent := range []string{"developer", "reviewer"} {
		recordTestSession(t, p, task.ID, agent, "n-"+agent, "fake", "ref-"+agent)
		injectEvent(t, p, agent, TypeSessionStarted, task.ID, SessionStarted{SessionID: "s-" + agent, PID: 4242, PIDStarted: started})
	}
	recordTestSession(t, p, task.ID, "deployer", "n-deploy", "fake", "ref-deploy")

	var asked atomic.Int32
	fb := &concurrentWaker{fakeBackend: fakeBackend{name: "fake", closeResult: CloseClosed}}
	fb.onWake = func(agent, m string) {
		tookRequest(t, p, agent, task.ID, m)
		asked.Add(1)
		for asked.Load() < 2 {
			time.Sleep(10 * time.Millisecond)
		}
		for _, agent := range []string{"developer", "reviewer"} {
			injectEvent(t, p, agent, TypeSessionStopped, task.ID, SessionStopped{SessionID: "s-" + agent})
		}
	}
	p.backendByName = func(string) (Backend, error) { return fb, nil }

	start := time.Now()
	if _, err := p.MoveTask(Actor{Name: "deployer", Session: "sess-deploy"}, Move{ID: task.ID, To: "done"}); err != nil {
		t.Fatal(err)
	}
	if asked.Load() != 2 || time.Since(start) > 4*time.Second {
		t.Errorf("asked = %d in %v, want both sessions asked at once", asked.Load(), time.Since(start))
	}
}

// concurrentWaker is a [fakeBackend] whose Wake is safe to call from several
// goroutines at once.
type concurrentWaker struct {
	fakeBackend
	onWake func(agent, message string)
}

func (c *concurrentWaker) Wake(_ context.Context, ref string, _ Place, message string) error {
	c.onWake(strings.TrimPrefix(ref, "ref-"), message)
	return nil
}

// tookRequest logs the turn that a session of agent starts with message.
func tookRequest(t *testing.T, p *Project, agent, task, message string) {
	t.Helper()
	injectEvent(t, p, agent, TypeSessionTurnStarted, task, SessionTurnStarted{SessionID: "s-" + agent, Text: message})
}

func TestAHandoffRequestThatStartsNoTurnEndsTheWaitAtOnce(t *testing.T) {
	t.Parallel()
	p := spawnProject(t)
	p.HandoffTimeout = time.Minute
	p.wakeConfirmTimeout = 300 * time.Millisecond
	task, b := liveHandoffTask(t, p)

	start := time.Now()
	if _, err := p.Spawn(context.Background(), human, b, task, t.TempDir(), "", true); err != nil {
		t.Fatal(err)
	}
	if time.Since(start) > 5*time.Second {
		t.Errorf("the wait took %v, want an end within twice the wake bound", time.Since(start))
	}
	if msg := b.startPlan.Message; !strings.Contains(msg, "did not take the handoff request") {
		t.Errorf("first message = %q, want it to say that the session did not take the request", msg)
	}
}

func TestAHandoffRequestIsNudgedOnce(t *testing.T) {
	t.Parallel()
	p := spawnProject(t)
	p.HandoffTimeout = 5 * time.Second
	p.wakeConfirmTimeout = 300 * time.Millisecond
	task, base := liveHandoffTask(t, p)
	b := &fakeNudgeBackend{fakeWakeBackend: fakeWakeBackend{fakeBackend: base.fakeBackend}, unsent: true}
	b.onNudge = func(m string) {
		tookRequest(t, p, "developer", task.ID, m)
		injectEvent(t, p, "developer", TypeSessionStopped, task.ID, SessionStopped{SessionID: "s-developer"})
	}

	if _, err := p.Spawn(context.Background(), human, b, task, t.TempDir(), "", true); err != nil {
		t.Fatal(err)
	}
	if b.nudges != 1 {
		t.Errorf("nudges = %d, want 1", b.nudges)
	}
	if strings.Contains(b.startPlan.Message, "did not take") {
		t.Errorf("first message = %q, want a confirmed request after the nudge", b.startPlan.Message)
	}
}

func TestALongHandoffRequestIsConfirmedByTheCutTurnText(t *testing.T) {
	t.Parallel()
	p := spawnProject(t)
	p.HandoffTimeout = 5 * time.Second
	task, b := liveHandoffTask(t, p)
	b.onWake = func(m string) {
		injectEvent(t, p, "developer", TypeSessionTurnStarted, task.ID, SessionTurnStarted{SessionID: "s-dev", Text: harness.FirstLine(m)})
		injectEvent(t, p, "developer", TypeSessionStopped, task.ID, SessionStopped{SessionID: "s-dev"})
	}

	if _, err := p.Spawn(context.Background(), human, b, task, t.TempDir(), "", true); err != nil {
		t.Fatal(err)
	}
	if len(handoffRequest(task.ID)) <= harness.PromptMax {
		t.Fatal("the request is short; the test proves nothing")
	}
	if msg := b.startPlan.Message; strings.Contains(msg, "did not take") {
		t.Errorf("first message = %q, want the cut turn text to confirm the request", msg)
	}
}
