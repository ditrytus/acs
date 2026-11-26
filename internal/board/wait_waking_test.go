package board

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/ditrytus/acs/internal/eventlog"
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
	if len(s.Events) == 0 {
		return 0
	}
	return s.Events[len(s.Events)-1].Seq()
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
	cases := []wakingCase{
		{"task.moved", "new", TypeTaskMoved, TaskMoved{From: "new", To: "in-progress"}, true},
		{"task.asked", "in-progress", TypeTaskAsked, TaskAsked{Kind: "decision", From: "in-progress", To: "awaiting-decision", Question: "which way?"}, true},
		{"task.answered", "awaiting-decision", TypeTaskAnswered, TaskAnswered{From: "awaiting-decision", To: "in-progress", Answer: "this way"}, true},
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
		{"note, interrupt status", "awaiting-decision", TypeTaskNoted, TaskNoted{Text: "status update"}, true},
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
	// project: some kinds (task.moved, task.asked, task.answered) change
	// the task's status themselves, so sharing one project between the two
	// runs would have the second see a task already moved by the first.
	setup := func(t *testing.T, c wakingCase) (p *Project, subject string) {
		t.Helper()
		p = personal(t)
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
	p := personal(t)
	task := mustCreate(t, p, "work")
	mustMove(t, p, coordinator, task.ID, "in-progress")
	after := lastSeqNow(t, p)

	injectEvent(t, p, developer.Name, TypeSessionStopped, task.ID, SessionStopped{SessionID: "s-dev", MessageTail: "stopping"})

	done := make(chan WaitResult, 1)
	go func() {
		res, err := p.Wait(coordinator, WaitOptions{After: after, AfterSet: true, Poll: fastPoll, Settle: 300 * time.Millisecond, Timeout: 2 * time.Second})
		if err != nil {
			t.Error(err)
			return
		}
		done <- res
	}()

	time.Sleep(30 * time.Millisecond)
	mustMove(t, p, developer, task.ID, "review") // a hand-over lands inside the settle window

	res := <-done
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

// stepClock is a fake [time.Time] source for the settle and quiet-backlog
// tests below: each call to now advances by step, whatever real time
// elapses between calls. A scenario that spans minutes then runs in
// however long the real polling itself takes, not the minutes it simulates.
type stepClock struct {
	t    time.Time
	step time.Duration
}

func (c *stepClock) now() time.Time {
	c.t = c.t.Add(c.step)
	return c.t
}

// TestWaitSettlesABurstIntoOneBatch covers acceptance criterion 3's first
// case: five events landing within the settle window end the wait once,
// with all five printed, not five separate wake-ups.
func TestWaitSettlesABurstIntoOneBatch(t *testing.T) {
	p := personal(t)
	task := mustCreate(t, p, "work")
	after := lastSeqNow(t, p)

	done := make(chan WaitResult, 1)
	go func() {
		res, err := p.Wait(coordinator, WaitOptions{After: after, AfterSet: true, Poll: fastPoll, Settle: 200 * time.Millisecond, Timeout: 2 * time.Second})
		if err != nil {
			t.Error(err)
			return
		}
		done <- res
	}()

	time.Sleep(20 * time.Millisecond)
	// The first event arms the settle window; the other four must still
	// land inside it and be part of the same printed batch. human, not
	// coordinator: the watcher's own events are never waking.
	mustMove(t, p, human, task.ID, "in-progress")
	for i := range 4 {
		if err := p.NoteTask(human, task.ID, "burst note"); err != nil {
			t.Fatalf("note %d: %v", i, err)
		}
		time.Sleep(5 * time.Millisecond)
	}

	select {
	case res := <-done:
		if !res.Matched {
			t.Fatal("matched = false, want true")
		}
		if len(res.Events) != 5 {
			t.Errorf("events = %d, want 5: the move and all four notes in one batch", len(res.Events))
		}
	case <-time.After(2 * time.Second):
		t.Fatal("wait did not return")
	}
}

// TestWaitSettleZeroEndsOnTheFirstWakingEvent covers acceptance criterion
// 3's second case: Settle 0 turns settling off, so a wait ends the moment
// it finds the first waking event, the same as before settling existed.
func TestWaitSettleZeroEndsOnTheFirstWakingEvent(t *testing.T) {
	p := personal(t)
	task := mustCreate(t, p, "work")
	mustMove(t, p, coordinator, task.ID, "in-progress")
	after := lastSeqNow(t, p)

	if err := p.NoteTask(human, task.ID, "one waking note"); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	res, err := p.Wait(developer, WaitOptions{After: after, AfterSet: true, Poll: fastPoll, Settle: 0})
	if err != nil {
		t.Fatal(err)
	}
	if elapsed := time.Since(start); elapsed > fastPoll*4 {
		t.Errorf("wait took %s, want it to return at once (poll is %s)", elapsed, fastPoll)
	}
	if !res.Matched || len(res.Events) != 1 {
		t.Fatalf("res = %+v", res)
	}
}

// TestWaitEndsOnMaxQuietBacklogCount covers acceptance criterion 3's third
// case: a pure quiet stream, with no waking event ever, still cannot
// accumulate without limit — 50 events end the wait, printed as a match.
func TestWaitEndsOnMaxQuietBacklogCount(t *testing.T) {
	p := personal(t)
	task := mustCreate(t, p, "work") // "new": a note here is quiet
	after := lastSeqNow(t, p)

	for i := range maxQuietBacklog {
		if err := p.NoteTask(human, task.ID, "quiet note"); err != nil {
			t.Fatalf("note %d: %v", i, err)
		}
	}

	res, err := p.Wait(developer, WaitOptions{After: after, AfterSet: true, Poll: fastPoll, Settle: time.Hour, Timeout: 2 * time.Second})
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
	p := personal(t)
	task := mustCreate(t, p, "work") // "new": a note here is quiet
	after := lastSeqNow(t, p)
	if err := p.NoteTask(human, task.ID, "one quiet note"); err != nil {
		t.Fatal(err)
	}

	clock := &stepClock{t: time.Now(), step: time.Minute}
	p.now = clock.now

	res, err := p.Wait(developer, WaitOptions{After: after, AfterSet: true, Poll: fastPoll, Settle: time.Hour, Timeout: 5 * time.Second})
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

// TestWaitEveryEventRestoresTheOldBehaviour covers acceptance criterion 3's
// fourth case: with EveryEvent, a quiet event (a note on a todo task) ends
// the wait at once, with no settling and no waking classification at all —
// today's behaviour, unchanged.
func TestWaitEveryEventRestoresTheOldBehaviour(t *testing.T) {
	p := personal(t)
	task := mustCreate(t, p, "work") // "new": a note here would be quiet under the new rules
	after := lastSeqNow(t, p)

	if err := p.NoteTask(human, task.ID, "an ordinary quiet note"); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	res, err := p.Wait(developer, WaitOptions{After: after, AfterSet: true, Poll: fastPoll, EveryEvent: true})
	if err != nil {
		t.Fatal(err)
	}
	if elapsed := time.Since(start); elapsed > fastPoll*4 {
		t.Errorf("wait took %s, want it to return at once (poll is %s)", elapsed, fastPoll)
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
		res, err := p.Wait(watcher, WaitOptions{After: after, AfterSet: true, Poll: fastPoll, Settle: 20 * time.Millisecond, Timeout: 200 * time.Millisecond})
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
