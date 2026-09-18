package board

import (
	"time"

	"github.com/ditrytus/acs/internal/eventlog"
)

// defaultWaitPoll is the interval between log reads that [Project.Wait] uses
// when [WaitOptions.Poll] does not set a shorter one.
const defaultWaitPoll = 2 * time.Second

// WaitOptions configures [Project.Wait].
type WaitOptions struct {
	// After is the sequence to wait after. AfterSet distinguishes an
	// explicit 0 from no value at all: without it, Wait uses the last
	// sequence in the log when it starts.
	After    int
	AfterSet bool

	// Timeout ends the wait with no match. Zero waits with no limit.
	Timeout time.Duration

	// Poll is the interval between reads of the log. Zero, or a value
	// above [defaultWaitPoll], uses the default. Tests set it lower.
	Poll time.Duration
}

// WaitResult is the outcome of [Project.Wait].
type WaitResult struct {
	// Events holds every event with a sequence greater than the effective
	// After, in log order. It is set only when Matched is true.
	Events []eventlog.Event

	// Matched reports whether an event from an actor other than the caller
	// ended the wait. It is false only when Timeout elapsed first.
	Matched bool

	// Last is the last sequence in the log when Wait returned.
	Last int
}

// Wait blocks until the log has an event with a sequence greater than
// [WaitOptions.After] whose actor is not a, or until [WaitOptions.Timeout]
// elapses. An event of the actor `system` is always such a match, because
// a is never `system` ([DetectActor] refuses it). A match already in the
// log when Wait starts ends the wait immediately.
//
// Wait polls the log; it never holds the log's lock between reads, so a
// writer never waits on it. Each read takes the log's own shared lock, so a
// read during a concurrent write sees either the write's events or none of
// them, never a torn line.
func (p *Project) Wait(a Actor, opts WaitOptions) (WaitResult, error) {
	poll := opts.Poll
	if poll <= 0 || poll > defaultWaitPoll {
		poll = defaultWaitPoll
	}
	after := opts.After
	if !opts.AfterSet {
		events, err := p.Log.ReadAll()
		if err != nil {
			return WaitResult{}, p.explain(err)
		}
		after = lastSeq(events)
	}
	var deadline time.Time
	if opts.Timeout > 0 {
		deadline = time.Now().Add(opts.Timeout)
	}
	for {
		events, err := p.Log.ReadAll()
		if err != nil {
			return WaitResult{}, p.explain(err)
		}
		tail := eventsAfter(events, after)
		if matches(tail, a.Name) {
			return WaitResult{Events: tail, Matched: true, Last: lastSeq(events)}, nil
		}
		if !deadline.IsZero() && !time.Now().Before(deadline) {
			return WaitResult{Last: lastSeq(events)}, nil
		}
		sleep := poll
		if !deadline.IsZero() {
			if remaining := time.Until(deadline); remaining < sleep {
				sleep = remaining
			}
		}
		if sleep > 0 {
			time.Sleep(sleep)
		}
	}
}

// matches reports whether events has one whose actor is not caller.
func matches(events []eventlog.Event, caller string) bool {
	for _, e := range events {
		if e.Actor != caller {
			return true
		}
	}
	return false
}

// eventsAfter returns the events with a sequence greater than seq. Sequence
// numbers are contiguous from 1 ([eventlog] decodes nothing else), so this
// is a slice from index seq.
func eventsAfter(events []eventlog.Event, seq int) []eventlog.Event {
	if seq < 0 {
		seq = 0
	}
	if seq >= len(events) {
		return nil
	}
	return events[seq:]
}

func lastSeq(events []eventlog.Event) int {
	if len(events) == 0 {
		return 0
	}
	return events[len(events)-1].Seq()
}
