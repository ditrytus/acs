package board

import (
	"errors"
	"fmt"
	"slices"
	"sync"
	"sync/atomic"

	"github.com/ditrytus/acs/internal/eventlog"
)

// ErrNoEventSource is the error of [State.Events] and [Task.Events] for a
// state that holds no raw events and has no log to read them from.
var ErrNoEventSource = errors.New("the state holds no raw events and has no log to read them from")

var (
	gateAsks  atomic.Int64
	gateLoads atomic.Int64
)

// EventAsks returns how many times code in this process asked [State.Events]
// or [Task.Events]. An ask on a state that [DecodeState] returned can cost a
// read of the log; see [EventLoads] for the reads of all its events.
func EventAsks() int64 { return gateAsks.Load() }

// EventLoads returns how many times the events gate read the log to give the
// raw events of a state that was decoded with none.
func EventLoads() int64 { return gateLoads.Load() }

// taskEventTypes are the types of the events that [State.apply] keeps among
// the events of the task that the event names. An event of another type with
// a subject changes only the session records of the task, which the fold
// keeps apart from its events.
var taskEventTypes = map[string]bool{
	TypeTaskCreated:             true,
	TypeTaskMoved:               true,
	TypeTaskNoted:               true,
	TypeTaskAsked:               true,
	TypeTaskAnswered:            true,
	TypeTaskReturnDeferred:      true,
	TypeTaskEdited:              true,
	TypeTaskAssumed:             true,
	TypeTaskAssumptionAcked:     true,
	TypeTaskAssumptionRejected:  true,
	TypeTaskAssumptionWithdrawn: true,
	TypeItemOpened:              true,
	TypeItemClosed:              true,
	TypeItemDelivered:           true,
	TypeApprovalGiven:           true,
	TypeCheckRan:                true,
	TypeActionRan:               true,
	TypeTaskLinked:              true,
	TypeTaskLabeled:             true,
	TypeSessionSpawned:          true,
	TypeSessionPromptAcked:      true,
	TypeSessionClosed:           true,
	TypeSessionStarted:          true,
	TypeSessionTurnStarted:      true,
	TypeSessionPromptQueued:     true,
	TypeSessionStopped:          true,
	TypeSessionEnded:            true,
	TypeSessionWaiting:          true,
	TypeSessionCommandRefused:   true,
}

// eventSource gives the raw events that a state decoded from a saved state does
// not hold: the first cover.Count events of the log. The state, its copies
// and its tasks share one eventSource, so one command decodes that covered
// part at most once, and reads the events of one subject at most once.
type eventSource struct {
	cover eventlog.Cover

	// locked is true while a transaction holds the exclusive lock of the log.
	// A second lock of this process would then wait for ever, and the part
	// that cover names does not change, so a read takes no lock.
	locked atomic.Bool

	mu     sync.Mutex
	log    *eventlog.Log
	loaded bool
	byTask map[string][]eventlog.Event
	all    []eventlog.Event
	loads  int
	// alone holds the events of each subject that was read by itself. No
	// subject is added after the source holds the whole covered part.
	alone map[string][]eventlog.Event
}

// subjectReadsBeforeLoad is how many subjects a source reads one by one before
// it reads the whole covered part: a code path that asks for the events of
// many tasks pays one decode of the log, not one read of it for each task.
const subjectReadsBeforeLoad = 3

// load reads the covered part of the log, unless an earlier call did.
func (g *eventSource) load() error {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.loadLocked()
}

// bySubject returns the covered events whose subject is subject, in log order.
// For a task it returns the events of the types in [taskEventTypes], and for
// the empty subject it returns every event with no subject. It reads and parses
// only the lines of that subject, unless the source holds the covered part
// already.
func (g *eventSource) bySubject(subject string) ([]eventlog.Event, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if !g.loaded {
		if events, ok := g.alone[subject]; ok {
			return events, nil
		}
		if len(g.alone) < subjectReadsBeforeLoad {
			return g.readAlone(subject)
		}
		if err := g.loadLocked(); err != nil {
			return nil, err
		}
	}
	if subject == "" {
		return projectEvents(g.all), nil
	}
	return g.byTask[subject], nil
}

func (g *eventSource) readAlone(subject string) ([]eventlog.Event, error) {
	if g.log == nil {
		return nil, ErrNoEventSource
	}
	read := g.log.ReadSubject
	if g.locked.Load() {
		read = g.log.ReadSubjectLocked
	}
	events, err := read(g.cover, subject)
	if err != nil {
		return nil, fmt.Errorf("read the events of the state: %w", err)
	}
	if subject != "" {
		events = slices.DeleteFunc(events, func(e eventlog.Event) bool { return !taskEventTypes[e.ShortType()] })
	}
	if g.alone == nil {
		g.alone = map[string][]eventlog.Event{}
	}
	g.alone[subject] = events
	return events, nil
}

func (g *eventSource) loadLocked() error {
	if g.loaded {
		return nil
	}
	if g.log == nil {
		return ErrNoEventSource
	}
	read := g.log.ReadCovered
	if g.locked.Load() {
		read = g.log.ReadCoveredLocked
	}
	events, err := read(g.cover)
	if err != nil {
		return fmt.Errorf("read the events of the state: %w", err)
	}
	g.loads++
	gateLoads.Add(1)
	g.all = events
	g.byTask = map[string][]eventlog.Event{}
	for _, e := range events {
		if e.Subject != "" && taskEventTypes[e.ShortType()] {
			g.byTask[e.Subject] = append(g.byTask[e.Subject], e)
		}
	}
	g.loaded = true
	return nil
}

// LastSeq returns the sequence of the last event of the state, 0 with none. It
// never reads the log: a state decoded with no raw events knows it.
func (s *State) LastSeq() int {
	if len(s.events) > 0 {
		return s.events[len(s.events)-1].Seq()
	}
	return s.lastSeq
}

// LastSeq returns the sequence of the last event of the task, 0 with none. It
// never reads the log.
func (t *Task) LastSeq() int { return t.facts.lastSeq }

// Events returns every raw event of the state, in log order. It is the one
// way to read them. A state from a full read answers from memory. A state
// decoded with no raw events reads the log once, checks that the log still
// holds the last line that the state covers and the count of events before
// it, and keeps the events. The error wraps
// [eventlog.ErrCoverLost] when the log was cut; it is never an empty list for
// events that the log held. The caller must not change the result.
func (s *State) Events() ([]eventlog.Event, error) {
	gateAsks.Add(1)
	if s.src == nil {
		return s.events, nil
	}
	if err := s.src.load(); err != nil {
		return nil, err
	}
	if len(s.events) == 0 {
		return s.src.all, nil
	}
	return slices.Concat(s.src.all, s.events), nil
}

// ProjectEvents returns the raw events of the state that have no subject, in
// log order: the events of the project and of its sessions. It reads and
// decodes as [Task.Events] does. The caller must not change the result.
func (s *State) ProjectEvents() ([]eventlog.Event, error) {
	gateAsks.Add(1)
	if s.src == nil {
		return projectEvents(s.events), nil
	}
	before, err := s.src.bySubject("")
	if err != nil {
		return nil, err
	}
	return slices.Concat(before, projectEvents(s.events)), nil
}

// HoldsEvents reports whether the state has every raw event in memory, as a
// state from a full read has: [State.Events] then never reads the log.
func (s *State) HoldsEvents() bool { return s.src == nil }

// EventCount returns how many raw events the state has. It never reads the
// log: a state decoded with no raw events knows its count.
func (s *State) EventCount() int {
	if s.src == nil {
		return len(s.events)
	}
	return s.src.cover.Count + len(s.events)
}

// Events returns the raw events of the task, in log order. A task of a state
// from a full read answers from memory. A task of a state decoded with no raw
// events reads the log and parses only the lines of the task
// ([eventlog.Log.ReadSubject]). A state reads up to three subjects this way;
// the events of the project count as one subject. An ask for one more reads every event that the state
// covers, once, with the checks of [State.Events], and every later ask answers
// from that read. The caller must not change the result.
func (t *Task) Events() ([]eventlog.Event, error) {
	gateAsks.Add(1)
	if t.src == nil {
		return t.events, nil
	}
	before, err := t.src.bySubject(t.ID)
	if err != nil {
		return nil, err
	}
	switch {
	case len(t.events) == 0:
		return before, nil
	case len(before) == 0:
		return t.events, nil
	}
	return slices.Concat(before, t.events), nil
}

// RecentEvents returns the last n raw events of the state, in log order, fewer
// when the state has fewer. It is not an ask of [State.Events]: a state decoded
// with no raw events reads only the end of the log that the state covers, and
// decodes no other event. The error wraps [eventlog.ErrCoverLost] when the log
// was cut. The caller must not change the result.
func (s *State) RecentEvents(n int) ([]eventlog.Event, error) {
	if n <= 0 {
		return nil, nil
	}
	own := s.events
	if len(own) > n {
		own = own[len(own)-n:]
	}
	if s.src == nil || len(own) == n {
		return own, nil
	}
	before, err := s.src.tail(n - len(own))
	if err != nil {
		return nil, err
	}
	return slices.Concat(before, own), nil
}

// tail returns the last n events of the covered part of the log. It uses the
// events of the source when a reader loaded them, and reads no more than n
// events from the log otherwise.
func (g *eventSource) tail(n int) ([]eventlog.Event, error) {
	g.mu.Lock()
	log, loaded, all := g.log, g.loaded, g.all
	g.mu.Unlock()
	if loaded {
		return all[max(0, len(all)-n):], nil
	}
	if log == nil {
		return nil, ErrNoEventSource
	}
	read := log.ReadTail
	if g.locked.Load() {
		read = log.ReadTailLocked
	}
	events, err := read(g.cover, n)
	if err != nil {
		return nil, fmt.Errorf("read the recent events of the state: %w", err)
	}
	return events, nil
}

// markLogLocked tells the events gate of s that the caller holds the exclusive
// lock of the log, until the caller calls release. It takes no lock.
func (s *State) markLogLocked() (release func()) {
	if s.src == nil {
		return func() {}
	}
	s.src.locked.Store(true)
	return func() { s.src.locked.Store(false) }
}

// attachEventSource makes s answer from a source that reads the first
// cover.Count events of a log.
func attachEventSource(s *State, cover eventlog.Cover) {
	g := &eventSource{cover: cover}
	s.src = g
	for _, t := range s.Tasks {
		t.src = g
	}
}
