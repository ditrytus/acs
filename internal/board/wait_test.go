package board

import (
	"errors"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ditrytus/acs/internal/eventlog"
)

// fastPoll speeds up a wait's polling in tests, so a test does not need to
// wait a full 2-second interval to see a new event.
const fastPoll = 5 * time.Millisecond

func TestWaitEndsWhenATriggerPollPassMakesAMove(t *testing.T) {
	p := pollProject(t, "echo abc; exit 0", "exit 1")
	task := mustCreate(t, p, "work")

	start := time.Now()
	res, err := p.Wait(human, WaitOptions{Poll: fastPoll, TriggerPoll: fastPoll, Timeout: 2 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	if !res.Matched {
		t.Fatalf("wait must match once the trigger poll pass moves the task: %+v", res)
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Errorf("wait took %s, want it to end soon after the pass moves the task", elapsed)
	}
	var found bool
	for _, e := range res.Events {
		if e.ShortType() == TypeTaskMoved && e.Subject == task.ID {
			found = true
		}
	}
	if !found {
		t.Errorf("events = %v, want the task.moved event that the trigger poll pass made", res.Events)
	}
}

func TestWaitTriggerPollFailureDoesNotEndTheWaitAndReportsEachDistinctErrorOnce(t *testing.T) {
	p := pollProject(t, "echo boom >&2; exit 2", "exit 1")
	mustCreate(t, p, "work")

	var errs strings.Builder
	res, err := p.Wait(human, WaitOptions{
		Poll: fastPoll, TriggerPoll: fastPoll, Timeout: 100 * time.Millisecond, Errors: &errs,
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Matched {
		t.Error("a failing trigger poll pass must not end the wait")
	}
	if n := strings.Count(errs.String(), "exit code 2"); n != 1 {
		t.Errorf("the same probe error was reported %d times, want exactly once:\n%s", n, errs.String())
	}
}

func TestWaitReturnsWhenADifferentActorAppendsAnEvent(t *testing.T) {
	p := personal(t)
	task := mustCreate(t, p, "work")
	mustMove(t, p, coordinator, task.ID, "in-progress") // active: a note here is waking

	type outcome struct {
		res WaitResult
		err error
	}
	done := make(chan outcome, 1)
	go func() {
		res, err := p.Wait(developer, WaitOptions{Poll: fastPoll})
		done <- outcome{res, err}
	}()

	select {
	case o := <-done:
		t.Fatalf("wait returned before any event was appended: %+v, %v", o.res, o.err)
	case <-time.After(30 * time.Millisecond):
	}

	if err := p.NoteTask(coordinator, task.ID, "go ahead"); err != nil {
		t.Fatal(err)
	}

	select {
	case o := <-done:
		if o.err != nil {
			t.Fatal(o.err)
		}
		if !o.res.Matched {
			t.Fatal("wait must match on the coordinator's note")
		}
		if len(o.res.Events) != 1 || !strings.Contains(Describe(o.res.Events[0]), "go ahead") {
			t.Errorf("events = %v", o.res.Events)
		}
		if o.res.Last != o.res.Events[0].Seq() {
			t.Errorf("last = %d, want %d", o.res.Last, o.res.Events[0].Seq())
		}
	case <-time.After(2 * time.Second):
		t.Fatal("wait did not return after a different actor's event")
	}
}

func TestWaitIgnoresTheCallersOwnEventButNotALaterOne(t *testing.T) {
	p := personal(t)
	task := mustCreate(t, p, "work")
	mustMove(t, p, coordinator, task.ID, "in-progress") // active: a note here is waking

	type outcome struct {
		res WaitResult
		err error
	}
	done := make(chan outcome, 1)
	go func() {
		res, err := p.Wait(developer, WaitOptions{Poll: fastPoll})
		done <- outcome{res, err}
	}()
	time.Sleep(30 * time.Millisecond)

	// The caller's own event must not end the wait.
	if err := p.NoteTask(developer, task.ID, "own note"); err != nil {
		t.Fatal(err)
	}
	select {
	case o := <-done:
		t.Fatalf("wait ended on the caller's own event: %+v, %v", o.res, o.err)
	case <-time.After(50 * time.Millisecond):
	}

	// A later event from a different actor does end it.
	if err := p.NoteTask(coordinator, task.ID, "a different actor"); err != nil {
		t.Fatal(err)
	}
	select {
	case o := <-done:
		if o.err != nil {
			t.Fatal(o.err)
		}
		if !o.res.Matched {
			t.Fatal("wait must match on the coordinator's note")
		}
		if len(o.res.Events) != 2 {
			t.Fatalf("events = %v, want both the developer's own note and the coordinator's", o.res.Events)
		}
		if !strings.Contains(Describe(o.res.Events[0]), "own note") || !strings.Contains(Describe(o.res.Events[1]), "a different actor") {
			t.Errorf("events = %v", o.res.Events)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("wait did not return after the coordinator's note")
	}
}

func TestWaitWithAfterReturnsImmediatelyWhenAMatchAlreadyExists(t *testing.T) {
	p := personal(t)
	task := mustCreate(t, p, "work")
	mustMove(t, p, coordinator, task.ID, "in-progress") // active: a note here is waking
	if err := p.NoteTask(coordinator, task.ID, "already there"); err != nil {
		t.Fatal(err)
	}
	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	before := s.Events[len(s.Events)-1].Seq() - 1 // the sequence just before the coordinator's note

	// The longest poll that Wait accepts. A wait that sleeps one poll before
	// its first read takes longer than half a poll. A loaded machine reads the
	// log in less than that.
	const poll = defaultWaitPoll
	start := time.Now()
	res, err := p.Wait(developer, WaitOptions{After: before, AfterSet: true, Poll: poll})
	if err != nil {
		t.Fatal(err)
	}
	if elapsed := time.Since(start); elapsed > poll/2 {
		t.Errorf("wait took %s, want it to return immediately (poll is %s)", elapsed, poll)
	}
	if !res.Matched || len(res.Events) != 1 {
		t.Fatalf("res = %+v", res)
	}
}

func TestWaitWithTimeoutEndsWithNoMatch(t *testing.T) {
	p := personal(t)
	mustCreate(t, p, "work")

	start := time.Now()
	res, err := p.Wait(developer, WaitOptions{Timeout: 30 * time.Millisecond, Poll: fastPoll})
	if err != nil {
		t.Fatal(err)
	}
	if res.Matched || res.Events != nil {
		t.Errorf("res = %+v, want no match and no events", res)
	}
	if elapsed := time.Since(start); elapsed < 30*time.Millisecond {
		t.Errorf("wait returned after %s, before the 30ms timeout", elapsed)
	}
	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	if want := s.Events[len(s.Events)-1].Seq(); res.Last != want {
		t.Errorf("last = %d, want %d (the log's last sequence)", res.Last, want)
	}
}

// TestWaitRefusesARootWithoutALog checks that Wait behaves like the other
// commands (see [TestSecondRootWithoutALogCannotReplaceTheBoard]): a project
// root whose log file does not exist is refused, not silently started.
func TestWaitRefusesARootWithoutALog(t *testing.T) {
	p := personal(t)
	q := &Project{
		Root: p.Root, Config: p.Config, Profile: p.Profile,
		Log: eventlog.Open(filepath.Join(t.TempDir(), "BOARD.log")),
	}
	if _, err := q.Wait(developer, WaitOptions{}); !errors.Is(err, eventlog.ErrNoLog) {
		t.Errorf("err = %v, want ErrNoLog", err)
	}
}

// TestWaitDuringConcurrentWritesDoesNotFailOnATornLine appends many events
// from a separate process (a separate *eventlog.Log value on the same file,
// as [eventlog.TestConcurrentTransactsStayContiguous] does) while a wait
// polls the log, and checks that the wait never fails with
// [eventlog.ErrPartialLine] and still finds its match.
func TestWaitDuringConcurrentWritesDoesNotFailOnATornLine(t *testing.T) {
	p := personal(t)
	task := mustCreate(t, p, "work")
	mustMove(t, p, coordinator, task.ID, "in-progress") // active: the flood of notes below is waking

	type outcome struct {
		res WaitResult
		err error
	}
	done := make(chan outcome, 1)
	go func() {
		res, err := p.Wait(developer, WaitOptions{Poll: time.Millisecond})
		done <- outcome{res, err}
	}()

	// A separate *eventlog.Log value opens the file separately, like a
	// different process, as in [eventlog.TestConcurrentTransactsStayContiguous].
	own := eventlog.Open(p.Log.Path())
	const writers, each = 8, 10
	var wg sync.WaitGroup
	for range writers {
		wg.Go(func() {
			for range each {
				if _, err := own.Transact(func(events []eventlog.Event) ([]eventlog.Event, error) {
					e, err := eventlog.New(TypeTaskNoted, task.ID, TaskNoted{Text: "flood"})
					if err != nil {
						return nil, err
					}
					e.Actor = coordinator.Name
					return []eventlog.Event{e}, nil
				}); err != nil {
					t.Error(err)
				}
			}
		})
	}
	wg.Wait()

	select {
	case o := <-done:
		if o.err != nil {
			if errors.Is(o.err, eventlog.ErrPartialLine) {
				t.Fatalf("wait failed on a torn line: %v", o.err)
			}
			t.Fatal(o.err)
		}
		if !o.res.Matched {
			t.Fatal("wait must match on the coordinator's flood of notes")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("wait did not return")
	}
}
