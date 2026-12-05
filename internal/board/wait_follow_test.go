package board

import (
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ditrytus/acs/internal/eventlog"
)

// readCounter counts the events that a wait of p decodes, through p and
// through each project that the wait loads.
func readCounter(p *Project) func() int64 {
	var mu sync.Mutex
	logs := []*eventlog.Log{p.Log}
	p.loadForReload = func(root string) (*Project, error) {
		next, err := Load(root)
		if err == nil {
			mu.Lock()
			defer mu.Unlock()
			logs = append(logs, next.Log)
		}
		return next, err
	}
	return func() (n int64) {
		mu.Lock()
		defer mu.Unlock()
		for _, l := range logs {
			n += l.EventsRead()
		}
		return n
	}
}

// longLog makes the log of p hold at least count events, in one write.
func longLog(t *testing.T, p *Project, count int) []eventlog.Event {
	t.Helper()
	task := mustCreate(t, p, "long")
	if _, err := p.Log.Transact(func([]eventlog.Event) ([]eventlog.Event, error) {
		e, err := eventlog.New(TypeTaskNoted, task.ID, TaskNoted{Text: "one of many"})
		if err != nil {
			return nil, err
		}
		e.Actor = coordinator.Name
		return slices.Repeat([]eventlog.Event{e}, count), nil
	}); err != nil {
		t.Fatal(err)
	}
	events, err := p.Log.ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	return events
}

func TestWaitDecodesNoEventInATurnThatFollowsItsFirst(t *testing.T) {
	t.Parallel()
	p := personal(t)
	events := longLog(t, p, 40000)
	read := readCounter(p)
	before := read()
	w := startWait(t, p, coordinator, WaitOptions{After: lastSeq(events), AfterSet: true})

	w.pass(t)
	first := read() - before
	w.pass(t)
	w.pass(t)

	if first != int64(len(events)) {
		t.Errorf("the first turn decoded %d events, want the %d of the log once", first, len(events))
	}
	if later := read() - before - first; later != 0 {
		t.Errorf("the later turns decoded %d events, want none", later)
	}
}

// foldRecorder records, for each fold that a wait of p makes, the description
// of the profile that folds.
func foldRecorder(p *Project) func() []string {
	var mu sync.Mutex
	var folds []string
	record := func(q *Project) {
		q.onFold = func() {
			mu.Lock()
			defer mu.Unlock()
			folds = append(folds, q.Profile.Description)
		}
	}
	record(p)
	load := p.loadForReload
	if load == nil {
		load = Load
	}
	p.loadForReload = func(root string) (*Project, error) {
		next, err := load(root)
		if err == nil {
			record(next)
		}
		return next, err
	}
	return func() []string {
		mu.Lock()
		defer mu.Unlock()
		return slices.Clone(folds)
	}
}

func TestWaitFoldsTheLogOnceInItsFirstTurn(t *testing.T) {
	t.Parallel()
	p := personal(t)
	events := longLog(t, p, 10)
	folds := foldRecorder(p)
	w := startWait(t, p, coordinator, WaitOptions{After: lastSeq(events), AfterSet: true})

	w.pass(t)
	w.pass(t)

	if got := len(folds()); got != 1 {
		t.Errorf("the wait folded the log %d times, want once", got)
	}
}

func TestWaitDecodesNoEventForAProfileChange(t *testing.T) {
	t.Parallel()
	p, path := describedProject(t)
	events := longLog(t, p, 10)
	read := readCounter(p)
	folds := foldRecorder(p)
	w := startWait(t, p, coordinator, WaitOptions{After: lastSeq(events), AfterSet: true})
	before := read()

	// The new text has another length, so the change shows by the size of the
	// file, whatever the clock of the file system is.
	writeProfileWith(t, path, "two, and longer", false)
	w.pass(t)
	w.pass(t)

	if got := folds(); got[len(got)-1] != "two, and longer" {
		t.Errorf("the profiles that folded the log = %q, want the changed one last", got)
	}
	if got := read() - before; got != 0 {
		t.Errorf("the turns around a profile change decoded %d events, want none", got)
	}
}

func TestWaitReportsALogThatIsNotThereAsOnlyThat(t *testing.T) {
	t.Parallel()
	p := personal(t)
	if err := os.Remove(p.Log.Path()); err != nil {
		t.Fatal(err)
	}

	var errs strings.Builder
	_, err := p.Wait(coordinator, WaitOptions{After: 0, AfterSet: true, Poll: fastPoll, Timeout: hangLimit, Errors: &errs})

	if err == nil || strings.Count(err.Error(), "use acs init") != 1 {
		t.Errorf("error = %v, want one hint of acs init", err)
	}
	if errs.String() != "" {
		t.Errorf("the wait reported %q beside its error, want nothing", errs.String())
	}
}

func TestWaitForEveryEventFollowsALogThatDoesNotAgreeWithTheProfile(t *testing.T) {
	t.Parallel()
	p := personal(t)
	mustRawEvent(t, p, human, p.Log.Now(), "task.noted", "T-404", map[string]string{"text": "x"})

	res, err := p.Wait(coordinator, WaitOptions{After: 0, AfterSet: true, EveryEvent: true, Poll: fastPoll, Timeout: hangLimit})
	if err != nil {
		t.Fatal(err)
	}
	if !res.Matched {
		t.Fatalf("wait must match: %+v", res)
	}
}

func TestWaitSaysOnceHowToGetALogThatWentAway(t *testing.T) {
	t.Parallel()
	p := personal(t)
	var errs strings.Builder
	w := startWait(t, p, coordinator, WaitOptions{Errors: &errs})
	if err := os.Remove(p.Log.Path()); err != nil {
		t.Fatal(err)
	}

	select {
	case o := <-w.done:
		if o.err == nil || strings.Count(o.err.Error(), "use acs init") != 1 {
			t.Errorf("error = %v, want one hint of acs init", o.err)
		}
		if errs.String() != "" {
			t.Errorf("the wait reported %q beside its error, want nothing", errs.String())
		}
	case <-time.After(hangLimit):
		t.Fatal("the wait did not end")
	}
}
