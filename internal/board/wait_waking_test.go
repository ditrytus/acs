package board

import (
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"testing"
	"time"

	"github.com/ditrytus/acs/internal/eventlog"
	"github.com/ditrytus/acs/internal/profile"
)

// injectEvent appends one event straight to the log, bypassing every
// [Project] method and its validation: these tests exercise
// [Project.classifyEvent] itself, against states no ordinary transition
// would necessarily reach on its own (a task forced into a status, an
// action.ran with a chosen Pass and Spawned).
func injectEvent(t *testing.T, p *Project, actor, typ, subject string, data any) {
	t.Helper()
	_, err := p.Log.Transact(func(events []eventlog.Event) ([]eventlog.Event, error) {
		e, err := eventlog.New(typ, subject, data)
		if err != nil {
			return nil, err
		}
		e.Actor = actor
		return []eventlog.Event{e}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// forceStatus moves task id straight to status, with a raw task.moved event
// that skips every transition rule: these tests need a task in a status no
// manual move reaches (for example "done", which only a trigger reaches), or
// simply need the setup to be actor- and history-independent.
func forceStatus(t *testing.T, p *Project, id, status string) {
	t.Helper()
	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	task, err := s.Task(id)
	if err != nil {
		t.Fatal(err)
	}
	injectEvent(t, p, "system", TypeTaskMoved, id, TaskMoved{From: task.Status, To: status})
}

// lastSeqNow returns the log's current last sequence, the "after" point a
// case's own event lands past.
func lastSeqNow(t *testing.T, p *Project) int {
	t.Helper()
	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	if len(s.events) == 0 {
		return 0
	}
	return s.events[len(s.events)-1].Seq()
}

// wakingCase is one row of [TestClassifyEventTable]: an event of typ, with
// data, on a task forced into status (or with no task at all, when status is
// ""), and whether [Project.classifyEvent] must call it waking when a
// different actor than the watcher recorded it. The watcher's own actor
// never counts as waking, whatever want says: [TestClassifyEventTable]
// checks that for every row on its own, without a separate table.
type wakingCase struct {
	name   string
	status string // "" means: no task; the event's subject is empty.
	typ    string
	data   any
	want   bool
}

// TestClassifyEventTable covers every event kind ACS-89 names, waking or
// quiet, each from a different actor and, in the same run, from the
// watcher's own actor — which must always be quiet, whatever the kind
// (acceptance criterion 1). [Project.stoppedIsWaking]'s own conditional
// case (session.stopped) is not here: it needs a task owned by the actor
// that stops, which this table's uniform "different actor" does not give
// it; [TestSessionStoppedIsWakingOnlyMidWork] and
// [TestSessionStoppedIsQuietRightAfterAHandOver] cover it instead.
func TestClassifyEventTable(t *testing.T) {
	t.Parallel()
	cases := []wakingCase{
		{"task.moved", "new", TypeTaskMoved, TaskMoved{From: "new", To: "in-progress"}, true},
		{"task.asked", "in-progress", TypeTaskAsked, TaskAsked{Kind: "decision", From: "in-progress", To: "awaiting-decision", Question: "which way?"}, true},
		{"session.waiting", "new", TypeSessionWaiting, SessionWaiting{Message: "a permission prompt"}, true},
		{"session.ended, active task", "in-progress", TypeSessionEnded, SessionEnded{Reason: "clear"}, true},
		{"session.ended, todo task", "new", TypeSessionEnded, SessionEnded{Reason: "clear"}, false},
		{"session.ended, no task", "", TypeSessionEnded, SessionEnded{Reason: "clear"}, true},
		{"check.ran, failed", "in-progress", TypeCheckRan, CheckRan{Command: "make check", Pass: false}, true},
		{"check.ran, passed", "in-progress", TypeCheckRan, CheckRan{Command: "make check", Pass: true}, false},
		{"action.ran, failed", "in-progress", TypeActionRan, ActionRan{Action: "branch.create", Pass: false}, true},
		{"action.ran, passed", "in-progress", TypeActionRan, ActionRan{Action: "branch.create", Pass: true}, false},
		{"action.ran, agent.spawn found", "in-progress", TypeActionRan, ActionRan{Action: "agent.spawn", Pass: true, Spawned: "found"}, true},
		{"action.ran, agent.spawn started", "in-progress", TypeActionRan, ActionRan{Action: "agent.spawn", Pass: true, Spawned: "started"}, false},
		{"note, active task", "in-progress", TypeTaskNoted, TaskNoted{Text: "status update"}, true},
		{"note, interrupt status", "awaiting-task", TypeTaskNoted, TaskNoted{Text: "status update"}, true},
		{"item.opened that holds nothing", "in-progress", TypeItemOpened, ItemOpened{Type: assumptionType, Args: map[string]string{"text": "a default"}}, false},
		{"item.opened that keeps the task in its status", "in-progress", TypeItemOpened, ItemOpened{Type: "question", Args: map[string]string{"text": "which way?"}}, true},
		{"note, todo task", "new", TypeTaskNoted, TaskNoted{Text: "status update"}, false},
		{"note, frozen non-interrupt task", "blocked", TypeTaskNoted, TaskNoted{Text: "status update"}, false},
		{"note, done task", "done", TypeTaskNoted, TaskNoted{Text: "status update"}, false},
		{"session.unwatched", "", TypeSessionUnwatched, SessionUnwatched{SessionID: "s-1"}, true},
		{"every other project-subject event", "", TypeProjectCreated, ProjectCreated{Name: "test"}, true},
		{"session.started", "in-progress", TypeSessionStarted, SessionStarted{}, false},
		{"session.turn-started, active task", "in-progress", TypeSessionTurnStarted, SessionTurnStarted{Text: "hello"}, false},
		{"session.turn-started, no task", "", TypeSessionTurnStarted, SessionTurnStarted{Text: "hello"}, false},
		{"session.prompt-queued, no task", "", TypeSessionPromptQueued, SessionPromptQueued{Text: "hello"}, false},
		{"task.linked", "in-progress", TypeTaskLinked, TaskLinked{Kind: "pr", URL: "https://example.invalid/1"}, false},
		{"task.assumed", "in-progress", TypeTaskAssumed, TaskAssumed{Text: "assumed a default"}, false},
		{"task.assumption-acked", "in-progress", TypeTaskAssumptionAcked, TaskAssumptionAcked{Sequences: []int{1}}, false},
		{"task.assumption-rejected", "done", TypeTaskAssumptionRejected, TaskAssumptionRejected{Sequence: 1, Note: "no"}, true},
		{"session.prompt-acked", "in-progress", TypeSessionPromptAcked, SessionPromptAcked{Agent: "developer", OldHash: "a", NewHash: "b"}, false},
		{"task.edited title, active task", "in-progress", TypeTaskEdited, TaskEdited{Title: &TaskEditText{From: "a", To: "b"}}, true},
		{"task.edited body, active task", "in-progress", TypeTaskEdited, TaskEdited{Body: &TaskEditText{From: "a", To: "b"}}, true},
		{"task.edited blockers, frozen task", "blocked", TypeTaskEdited, TaskEdited{BlockedBy: &TaskEditBlockedBy{To: []string{"X-1"}}}, true},
		{"task.edited priority, active task", "in-progress", TypeTaskEdited, TaskEdited{Priority: &TaskEditPriority{}}, false},
		{"task.edited body, todo task", "new", TypeTaskEdited, TaskEdited{Body: &TaskEditText{From: "a", To: "b"}}, false},
		{"approval.given", "in-progress", TypeApprovalGiven, ApprovalGiven{Note: "looks good"}, false},
	}

	// setup makes a fresh project for one run of c, with a task forced into
	// c.status if it names one, and returns the subject the case's own
	// event names. Each of the two actor variants below gets its own
	// project: some kinds (task.moved) change
	// the task's status themselves, so sharing one project between the two
	// runs would have the second see a task already moved by the first.
	setup := func(t *testing.T, c wakingCase) (p *Project, subject string) {
		t.Helper()
		p = personal(t)
		p.Profile.Legacy = legacyAssumptions
		if c.status == "" {
			return p, ""
		}
		task := mustCreate(t, p, "work")
		if c.status != "new" {
			forceStatus(t, p, task.ID, c.status)
		}
		return p, task.ID
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Run("different actor", func(t *testing.T) {
				p, subject := setup(t, c)
				after := lastSeqNow(t, p)
				injectEvent(t, p, human.Name, c.typ, subject, c.data)
				res, err := p.Wait(developer, WaitOptions{After: after, AfterSet: true, Poll: fastPoll, Timeout: 40 * time.Millisecond})
				if err != nil {
					t.Fatal(err)
				}
				if res.Matched != c.want {
					t.Errorf("matched = %v, want %v", res.Matched, c.want)
				}
			})

			t.Run("the watcher's own actor", func(t *testing.T) {
				p, subject := setup(t, c)
				after := lastSeqNow(t, p)
				injectEvent(t, p, developer.Name, c.typ, subject, c.data)
				res, err := p.Wait(developer, WaitOptions{After: after, AfterSet: true, Poll: fastPoll, Timeout: 40 * time.Millisecond})
				if err != nil {
					t.Fatal(err)
				}
				if res.Matched {
					t.Error("matched = true, want false: the watcher's own event is never waking")
				}
			})
		})
	}
}

// TestClassifyEventTaskCreatedIsWaking checks task.created on its own: the
// table above cannot give it a task already in a chosen status, because the
// event itself is what makes the task exist.
func TestClassifyEventTaskCreatedIsWaking(t *testing.T) {
	t.Parallel()
	p := personal(t)
	after := lastSeqNow(t, p)
	injectEvent(t, p, human.Name, TypeTaskCreated, "T-999",
		TaskCreated{ID: "T-999", Title: "new work", Type: "feature", Workflow: "delivery", Status: "new"})
	res, err := p.Wait(developer, WaitOptions{After: after, AfterSet: true, Poll: fastPoll, Timeout: 40 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	if !res.Matched {
		t.Error("matched = false, want true: a created task is always waking")
	}
}

// TestClassifyEventTaskMovedBySystemIsWaking checks the "by anyone, the
// system included" clause: [Project.Poll]'s own moves, recorded as the
// system actor, must wake a wait too.
func TestClassifyEventTaskMovedBySystemIsWaking(t *testing.T) {
	t.Parallel()
	p := personal(t)
	task := mustCreate(t, p, "work")
	after := lastSeqNow(t, p)
	injectEvent(t, p, "system", TypeTaskMoved, task.ID, TaskMoved{From: "new", To: "dropped"})
	res, err := p.Wait(developer, WaitOptions{After: after, AfterSet: true, Poll: fastPoll, Timeout: 40 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	if !res.Matched {
		t.Error("matched = false, want true: a system move is waking too")
	}
}

// TestSessionStoppedIsWakingOnlyMidWork covers acceptance criterion 2's
// second case: a session.stopped on a task the stopped session's agent type
// still owns, with nothing else having moved it, is waking — but only once
// the settle window actually ends, since [Project.stoppedIsWaking] must
// read the state as of the end of the window, not the moment the event
// itself landed.
func TestSessionStoppedIsWakingOnlyMidWork(t *testing.T) {
	t.Parallel()
	p := personal(t)
	task := mustCreate(t, p, "work")
	mustMove(t, p, coordinator, task.ID, "in-progress")
	after := lastSeqNow(t, p)

	injectEvent(t, p, developer.Name, TypeSessionStopped, task.ID, SessionStopped{SessionID: "s-dev", MessageTail: "stopped mid-work"})

	start := time.Now()
	res, err := p.Wait(coordinator, WaitOptions{After: after, AfterSet: true, Poll: fastPoll, Settle: 30 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	if !res.Matched {
		t.Fatal("matched = false, want true: nothing moved the task away from the developer that stopped")
	}
	if elapsed := time.Since(start); elapsed < 30*time.Millisecond {
		t.Errorf("wait returned after %s, before its 30ms settle window: it must not decide before settle ends", elapsed)
	}
}

// TestSessionStoppedIsQuietRightAfterAHandOver covers acceptance criterion
// 2's first case: a session.stopped whose task has already moved away from
// the stopped session's own agent type — a hand-over — is quiet by itself.
// The move itself is not in this wait's own tail (it happened before the
// wait's start point), isolating session.stopped's own classification.
func TestSessionStoppedIsQuietRightAfterAHandOver(t *testing.T) {
	t.Parallel()
	p := personal(t)
	task := mustCreate(t, p, "work")
	mustMove(t, p, coordinator, task.ID, "in-progress")
	mustMove(t, p, developer, task.ID, "review") // hand-over: the developer no longer owns the task
	after := lastSeqNow(t, p)

	injectEvent(t, p, developer.Name, TypeSessionStopped, task.ID, SessionStopped{SessionID: "s-dev", MessageTail: "done, handed over"})

	res, err := p.Wait(coordinator, WaitOptions{After: after, AfterSet: true, Poll: fastPoll, Timeout: 60 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	if res.Matched {
		t.Error("matched = true, want false: the developer no longer owns review, so its stop adds nothing")
	}
}

// TestSessionStoppedInsideTheSettleWindowReclassifiesQuiet checks that a
// session.stopped which first looks waking (the task is still the stopped
// session's own) does not, by itself, end a settling wait once a hand-over
// lands inside the same window: [Project.stoppedIsWaking] is read again at
// settle end, against the state that hand-over made.
func TestSessionStoppedInsideTheSettleWindowReclassifiesQuiet(t *testing.T) {
	t.Parallel()
	p := personal(t)
	task := mustCreate(t, p, "work")
	mustMove(t, p, coordinator, task.ID, "in-progress")
	after := lastSeqNow(t, p)

	injectEvent(t, p, developer.Name, TypeSessionStopped, task.ID, SessionStopped{SessionID: "s-dev", MessageTail: "stopping"})

	w := startWait(t, p, coordinator, WaitOptions{After: after, AfterSet: true, Settle: time.Minute})
	mustMove(t, p, developer, task.ID, "review") // a hand-over lands inside the settle window
	w.pass(t)
	w.clock.advance(2 * time.Minute)

	res := w.result(t)
	if !res.Matched {
		t.Fatal("matched = false, want true: the hand-over move is waking on its own")
	}
	var stoppedSeen, movedSeen bool
	for _, e := range res.Events {
		switch e.ShortType() {
		case TypeSessionStopped:
			stoppedSeen = true
		case TypeTaskMoved:
			movedSeen = true
		}
	}
	if !stoppedSeen || !movedSeen {
		t.Errorf("events = %v, want both the stop and the hand-over move printed together, one batch", res.Events)
	}
}

// TestWaitStaysAsleepWhenAStopTurnsQuietInsideItsWindow covers the branch of
// [Project.Wait] that un-arms the settle window. A session.stopped of the
// developer on a task that the developer still owns wakes the watcher and
// arms the window. The watcher's own move then takes the task out of the
// developer's status, so [Project.stoppedIsWaking] finds the stop quiet, and
// the move is quiet because the watcher made it. At the end of the window the
// tail holds nothing that wakes, and the wait has returned nothing. A later
// event that wakes the watcher starts a window of its own: the wait does not
// return at once, but only after that window.
func TestWaitStaysAsleepWhenAStopTurnsQuietInsideItsWindow(t *testing.T) {
	t.Parallel()
	p := personal(t)
	task := mustCreate(t, p, "work")
	mustMove(t, p, coordinator, task.ID, "in-progress")
	after := lastSeqNow(t, p)

	w := startWait(t, p, coordinator, WaitOptions{After: after, AfterSet: true, Settle: time.Minute})
	injectEvent(t, p, developer.Name, TypeSessionStopped, task.ID, SessionStopped{SessionID: "s-dev", MessageTail: "stopping"})
	w.pass(t) // the stop arms the window
	mustMove(t, p, coordinator, task.ID, "blocked")
	w.pass(t)
	w.clock.advance(2 * time.Minute) // the window ends
	w.pass(t)                        // fails the test if the wait ended on the quiet tail

	mustMove(t, p, human, task.ID, "in-progress") // wakes the watcher
	w.pass(t)                                     // fails the test if the wait ended on the stale deadline

	w.clock.advance(2 * time.Minute) // the window of the move ends
	res := w.result(t)
	if !res.Matched {
		t.Fatal("matched = false, want true: the move of the human wakes the watcher")
	}
	last := res.Events[len(res.Events)-1]
	if last.ShortType() != TypeTaskMoved || last.Actor != human.Name {
		t.Errorf("last event = %s by %s, want the task.moved by the human", last.ShortType(), last.Actor)
	}
}

// stepClock is a fake [time.Time] source for the settle and quiet-backlog
// tests: each call to now advances by step, whatever real time elapses
// between calls, and advance moves it by hand. With step 0, a settle window
// cannot end before the test advances the clock.
type stepClock struct {
	mu    sync.Mutex
	t     time.Time
	step  time.Duration
	reads int
	// stopped makes the next read end the goroutine that reads.
	stopped bool
}

func (c *stepClock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.stopped {
		runtime.Goexit()
	}
	c.reads++
	c.t = c.t.Add(c.step)
	return c.t
}

// stop ends the goroutine of a wait at its next read of the clock. A wait has
// no other way to be cancelled.
func (c *stepClock) stop() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.stopped = true
}

func (c *stepClock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(d)
}

func (c *stepClock) readCount() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.reads
}

// readsOfAFullPass is a number of clock reads that spans one whole pass of
// [Project.Wait] over the log. A pass reads the clock from one to five
// times, so 11 reads cover the rest of the current pass (at most 5), the
// whole of the next one (at most 5) and the start of one more.
const readsOfAFullPass = 11

type waitOutcome struct {
	res WaitResult
	err error
}

// runningWait is a [Project.Wait] in its own goroutine, on a clock that the
// test steps.
type runningWait struct {
	clock *stepClock
	done  chan waitOutcome
	ended chan struct{} // closed when the goroutine of the wait is gone
}

// startWait starts a wait, and returns after the wait has read the log in
// full at least once. The wait ends with the test at the latest. It counts
// reads of the clock, so it does not serve a wait with
// [WaitOptions.EveryEvent], which reads none.
func startWait(t *testing.T, p *Project, a Actor, opts WaitOptions) *runningWait {
	t.Helper()
	w := &runningWait{
		clock: &stepClock{t: time.Now()},
		done:  make(chan waitOutcome, 1),
		ended: make(chan struct{}),
	}
	p.now = w.clock.now
	if opts.Poll == 0 {
		opts.Poll = fastPoll
	}
	if opts.Timeout == 0 {
		opts.Timeout = hangLimit
	}
	t.Cleanup(func() {
		w.clock.stop()
		select {
		case <-w.ended:
		case <-time.After(hangLimit):
			t.Error("the wait did not end")
		}
	})
	go func() {
		defer close(w.ended)
		res, err := p.Wait(a, opts)
		w.done <- waitOutcome{res, err}
	}()
	w.pass(t)
	return w
}

// pass returns after the wait has made a whole pass over the log that began
// after the call. The test fails if the wait ends first.
func (w *runningWait) pass(t *testing.T) {
	t.Helper()
	want := w.clock.readCount() + readsOfAFullPass
	limit := time.After(hangLimit)
	for w.clock.readCount() < want {
		select {
		case o := <-w.done:
			t.Fatalf("the wait ended too early: %+v, %v", o.res, o.err)
		case <-limit:
			t.Fatal("the wait stopped reading the log")
		case <-time.After(time.Millisecond):
		}
	}
}

// result returns what the wait ended with.
func (w *runningWait) result(t *testing.T) WaitResult {
	t.Helper()
	select {
	case o := <-w.done:
		if o.err != nil {
			t.Fatal(o.err)
		}
		return o.res
	case <-time.After(hangLimit):
		t.Fatal("wait did not return")
		return WaitResult{}
	}
}

// TestStartWaitEndsItsWaitWithItsTest runs a test that returns while its wait
// is still open, as a failed assertion does.
func TestStartWaitEndsItsWaitWithItsTest(t *testing.T) {
	t.Parallel()
	p := personal(t) // outlives the subtest, so the wait cannot end for want of a log
	var w *runningWait
	t.Run("leaves its wait open", func(t *testing.T) {
		w = startWait(t, p, coordinator, WaitOptions{})
	})
	select {
	case <-w.ended:
	default:
		t.Fatal("the wait still runs after its test ended")
	}
}

// TestWaitSettlesABurstIntoOneBatch covers acceptance criterion 3's first
// case: five events landing within the settle window end the wait once,
// with all five printed, not five separate wake-ups.
func TestWaitSettlesABurstIntoOneBatch(t *testing.T) {
	t.Parallel()
	p := personal(t)
	task := mustCreate(t, p, "work")
	after := lastSeqNow(t, p)

	w := startWait(t, p, coordinator, WaitOptions{After: after, AfterSet: true, Settle: time.Minute})
	// The first event arms the settle window; the other four land inside it
	// and must be part of the same printed batch. human, not coordinator:
	// the watcher's own events are never waking.
	mustMove(t, p, human, task.ID, "in-progress")
	w.pass(t)
	for i := range 4 {
		if err := p.NoteTask(human, task.ID, "burst note"); err != nil {
			t.Fatalf("note %d: %v", i, err)
		}
	}
	w.pass(t)
	w.clock.advance(2 * time.Minute)

	res := w.result(t)
	if !res.Matched {
		t.Fatal("matched = false, want true")
	}
	if len(res.Events) != 5 {
		t.Errorf("events = %d, want 5: the move and all four notes in one batch", len(res.Events))
	}
}

// TestWaitSettleZeroEndsOnTheFirstWakingEvent covers acceptance criterion
// 3's second case: Settle 0 turns settling off, so a wait ends the moment
// it finds the first waking event, the same as before settling existed.
func TestWaitSettleZeroEndsOnTheFirstWakingEvent(t *testing.T) {
	t.Parallel()
	p := personal(t)
	task := mustCreate(t, p, "work")
	mustMove(t, p, coordinator, task.ID, "in-progress")
	after := lastSeqNow(t, p)

	if err := p.NoteTask(human, task.ID, "one waking note"); err != nil {
		t.Fatal(err)
	}
	// The clock stands still. If Settle 0 armed a window of some length by
	// mistake, the window would never end, and the wait would give up at its
	// timeout with no match.
	p.now = (&stepClock{t: time.Now()}).now
	res, err := p.Wait(developer, WaitOptions{After: after, AfterSet: true, Poll: fastPoll, Settle: 0, Timeout: hangLimit})
	if err != nil {
		t.Fatal(err)
	}
	if !res.Matched || len(res.Events) != 1 {
		t.Fatalf("res = %+v", res)
	}
}

// TestWaitEndsOnMaxQuietBacklogCount covers acceptance criterion 3's third
// case: a pure quiet stream, with no waking event ever, still cannot
// accumulate without limit — 50 events end the wait, printed as a match.
func TestWaitEndsOnMaxQuietBacklogCount(t *testing.T) {
	t.Parallel()
	p := personal(t)
	task := mustCreate(t, p, "work") // "new": a note here is quiet
	after := lastSeqNow(t, p)

	for i := range maxQuietBacklog {
		if err := p.NoteTask(human, task.ID, "quiet note"); err != nil {
			t.Fatalf("note %d: %v", i, err)
		}
	}

	res, err := p.Wait(developer, WaitOptions{After: after, AfterSet: true, Poll: fastPoll, Settle: time.Hour, Timeout: hangLimit})
	if err != nil {
		t.Fatal(err)
	}
	if !res.Matched {
		t.Fatal("matched = false, want true: 50 quiet events must end the wait on their own")
	}
	if len(res.Events) != maxQuietBacklog {
		t.Errorf("events = %d, want %d", len(res.Events), maxQuietBacklog)
	}
}

// TestWaitEndsOnMaxQuietBacklogAge covers acceptance criterion 3's third
// case, the 30-minute half: a fake clock that advances by a minute on
// every read lets the test reach that age in a handful of real, fast
// iterations instead of an actual 30-minute sleep.
func TestWaitEndsOnMaxQuietBacklogAge(t *testing.T) {
	t.Parallel()
	p := personal(t)
	task := mustCreate(t, p, "work") // "new": a note here is quiet
	after := lastSeqNow(t, p)
	if err := p.NoteTask(human, task.ID, "one quiet note"); err != nil {
		t.Fatal(err)
	}

	clock := &stepClock{t: time.Now(), step: time.Minute}
	p.now = clock.now

	res, err := p.Wait(developer, WaitOptions{After: after, AfterSet: true, Poll: fastPoll, Settle: time.Hour, Timeout: hangLimit})
	if err != nil {
		t.Fatal(err)
	}
	if !res.Matched {
		t.Fatal("matched = false, want true: 30 simulated minutes must end the wait on their own")
	}
	if len(res.Events) != 1 {
		t.Errorf("events = %d, want 1", len(res.Events))
	}
}

// TestWaitQuietLimitsCountOnlyOtherActors shows that the events of the caller
// alone never end a wait, by their number or by their age, and that the limits
// count from the events of another actor.
func TestWaitQuietLimitsCountOnlyOtherActors(t *testing.T) {
	t.Parallel()
	// A clock that gains the whole age at each read passes that limit in the
	// first turn of a wait. A clock with no step never passes it, so only the
	// limit of events can end the wait.
	for _, tc := range []struct {
		name        string
		own, others int
		step        time.Duration
		ends        bool
	}{
		{name: "one event of the caller, past the age", own: 1, step: maxQuietBacklogAge},
		{name: "the limit of events of the caller", own: maxQuietBacklog},
		{name: "the caller's events do not fill the limit of another's", own: maxQuietBacklog, others: 1},
		{name: "another's event past the age, among the caller's", own: maxQuietBacklog, others: 1, step: maxQuietBacklogAge, ends: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			p := personal(t)
			task := mustCreate(t, p, "work") // "new": a note here is quiet
			after := lastSeqNow(t, p)
			for range tc.own {
				if err := p.NoteTask(developer, task.ID, "my own note"); err != nil {
					t.Fatal(err)
				}
			}
			for range tc.others {
				if err := p.NoteTask(human, task.ID, "quiet note"); err != nil {
					t.Fatal(err)
				}
			}
			p.now = (&stepClock{t: time.Now(), step: tc.step}).now

			// A wait that must go on ends only by its timeout. A wait that
			// must end does so long before hangLimit.
			timeout := 500 * time.Millisecond
			if tc.ends {
				timeout = hangLimit
			}
			res, err := p.Wait(developer, WaitOptions{After: after, AfterSet: true, Poll: fastPoll, Settle: time.Hour, Timeout: timeout})
			if err != nil {
				t.Fatal(err)
			}
			if res.Matched != tc.ends {
				t.Fatalf("matched = %v, want %v", res.Matched, tc.ends)
			}
			if tc.ends && len(res.Events) != tc.own+tc.others {
				t.Errorf("events = %d, want %d: the result keeps the caller's own", len(res.Events), tc.own+tc.others)
			}
		})
	}
}

// TestWaitEveryEventRestoresTheOldBehaviour covers acceptance criterion 3's
// fourth case: with EveryEvent, a quiet event (a note on a todo task) ends
// the wait at once, with no settling and no waking classification at all —
// today's behaviour, unchanged.
func TestWaitEveryEventRestoresTheOldBehaviour(t *testing.T) {
	t.Parallel()
	p := personal(t)
	task := mustCreate(t, p, "work") // "new": a note here would be quiet under the new rules
	after := lastSeqNow(t, p)

	if err := p.NoteTask(human, task.ID, "an ordinary quiet note"); err != nil {
		t.Fatal(err)
	}
	// A settle window of an hour would outlast the timeout, if EveryEvent
	// settled at all.
	res, err := p.Wait(developer, WaitOptions{After: after, AfterSet: true, Poll: fastPoll, EveryEvent: true, Settle: time.Hour, Timeout: hangLimit})
	if err != nil {
		t.Fatal(err)
	}
	if !res.Matched || len(res.Events) != 1 {
		t.Fatalf("res = %+v, want one matched event, waking classification skipped entirely", res)
	}
}

// genericProfile names its statuses and agent types nothing acs's own code
// ever spells out ("zorp" the owner, "zorping" the active status,
// "zorp-blocked" a frozen non-interrupt one), so that a test against it can
// only pass if the owner and category rules read the profile, never a
// literal built into the engine.
const genericProfile = `
profile: generic
agents:
  coordinator: {}
  zorp: {model: sonnet}
task_types: {gizmo: assembly}
workflows:
  assembly:
    statuses:
      queued:       {category: todo,   owner: coordinator}
      zorping:      {category: active, owner: zorp}
      zorp-blocked: {category: frozen, owner: human}
      shipped:      {category: done,   final: true}
    transitions:
      start: {from: queued, to: zorping, restrict: [coordinator, human]}
      hold:  {from: zorping, to: zorp-blocked, restrict: [zorp, coordinator]}
      ship:  {from: zorping, to: shipped, restrict: [zorp, coordinator]}
`

// TestClassifyEventUsesOnlyTheMergedProfile is ACS-89's guard test
// (acceptance criterion 4): it runs the same [Project.classifyEvent]
// decisions — a note on an active task, a note on a todo task, and
// [Project.stoppedIsWaking]'s own ownership check — against [genericProfile],
// whose status and agent type names never appear anywhere in acs's own
// source. If classifyEvent read a hardcoded name instead of
// [Project.Status] and [profile.Status.Owner], every case here would answer
// wrongly, because "zorping" and "zorp" are not names the engine knows.
func TestClassifyEventUsesOnlyTheMergedProfile(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "profile.yaml")
	if err := os.WriteFile(path, []byte(genericProfile), 0o644); err != nil {
		t.Fatal(err)
	}
	p := newProject(t, path)
	watcher := Actor{Name: "coordinator"}
	worker := Actor{Name: "zorp"}

	task, err := p.CreateTask(human, NewTask{Title: "widget", Type: "gizmo"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.MoveTask(human, Move{ID: task.ID, To: "zorping"}); err != nil {
		t.Fatal(err)
	}

	t.Run("a note on the active status is waking", func(t *testing.T) {
		after := lastSeqNow(t, p)
		if err := p.NoteTask(human, task.ID, "progress"); err != nil {
			t.Fatal(err)
		}
		res, err := p.Wait(watcher, WaitOptions{After: after, AfterSet: true, Poll: fastPoll, Timeout: 40 * time.Millisecond})
		if err != nil {
			t.Fatal(err)
		}
		if !res.Matched {
			t.Error("matched = false, want true: the status category came from the profile, not a hardcoded name")
		}
	})

	t.Run("a session.stopped whose owner still holds the task is waking", func(t *testing.T) {
		after := lastSeqNow(t, p)
		injectEvent(t, p, worker.Name, TypeSessionStopped, task.ID, SessionStopped{SessionID: "s-zorp"})
		res, err := p.Wait(watcher, WaitOptions{After: after, AfterSet: true, Poll: fastPoll, Settle: 20 * time.Millisecond, Timeout: hangLimit})
		if err != nil {
			t.Fatal(err)
		}
		if !res.Matched {
			t.Error("matched = false, want true: the owner check came from the profile's status, not a hardcoded agent type name")
		}
	})

	if _, err := p.MoveTask(worker, Move{ID: task.ID, To: "zorp-blocked"}); err != nil {
		t.Fatal(err)
	}

	t.Run("a session.stopped after the owner moved the task away is quiet", func(t *testing.T) {
		after := lastSeqNow(t, p)
		injectEvent(t, p, worker.Name, TypeSessionStopped, task.ID, SessionStopped{SessionID: "s-zorp"})
		res, err := p.Wait(watcher, WaitOptions{After: after, AfterSet: true, Poll: fastPoll, Timeout: 40 * time.Millisecond})
		if err != nil {
			t.Fatal(err)
		}
		if res.Matched {
			t.Error("matched = true, want false: zorp-blocked is not owned by zorp, whatever the engine hardcodes it would have to know that name to get this right")
		}
	})
}

func TestAnItemClosedWakesOnlyForAnObjection(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		outcome string
		want    bool
	}{{outcomeAcknowledge, false}, {profile.ItemOutcomeWithdraw, false}, {outcomeReject, true}} {
		t.Run(tc.outcome, func(t *testing.T) {
			t.Parallel()
			p := personal(t)
			id, seq := assumed(t, p)
			if err := p.CloseItem(human, "", id, seq, tc.outcome, "why"); err != nil {
				t.Fatal(err)
			}
			s := mustState(t, p)
			events, err := s.Tasks[id].Events()
			if err != nil {
				t.Fatal(err)
			}
			if got := unwrap(p.classifyEvent(s, events[len(events)-1], profile.ActorCoordinator)); got != tc.want {
				t.Errorf("waking = %v, want %v", got, tc.want)
			}
		})
	}
}
