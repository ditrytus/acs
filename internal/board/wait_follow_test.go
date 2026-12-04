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

func TestWaitDecodesNoEventForAProfileChange(t *testing.T) {
	t.Parallel()
	p, path := describedProject(t)
	events := longLog(t, p, 10)
	read := readCounter(p)
	var errs strings.Builder
	w := startWait(t, p, coordinator, WaitOptions{After: lastSeq(events), AfterSet: true, Errors: &errs})
	before := read()

	writeProfileWith(t, path, "two", false)
	w.pass(t)
	w.pass(t)
	if got := read() - before; got != 0 {
		t.Errorf("the turns around a profile change decoded %d events, want none", got)
	}

	task := mustCreate(t, p, "work")
	res := w.result(t)
	if !res.Matched || res.Events[0].Subject != task.ID {
		t.Fatalf("the wait must wake on %s: %+v", task.ID, res)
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
	w := startWait(t, p, coordinator, WaitOptions{})
	if err := os.Remove(p.Log.Path()); err != nil {
		t.Fatal(err)
	}

	select {
	case o := <-w.done:
		if o.err == nil || strings.Count(o.err.Error(), "use acs init") != 1 {
			t.Errorf("error = %v, want one hint of acs init", o.err)
		}
	case <-time.After(hangLimit):
		t.Fatal("the wait did not end")
	}
}
