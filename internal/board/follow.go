package board

import (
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
	// eventsOnly keeps the events and folds none of them, so that a log that
	// does not agree with the profile is still followed.
	eventsOnly bool
}

// Follow returns a Follower for p. Its first [Follower.Next] reads the whole
// log. A Follower belongs to the project that made it: when the project is
// loaded again, make a new one.
func (p *Project) Follow() *Follower { return &Follower{p: p} }

// Next returns the current state of the log. It reads only the new events,
// except in these cases, in which it reads the whole log:
//   - There is no earlier state.
//   - The file is a different file, for example after a replacement.
//   - The last line that it read is not at its place: the file ends before it,
//     an older line changed its length, or that line changed.
//   - The size is the size at the last read, and the modification time is
//     different, as after an edit in place.
//
// [eventlog.Log.ReadSince] tells which edit it does not see. On an error, Next
// keeps the earlier state and cursor.
func (f *Follower) Next() (*State, error) {
	if f.state != nil {
		events, next, ok, err := f.p.Log.ReadSince(f.cursor)
		if err != nil {
			return nil, f.p.explain(err)
		}
		if ok {
			if len(events) == 0 {
				// The cursor holds the size and the time of this read, by
				// which a later edit in place is seen.
				f.cursor = next
				return f.state, nil
			}
			s, err := f.stateAfter(events)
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
	s, err := f.stateOf(events)
	if err != nil {
		return nil, err
	}
	f.state, f.cursor = s, next
	return s, nil
}

// A profileError is a failure to fold the events of a log with a profile, as
// against a failure to read them.
type profileError struct{ error }

func (e profileError) Unwrap() error { return e.error }

// stateOf returns the state of a whole log.
func (f *Follower) stateOf(events []eventlog.Event) (*State, error) {
	if f.eventsOnly {
		return &State{events: events}, nil
	}
	s, err := f.p.fold(events)
	if err != nil {
		return nil, profileError{err}
	}
	return s, nil
}

// stateAfter returns the state of f with the events added after it. It does
// not change f.
func (f *Follower) stateAfter(events []eventlog.Event) (*State, error) {
	if f.eventsOnly {
		return &State{events: append(f.state.events[:len(f.state.events):len(f.state.events)], events...), src: f.state.src, lastSeq: f.state.lastSeq}, nil
	}
	s, err := f.p.advance(f.state, events)
	if err != nil {
		return nil, profileError{err}
	}
	return s, nil
}

// moveTo returns a Follower for p, a project loaded after the last read of f,
// that starts from the events that f has read. It does not read the log again:
// a new read could return events newer than the profile of p.
func (f *Follower) moveTo(p *Project, eventsOnly bool) (*Follower, error) {
	n := &Follower{p: p, cursor: f.cursor, eventsOnly: eventsOnly}
	events, err := f.state.Events()
	if err != nil {
		return nil, err
	}
	s, err := n.stateOf(events)
	if err != nil {
		return nil, err
	}
	n.state = s
	return n, nil
}

// advance applies added, the events after those of s, to a copy of s and
// returns the copy, with the same checks as [Project.fold]. It does not change
// s: it copies each task that an event names before it applies the event, and
// shares the other tasks with s.
func (p *Project) advance(s *State, added []eventlog.Event) (*State, error) {
	n, err := p.advanceUnexplained(s, added)
	if err != nil {
		return nil, p.explainFold(err)
	}
	return n, nil
}

// advanceUnexplained is [Project.advance] with no line of the log in its error;
// see [Project.foldUnexplained].
func (p *Project) advanceUnexplained(s *State, added []eventlog.Event) (*State, error) {
	n := &State{
		Tasks:        maps.Clone(s.Tasks),
		Order:        slices.Clone(s.Order),
		events:       s.events[:len(s.events):len(s.events)],
		src:          s.src,
		lastSeq:      s.lastSeq,
		projectHooks: s.projectHooks.clone(),
		adopted:      s.adopted,
		adoptedAt:    s.adoptedAt,
		unwatched:    maps.Clone(s.unwatched),
		legacy:       p.Profile.Legacy,
	}
	copied := map[string]bool{}
	for _, e := range added {
		if t := n.Tasks[e.Subject]; t != nil && !copied[e.Subject] {
			n.Tasks[e.Subject] = t.clone()
			copied[e.Subject] = true
		}
		if err := n.apply(e); err != nil {
			return nil, &FoldError{Seq: e.Seq(), Type: e.ShortType(), Err: err}
		}
		if t := n.Tasks[e.Subject]; t != nil {
			copied[e.Subject] = true
		}
		n.events = append(n.events, e)
	}
	if err := p.settleTasks(n, slices.Sorted(maps.Keys(copied))); err != nil {
		return nil, err
	}
	return n, nil
}

// clone returns a copy of t that [State.apply] can change without a change to
// t. The events of t are shared up to their length: an append to the copy
// writes after the end of t.events, where no reader of t looks.
func (t *Task) clone() *Task {
	c := *t
	c.spawnSeqs = slices.Clone(t.spawnSeqs)
	c.BlockedBy = slices.Clone(t.BlockedBy)
	c.After = slices.Clone(t.After)
	c.Links = maps.Clone(t.Links)
	c.Labels = maps.Clone(t.Labels)
	c.Approvals = maps.Clone(t.Approvals)
	c.Sessions = slices.Clone(t.Sessions)
	c.events = t.events[:len(t.events):len(t.events)]
	c.hooks = t.hooks.clone()
	c.facts = t.facts.clone()
	if t.Items != nil {
		c.Items = make([]*Item, len(t.Items))
		for i, item := range t.Items {
			cp := *item
			cp.Owed = slices.Clone(item.Owed)
			c.Items[i] = &cp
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
	c := hookFold{order: slices.Clone(f.order), tails: maps.Clone(f.tails)}
	if f.byKey != nil {
		c.byKey = make(map[hookKey]*hookSession, len(f.byKey))
		for k, hs := range f.byKey {
			cp := *hs
			c.byKey[k] = &cp
		}
	}
	return c
}
