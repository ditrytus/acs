package board

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/ditrytus/acs/internal/profile"
)

// instanceTask seeds a task in status with a session of agent whose harness
// process runs (alive) or is gone, and returns the task and a fake backend
// that can type into it.
func instanceTask(t *testing.T, p *Project, status, agent string, alive bool) (*Task, *fakeWakeBackend) {
	t.Helper()
	task := spawnableTask(t, p, status)
	started := reviveBase.Add(-time.Hour)
	table := map[int]time.Time{}
	if alive {
		table[4242] = started
	}
	p.processStartTimeFunc = fakeProcessTable(table)
	actor := Actor{Name: agent}
	mustRawEvent(t, p, coordinator, reviveBase, TypeSessionSpawned, task.ID, SessionSpawned{Agent: agent, Name: "acs-test-" + task.ID + "-" + agent, Backend: "fake", Ref: "workspace:9"})
	mustRawEvent(t, p, actor, reviveBase.Add(time.Second), TypeSessionStarted, task.ID, SessionStarted{SessionID: "s-old", PID: 4242, PIDStarted: started})
	p.Log.Now = func() time.Time { return reviveBase.Add(time.Minute) }
	b := &fakeWakeBackend{fakeBackend: fakeBackend{name: "fake", startRef: "workspace:30", closeResult: CloseClosed}}
	return task, b
}

func TestInstanceNewClosesTheLiveSessionAfterAHandoffAndStartsFresh(t *testing.T) {
	t.Parallel()
	p := spawnProject(t)
	p.HandoffTimeout = 300 * time.Millisecond
	task, b := instanceTask(t, p, "in-testing", "tester", true)

	res, err := p.Spawn(context.Background(), coordinator, b, task, t.TempDir(), "", false)
	if err != nil {
		t.Fatal(err)
	}
	if res.Reused || res.Resumed || res.Ref != "workspace:30" {
		t.Errorf("result = %+v, want a fresh session, not a reuse or a resume", res)
	}
	if !b.wakeCalled || !strings.Contains(b.wakeMessage, "handoff:") {
		t.Errorf("wake = %q, want a handoff request", b.wakeMessage)
	}
	if strings.Count(strings.Join(b.calls, ","), "close:workspace:9") != 1 {
		t.Errorf("calls = %v, want one close of the old session", b.calls)
	}
	if b.startPlan.ResumeSessionID != "" {
		t.Errorf("resume ID = %q, want none", b.startPlan.ResumeSessionID)
	}
	if res.Note != "instance: new; the previous session was closed" {
		t.Errorf("note = %q", res.Note)
	}
	if got := res.Outcome(); got != "replaced (instance: new)" {
		t.Errorf("outcome = %q, want a replacement, not a dead session", got)
	}
	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range s.Tasks[task.ID].Events {
		if e.ShortType() == TypeSessionEnded {
			t.Errorf("event %s recorded a session end for a live session", e.Type)
		}
	}
	closed := 0
	for _, sess := range s.Tasks[task.ID].Sessions {
		if sess.Ref == "workspace:9" && sess.Closed {
			closed++
		}
	}
	if closed != 1 {
		t.Errorf("closed old sessions = %d, want 1", closed)
	}
}

func TestInstanceNewStartsFreshOverADeadSession(t *testing.T) {
	t.Parallel()
	p := spawnProject(t)
	p.HandoffTimeout = 300 * time.Millisecond
	task, b := instanceTask(t, p, "in-testing", "tester", false)

	res, err := p.Spawn(context.Background(), coordinator, b, task, t.TempDir(), "", false)
	if err != nil {
		t.Fatal(err)
	}
	if res.Resumed || b.startPlan.ResumeSessionID != "" {
		t.Errorf("resumed = %v, resume ID = %q, want a fresh start", res.Resumed, b.startPlan.ResumeSessionID)
	}
	if b.wakeCalled {
		t.Error("a dead session must not be asked for a handoff")
	}
	if res.Note != "instance: new; the previous session was closed" {
		t.Errorf("note = %q", res.Note)
	}
}

func TestInstanceNewWithNoSessionStartsOne(t *testing.T) {
	t.Parallel()
	p := spawnProject(t)
	task := spawnableTask(t, p, "in-testing")
	b := &fakeWakeBackend{fakeBackend: fakeBackend{name: "fake", startRef: "workspace:30"}}

	res, err := p.Spawn(context.Background(), coordinator, b, task, t.TempDir(), "", false)
	if err != nil {
		t.Fatal(err)
	}
	if res.Ref != "workspace:30" || res.Note != "" || b.wakeCalled {
		t.Errorf("result = %+v, wake = %v, want a plain start", res, b.wakeCalled)
	}
}

func TestInstanceReuseKeepsTheLiveSession(t *testing.T) {
	t.Parallel()
	p := spawnProject(t)
	p.HandoffTimeout = 300 * time.Millisecond
	task, b := instanceTask(t, p, "in-progress", "developer", true)

	res, err := p.Spawn(context.Background(), coordinator, b, task, t.TempDir(), "", false)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Reused || b.startCalled || b.wakeCalled || len(b.calls) != 0 {
		t.Errorf("result = %+v, calls = %v, want the live session kept and nothing closed", res, b.calls)
	}
}

func TestInstanceNewLeavesAnotherRolesSessionAlone(t *testing.T) {
	t.Parallel()
	p := spawnProject(t)
	p.HandoffTimeout = 300 * time.Millisecond
	task, b := instanceTask(t, p, "in-testing", "tester", true)
	mustRawEvent(t, p, coordinator, reviveBase, TypeSessionSpawned, task.ID, SessionSpawned{Agent: "developer", Name: "acs-test-" + task.ID + "-developer", Backend: "fake", Ref: "workspace:7"})

	if _, err := p.Spawn(context.Background(), coordinator, b, task, t.TempDir(), "", false); err != nil {
		t.Fatal(err)
	}
	for _, c := range b.calls {
		if c == "close:workspace:7" {
			t.Errorf("calls = %v, want the developer's session left alone", b.calls)
		}
	}
}

func TestInstanceNewDoesNotReplaceTheSessionOfAReturnFromAnInterrupt(t *testing.T) {
	t.Parallel()
	p := spawnProject(t)
	p.HandoffTimeout = 300 * time.Millisecond
	task, b := instanceTask(t, p, "in-testing", "tester", true)
	b.findFound, b.findRef = true, "workspace:9"

	if _, _, err := p.runAction(coordinator, task, "agent.spawn", profile.Transition{To: "in-testing", Return: true}, nil); err != nil {
		t.Fatal(err)
	}
	if b.wakeCalled && strings.Contains(b.wakeMessage, "handoff:") {
		t.Errorf("wake = %q, want no handoff request for a return from an interrupt", b.wakeMessage)
	}
	if len(b.calls) != 0 {
		t.Errorf("calls = %v, want the live session kept", b.calls)
	}
}

func TestAnUnsetInstanceKeepsALiveSessionAndResumesADeadOne(t *testing.T) {
	t.Parallel()
	setUnset := func(p *Project) {
		w := p.Profile.Workflows["delivery"]
		st := w.Statuses["in-progress"]
		st.Instance = ""
		w.Statuses["in-progress"] = st
	}

	t.Run("live", func(t *testing.T) {
		p := spawnProject(t)
		setUnset(p)
		task, b := instanceTask(t, p, "in-progress", "developer", true)
		res, err := p.Spawn(context.Background(), coordinator, b, task, t.TempDir(), "", false)
		if err != nil {
			t.Fatal(err)
		}
		if !res.Reused || b.startCalled || len(b.calls) != 0 {
			t.Errorf("result = %+v, calls = %v, want the live session kept", res, b.calls)
		}
	})

	t.Run("dead", func(t *testing.T) {
		p := spawnProject(t)
		setUnset(p)
		task, b := instanceTask(t, p, "in-progress", "developer", false)
		b.onStart = reportSessionStart(t, p, Actor{Name: "developer"}, task.ID)
		res, err := p.Spawn(context.Background(), coordinator, b, task, t.TempDir(), "", false)
		if err != nil {
			t.Fatal(err)
		}
		if !res.Resumed || b.startPlan.ResumeSessionID != "s-old" {
			t.Errorf("result = %+v, resume ID = %q, want s-old resumed", res, b.startPlan.ResumeSessionID)
		}
	})
}
