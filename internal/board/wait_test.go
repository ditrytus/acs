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

// hangLimit bounds a test step that would otherwise hang. It is far longer
// than a loaded machine needs, so no test's outcome depends on it.
const hangLimit = time.Minute

func TestWaitEndsWhenATriggerPollPassMakesAMove(t *testing.T) {
	t.Parallel()
	p := pollProject(t, "echo abc; exit 0", "exit 1")
	task := mustCreate(t, p, "work")

	res, err := p.Wait(human, WaitOptions{Poll: fastPoll, TriggerPoll: fastPoll, Timeout: hangLimit})
	if err != nil {
		t.Fatal(err)
	}
	if !res.Matched {
		t.Fatalf("wait must match once the trigger poll pass moves the task: %+v", res)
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
	t.Parallel()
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
	t.Parallel()
	p := personal(t)
	task := mustCreate(t, p, "work")
	mustMove(t, p, coordinator, task.ID, "in-progress") // active: a note here is waking

	w := startWait(t, p, developer, WaitOptions{})
	w.pass(t) // with nothing appended, the wait goes on

	if err := p.NoteTask(coordinator, task.ID, "go ahead"); err != nil {
		t.Fatal(err)
	}

	res := w.result(t)
	if !res.Matched {
		t.Fatal("wait must match on the coordinator's note")
	}
	if len(res.Events) != 1 || !strings.Contains(Describe(res.Events[0]), "go ahead") {
		t.Errorf("events = %v", res.Events)
	}
	if res.Last != res.Events[0].Seq() {
		t.Errorf("last = %d, want %d", res.Last, res.Events[0].Seq())
	}
}

func TestWaitIgnoresTheCallersOwnEventButNotALaterOne(t *testing.T) {
	t.Parallel()
	p := personal(t)
	task := mustCreate(t, p, "work")
	mustMove(t, p, coordinator, task.ID, "in-progress") // active: a note here is waking

	w := startWait(t, p, developer, WaitOptions{})

	// The caller's own event must not end the wait.
	if err := p.NoteTask(developer, task.ID, "own note"); err != nil {
		t.Fatal(err)
	}
	w.pass(t)

	// A later event from a different actor does end it.
	if err := p.NoteTask(coordinator, task.ID, "a different actor"); err != nil {
		t.Fatal(err)
	}
	res := w.result(t)
	if !res.Matched {
		t.Fatal("wait must match on the coordinator's note")
	}
	if len(res.Events) != 2 {
		t.Fatalf("events = %v, want both the developer's own note and the coordinator's", res.Events)
	}
	if !strings.Contains(Describe(res.Events[0]), "own note") || !strings.Contains(Describe(res.Events[1]), "a different actor") {
		t.Errorf("events = %v", res.Events)
	}
}

func TestWaitWithAfterReturnsImmediatelyWhenAMatchAlreadyExists(t *testing.T) {
	t.Parallel()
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
	before := s.events[len(s.events)-1].Seq() - 1 // the sequence just before the coordinator's note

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
	t.Parallel()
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
	if want := s.events[len(s.events)-1].Seq(); res.Last != want {
		t.Errorf("last = %d, want %d (the log's last sequence)", res.Last, want)
	}
}

// TestWaitRefusesARootWithoutALog checks that Wait behaves like the other
// commands (see [TestSecondRootWithoutALogCannotReplaceTheBoard]): a project
// root whose log file does not exist is refused, not silently started.
func TestWaitRefusesARootWithoutALog(t *testing.T) {
	t.Parallel()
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
	t.Parallel()
	p := personal(t)
	task := mustCreate(t, p, "work")
	mustMove(t, p, coordinator, task.ID, "in-progress") // active: the flood of notes below is waking

	// The wait reads before the first write. The settle window stays open until
	// the test advances the clock, so the wait does not end on the first event
	// but goes on reading while the writes land.
	w := startWait(t, p, developer, WaitOptions{Poll: time.Millisecond, Settle: time.Minute})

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
	w.clock.advance(2 * time.Minute)

	// A torn line would end the wait with [eventlog.ErrPartialLine].
	if res := w.result(t); !res.Matched {
		t.Fatal("wait must match on the coordinator's flood of notes")
	}
}
