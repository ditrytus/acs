package board

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ditrytus/acs/internal/harness"
)

func TestForcedSpawnTypesNothingIntoTheLiveSession(t *testing.T) {
	t.Parallel()
	p := spawnProject(t)
	task, b := instanceTask(t, p, "in-progress", "developer", true)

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
	task, b := instanceTask(t, p, "in-progress", "developer", true)
	mustRawEvent(t, p, developer, reviveBase.Add(30*time.Second), TypeSessionEnded, task.ID, SessionEnded{SessionID: "s-old", Reason: "other"})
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
	for _, agent := range []string{"developer", "reviewer"} {
		recordTestSession(t, p, task.ID, agent, "n-"+agent, "fake", "ref-"+agent)
		injectEvent(t, p, agent, TypeSessionStarted, task.ID, SessionStarted{SessionID: "s-" + agent, PID: 4242, PIDStarted: started})
	}
	recordTestSession(t, p, task.ID, "deployer", "n-deploy", "fake", "ref-deploy")
	fb := &fakeWakeBackend{fakeBackend: fakeBackend{name: "fake", closeResult: CloseClosed}}
	p.backendByName = func(string) (Backend, error) { return fb, nil }

	if _, err := p.MoveTask(Actor{Name: "deployer", Session: "sess-deploy"}, Move{ID: task.ID, To: "done"}); err != nil {
		t.Fatal(err)
	}
	closes := []string{"close:ref-developer", "close:ref-reviewer"}
	if fb.wakeCalled || !slices.Equal(fb.calls, closes) {
		t.Errorf("wake = %q, calls = %v, want %v and nothing typed", fb.wakeMessage, fb.calls, closes)
	}
}

// The log holds the first line of a prompt, cut, so a long message is
// confirmed by that cut.
func TestALongWakeIsConfirmedByTheCutTurnText(t *testing.T) {
	t.Parallel()
	p := spawnProject(t)
	task, b := instanceTask(t, p, "in-progress", "developer", true)
	message := strings.Repeat("long ", 100)
	b.onWake = func(m string) {
		injectEvent(t, p, "developer", TypeSessionTurnStarted, task.ID, SessionTurnStarted{SessionID: "s-old", Text: harness.FirstLine(m)})
	}

	seen, err := p.deliverWake(b, "workspace:9", Place{}, "developer", task.ID, message)
	if err != nil {
		t.Fatal(err)
	}
	if !seen {
		t.Error("the wake is not confirmed by the cut text of its turn")
	}
}
