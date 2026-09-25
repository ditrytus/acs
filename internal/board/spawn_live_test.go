package board

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ditrytus/acs/internal/harness"
)

// TestSpawnFindsALiveSessionFromTheLogBeforeAskingTheBackend proves the
// primary check: a second spawn right after the first finds the live
// session in the log, and never even asks the backend to look for one by
// title, although the status has instance: reuse.
func TestSpawnFindsALiveSessionFromTheLogBeforeAskingTheBackend(t *testing.T) {
	p := spawnProject(t)
	task := spawnableTask(t, p, "in-progress")
	b := &fakeBackend{name: "fake", startRef: "workspace:30"}

	first, err := p.Spawn(context.Background(), developer, b, task, t.TempDir(), "", false)
	if err != nil {
		t.Fatal(err)
	}
	if first.Reused {
		t.Fatal("the first spawn must start a session, not find one")
	}

	b.findCalled, b.startCalled = false, false
	second, err := p.Spawn(context.Background(), developer, b, task, t.TempDir(), "", false)
	if err != nil {
		t.Fatal(err)
	}
	if b.findCalled {
		t.Error("a live session from the log must not need the backend's Find")
	}
	if b.startCalled {
		t.Error("a live session from the log must not start a second one")
	}
	if !second.Reused || second.Ref != first.Ref {
		t.Errorf("second spawn = %+v, want it to reuse %q", second, first.Ref)
	}
}

// TestSpawnStartsANewSessionAfterTheOldOneEnded proves that a session.ended
// hook event ends the log's own liveness, so the next spawn starts instead
// of finding the old one.
func TestSpawnStartsANewSessionAfterTheOldOneEnded(t *testing.T) {
	p := spawnProject(t)
	task := spawnableTask(t, p, "in-progress")
	b := &fakeBackend{name: "fake", startRef: "workspace:40"}
	if _, err := p.Spawn(context.Background(), developer, b, task, t.TempDir(), "", false); err != nil {
		t.Fatal(err)
	}

	if err := p.RecordHook(developer, task.ID, harness.HookSessionEnd, harness.HookData{SessionID: "s-1"}); err != nil {
		t.Fatal(err)
	}

	b.startRef = "workspace:41"
	res, err := p.Spawn(context.Background(), developer, b, task, t.TempDir(), "", false)
	if err != nil {
		t.Fatal(err)
	}
	if res.Reused || res.Ref != "workspace:41" {
		t.Errorf("result = %+v, want a fresh start once the old session ended", res)
	}
}

// TestSpawnRecordsAFoundSessionUnderANewReference is ACS-104's own
// acceptance criterion: once the log's own liveness check says no (a
// session.ended hook event, here, the same as
// [TestSpawnStartsANewSessionAfterTheOldOneEnded]), instance: reuse asks
// the backend to find one by title, and if it finds the very session the
// log already had for the agent — just under a reference nothing has
// recorded, the way a backend that restarts can renumber every session it
// runs — Spawn records that too, instead of silently reporting a reference
// the log would otherwise never learn. The fold updates the task's
// existing session in place: still exactly one, now under the new
// reference, not a second one alongside it.
func TestSpawnRecordsAFoundSessionUnderANewReference(t *testing.T) {
	p := spawnProject(t)
	task := spawnableTask(t, p, "in-progress")
	b := &fakeBackend{name: "fake", startRef: "workspace:44"}
	first, err := p.Spawn(context.Background(), developer, b, task, t.TempDir(), "", false)
	if err != nil {
		t.Fatal(err)
	}

	if err := p.RecordHook(developer, task.ID, harness.HookSessionEnd, harness.HookData{SessionID: "s-1"}); err != nil {
		t.Fatal(err)
	}

	b.findFound, b.findRef = true, "workspace:6"
	res, err := p.Spawn(context.Background(), developer, b, task, t.TempDir(), "", false)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Reused || res.Ref != "workspace:6" || res.PrevRef != first.Ref {
		t.Errorf("result = %+v, want it to reuse workspace:6 with PrevRef %q", res, first.Ref)
	}

	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	sessions := s.Tasks[task.ID].Sessions
	if len(sessions) != 1 {
		t.Fatalf("Sessions = %+v, want exactly one: the fold must update it in place, not add a second", sessions)
	}
	if sessions[0].Ref != "workspace:6" || sessions[0].Closed {
		t.Errorf("Sessions[0] = %+v, want Ref workspace:6, not closed", sessions[0])
	}
}

// TestSpawnReuseWithNoPriorSessionRecordsNothing proves the other half:
// when the backend finds a session by title but the log never recorded one
// for this agent at all — a human started it by hand, matching d09's own
// decision — Spawn reports it found without recording anything, the same
// as [TestSpawnReuseRecordsNoSession]. There is no reference for "found
// under a new one" to differ from.
func TestSpawnReuseWithNoPriorSessionRecordsNothing(t *testing.T) {
	p := spawnProject(t)
	task := spawnableTask(t, p, "in-progress")
	b := &fakeBackend{name: "fake", findFound: true, findRef: "workspace:7"}

	res, err := p.Spawn(context.Background(), developer, b, task, t.TempDir(), "", false)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Reused || res.Ref != "workspace:7" || res.PrevRef != "" {
		t.Errorf("result = %+v, want it found with no PrevRef", res)
	}

	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	if sessions := s.Tasks[task.ID].Sessions; len(sessions) != 0 {
		t.Errorf("Sessions = %+v, want none recorded", sessions)
	}
}

// TestSpawnStartsANewSessionAfterAgentsCloseClosedTheOldOne proves the other
// event that ends liveness: a session.closed event, the same one
// agents.close records.
func TestSpawnStartsANewSessionAfterAgentsCloseClosedTheOldOne(t *testing.T) {
	p := spawnProject(t)
	task := spawnableTask(t, p, "in-progress")
	b := &fakeBackend{name: "fake", startRef: "workspace:42"}
	first, err := p.Spawn(context.Background(), developer, b, task, t.TempDir(), "", false)
	if err != nil {
		t.Fatal(err)
	}

	mustRawEvent(t, p, coordinator, p.Log.Now(), TypeSessionClosed, task.ID, SessionClosed{Backend: "fake", Ref: first.Ref, Result: CloseClosed})

	b.startRef = "workspace:43"
	res, err := p.Spawn(context.Background(), developer, b, task, t.TempDir(), "", false)
	if err != nil {
		t.Fatal(err)
	}
	if res.Reused || res.Ref != "workspace:43" {
		t.Errorf("result = %+v, want a fresh start once agents.close closed the old session", res)
	}
}

// TestSpawnStartsANewSessionAfterTheOldOneIsLost proves the 10-minute grace
// period: a session.spawned event with no hook event yet still counts as
// live within it, and no longer does once it passes, using a fake clock so
// the test does not actually wait.
func TestSpawnStartsANewSessionAfterTheOldOneIsLost(t *testing.T) {
	p := spawnProject(t)
	task := spawnableTask(t, p, "in-progress")
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	p.Log.Now = func() time.Time { return start }

	b := &fakeBackend{name: "fake", startRef: "workspace:50"}
	if _, err := p.Spawn(context.Background(), developer, b, task, t.TempDir(), "", false); err != nil {
		t.Fatal(err)
	}

	p.Log.Now = func() time.Time { return start.Add(9 * time.Minute) }
	stillLive, err := p.Spawn(context.Background(), developer, b, task, t.TempDir(), "", false)
	if err != nil {
		t.Fatal(err)
	}
	if !stillLive.Reused {
		t.Error("within 10 minutes, and with no hook event yet, the session must still count as live")
	}

	p.Log.Now = func() time.Time { return start.Add(11 * time.Minute) }
	b.startRef = "workspace:51"
	res, err := p.Spawn(context.Background(), developer, b, task, t.TempDir(), "", false)
	if err != nil {
		t.Fatal(err)
	}
	if res.Reused || res.Ref != "workspace:51" {
		t.Errorf("result = %+v, want a fresh start once the old spawn is lost", res)
	}
}

// TestSpawnFailedStartRecordsSessionClosedFailed proves that a backend that
// fails to start a session leaves a session.closed event with the result
// "failed", and that this does not block the next spawn.
func TestSpawnFailedStartRecordsSessionClosedFailed(t *testing.T) {
	p := spawnProject(t)
	task := spawnableTask(t, p, "in-progress")
	startErr := errors.New("boom")
	b := &fakeBackend{name: "fake", startErr: startErr}

	if _, err := p.Spawn(context.Background(), developer, b, task, t.TempDir(), "", false); !errors.Is(err, startErr) {
		t.Fatalf("err = %v, want it to wrap %v", err, startErr)
	}

	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	tt := s.Tasks[task.ID]
	if len(tt.Sessions) != 0 {
		t.Errorf("Sessions = %+v, want none: a failed start records no session.spawned", tt.Sessions)
	}
	var sawFailed bool
	for _, e := range tt.Events {
		if e.ShortType() != TypeSessionClosed {
			continue
		}
		var d SessionClosed
		if err := e.DecodeData(&d); err != nil {
			t.Fatal(err)
		}
		if d.Result == CloseFailed && d.Backend == "fake" {
			sawFailed = true
		}
	}
	if !sawFailed {
		t.Error(`a failed start must leave a session.closed event with the result "failed"`)
	}

	b.startErr, b.startRef = nil, "workspace:60"
	res, err := p.Spawn(context.Background(), developer, b, task, t.TempDir(), "", false)
	if err != nil {
		t.Fatal(err)
	}
	if res.Reused || res.Ref != "workspace:60" {
		t.Errorf("result = %+v, want the next spawn to start a fresh session", res)
	}
}

// TestSpawnForceNewRefusesANonHuman proves that --force-new, in
// [Project.Spawn], is refused for anyone but a human.
func TestSpawnForceNewRefusesANonHuman(t *testing.T) {
	p := spawnProject(t)
	task := spawnableTask(t, p, "in-progress")
	b := &fakeBackend{name: "fake", startRef: "workspace:70"}

	if _, err := p.Spawn(context.Background(), developer, b, task, t.TempDir(), "", true); err == nil {
		t.Fatal("--force-new must be refused for a non-human actor")
	}
	if b.startCalled {
		t.Error("a refused --force-new must not start a session")
	}
}

// TestSpawnForceNewStartsOverALiveSession proves that a human can start a
// second session over a live one with --force-new, for a session that
// hangs.
func TestSpawnForceNewStartsOverALiveSession(t *testing.T) {
	p := spawnProject(t)
	task := spawnableTask(t, p, "in-progress")
	b := &fakeBackend{name: "fake", startRef: "workspace:80"}
	if _, err := p.Spawn(context.Background(), developer, b, task, t.TempDir(), "", false); err != nil {
		t.Fatal(err)
	}

	b.startRef = "workspace:81"
	res, err := p.Spawn(context.Background(), human, b, task, t.TempDir(), "", true)
	if err != nil {
		t.Fatal(err)
	}
	if res.Reused || res.Ref != "workspace:81" {
		t.Errorf("result = %+v, want --force-new to start a second session for a human", res)
	}
}

// TestLiveSessionRefsFiltersByBackendAndLiveness proves that
// [liveSessionRefs] collects only the references of sessions whose last
// recorded backend matches, and only while they are still live: a task
// with two agent types, one on the requested backend and one on a
// different one, and a session that has since ended.
func TestLiveSessionRefsFiltersByBackendAndLiveness(t *testing.T) {
	p := spawnProject(t)
	live := spawnableTask(t, p, "in-progress")
	b := &fakeBackend{name: "cmux", startRef: "workspace:1"}
	if _, err := p.Spawn(context.Background(), developer, b, live, t.TempDir(), "", false); err != nil {
		t.Fatal(err)
	}

	ended := spawnableTask(t, p, "in-progress")
	be := &fakeBackend{name: "cmux", startRef: "workspace:2"}
	if _, err := p.Spawn(context.Background(), developer, be, ended, t.TempDir(), "", false); err != nil {
		t.Fatal(err)
	}
	if err := p.RecordHook(developer, ended.ID, harness.HookSessionEnd, harness.HookData{SessionID: "s-1"}); err != nil {
		t.Fatal(err)
	}

	other := spawnableTask(t, p, "in-progress")
	bo := &fakeBackend{name: "terminal", startRef: "terminal:1"}
	if _, err := p.Spawn(context.Background(), developer, bo, other, t.TempDir(), "", false); err != nil {
		t.Fatal(err)
	}

	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	got := liveSessionRefs(s, "cmux", p.Log.Now())
	if len(got) != 1 || got[0] != "workspace:1" {
		t.Errorf("liveSessionRefs = %v, want exactly [workspace:1]", got)
	}
}

// countingBackend is a [Backend] safe for more than one goroutine to share:
// [TestSpawnConcurrentCallsStartOnlyOneSession] needs one, unlike
// [fakeBackend], whose fields are not synchronized.
type countingBackend struct {
	name   string
	starts int32
}

func (b *countingBackend) Name() string { return b.name }

func (b *countingBackend) Find(context.Context, string) (string, bool, error) {
	return "", false, nil
}

// Start sleeps briefly before it returns, widening the window in which a
// second, concurrent call could wrongly also decide to start.
func (b *countingBackend) Start(context.Context, SpawnPlan) (StartResult, error) {
	n := atomic.AddInt32(&b.starts, 1)
	time.Sleep(20 * time.Millisecond)
	return StartResult{Ref: fmt.Sprintf("workspace:%d", n)}, nil
}

func (b *countingBackend) Confirm(context.Context, string) (bool, error) { return true, nil }

func (b *countingBackend) Close(context.Context, string, string) (string, error) {
	return CloseClosed, nil
}

func (b *countingBackend) CallerRef() (string, bool) { return "", false }

// TestSpawnConcurrentCallsStartOnlyOneSession proves the hard case: two
// spawns of the same task's agent at the same moment must not both pass the
// check. [withSpawnLock] serializes them, so only one ever calls
// [Backend.Start].
func TestSpawnConcurrentCallsStartOnlyOneSession(t *testing.T) {
	p := spawnProject(t)
	task := spawnableTask(t, p, "in-progress")
	b := &countingBackend{name: "fake"}
	cwd := t.TempDir()

	const n = 5
	var wg sync.WaitGroup
	results := make([]SpawnResult, n)
	errs := make([]error, n)
	for i := range n {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			results[i], errs[i] = p.Spawn(context.Background(), developer, b, task, cwd, "", false)
		}(i)
	}
	wg.Wait()

	for i, err := range errs {
		if err != nil {
			t.Fatalf("spawn %d: %v", i, err)
		}
	}
	if got := atomic.LoadInt32(&b.starts); got != 1 {
		t.Errorf("Backend.Start ran %d times, want exactly 1", got)
	}
	var started, reused int
	for _, r := range results {
		if r.Reused {
			reused++
		} else {
			started++
		}
	}
	if started != 1 || reused != n-1 {
		t.Errorf("started = %d, reused = %d, want 1 and %d", started, reused, n-1)
	}
}
