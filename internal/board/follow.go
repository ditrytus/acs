package board

import (
	"errors"
	"fmt"
	"maps"
	"slices"

	"github.com/ditrytus/acs/internal/eventlog"
)

// A Follower keeps the state of one project and brings it up to date by
// reading only the events that the log gained since its last read. A process
// that serves many requests, such as the dashboard, uses it so that a change
// of the log does not cost a read of the whole log.
//
// A Follower is not safe for concurrent use. The states that it returns are
// never changed after that: a later call returns a new [State] that shares
// what did not change with the earlier one.
type Follower struct {
	p      *Project
	state  *State
	cursor eventlog.Cursor
}

// Follow returns a Follower for p. Its first [Follower.Next] reads the whole
// log. A Follower belongs to the project that made it: when the project is
// loaded again, make a new one.
func (p *Project) Follow() *Follower { return &Follower{p: p} }

// Next returns the current state of the log. It reads only the new events when
// the log still continues what the last call read. It reads the whole log when
// there is no earlier state, when the log is shorter, and when the last line
// that was read is not in the file any more, as after a repair or when the file
// was replaced. On an error, it keeps the earlier state and cursor.
func (f *Follower) Next() (*State, error) {
	if f.state != nil {
		events, next, ok, err := f.p.Log.ReadSince(f.cursor)
		if err != nil {
			return nil, f.p.explain(err)
		}
		if ok {
			if len(events) == 0 {
				return f.state, nil
			}
			s, err := f.p.advance(f.state, events)
			if err != nil {
				return nil, err
			}
			f.state, f.cursor = s, next
			return s, nil
		}
	}
	events, next, _, err := f.p.Log.ReadSince(eventlog.Cursor{})
	if err != nil {
		return nil, f.p.explain(err)
	}
	s, err := f.p.fold(events)
	if err != nil {
		return nil, err
	}
	f.state, f.cursor = s, next
	return s, nil
}

// advance applies added, the events after those of s, to a copy of s and
// returns the copy, with the same checks as [Project.fold]. It does not change
// s: it copies each task that an event names before it applies the event, and
// shares the other tasks with s.
func (p *Project) advance(s *State, added []eventlog.Event) (*State, error) {
	n := &State{
		Tasks:        maps.Clone(s.Tasks),
		Order:        slices.Clone(s.Order),
		Events:       s.Events[:len(s.Events):len(s.Events)],
		projectHooks: s.projectHooks.clone(),
	}
	copied := map[string]bool{}
	for _, e := range added {
		if t := n.Tasks[e.Subject]; t != nil && !copied[e.Subject] {
			n.Tasks[e.Subject] = t.clone()
			copied[e.Subject] = true
		}
		if err := n.apply(e); err != nil {
			return nil, p.explainFold(&FoldError{Seq: e.Seq(), Type: e.ShortType(), Err: err})
		}
		if t := n.Tasks[e.Subject]; t != nil {
			copied[e.Subject] = true
		}
		n.Events = append(n.Events, e)
	}
	var errs []error
	for _, id := range slices.Sorted(maps.Keys(copied)) {
		t := n.Tasks[id]
		if t == nil {
			continue
		}
		if err := p.settle(t); err != nil {
			errs = append(errs, err)
		}
	}
	if len(errs) > 0 {
		return nil, fmt.Errorf("the log does not agree with the profile: %w", errors.Join(errs...))
	}
	return n, nil
}

// clone returns a copy of t that [State.apply] can change without a change to
// t. The events of t are shared up to their length: an append to the copy
// writes after the end of t.Events, where no reader of t looks.
func (t *Task) clone() *Task {
	c := *t
	c.spawnSeqs = slices.Clone(t.spawnSeqs)
	c.BlockedBy = slices.Clone(t.BlockedBy)
	c.After = slices.Clone(t.After)
	c.Links = maps.Clone(t.Links)
	c.Labels = maps.Clone(t.Labels)
	c.Approvals = maps.Clone(t.Approvals)
	c.Sessions = slices.Clone(t.Sessions)
	c.Events = t.Events[:len(t.Events):len(t.Events)]
	c.hooks = t.hooks.clone()
	if t.Assumptions != nil {
		c.Assumptions = make([]*Assumption, len(t.Assumptions))
		for i, a := range t.Assumptions {
			cp := *a
			c.Assumptions[i] = &cp
		}
	}
	if t.Priority != nil {
		n := *t.Priority
		c.Priority = &n
	}
	if t.Deferred != nil {
		d := *t.Deferred
		c.Deferred = &d
	}
	return &c
}

// clone returns a copy of f that [hookFold.apply] can change without a change
// to f.
func (f *hookFold) clone() hookFold {
	c := hookFold{order: slices.Clone(f.order)}
	if f.byKey != nil {
		c.byKey = make(map[hookKey]*hookSession, len(f.byKey))
		for k, hs := range f.byKey {
			cp := *hs
			c.byKey[k] = &cp
		}
	}
	return c
}
