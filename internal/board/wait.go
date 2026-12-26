package board

import (
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"
	"time"

	"github.com/ditrytus/acs/internal/eventlog"
	"github.com/ditrytus/acs/internal/profile"
)

// defaultWaitPoll is the interval between log reads that [Project.Wait] uses
// when [WaitOptions.Poll] does not set a shorter one.
const defaultWaitPoll = 2 * time.Second

// maxQuietBacklog and maxQuietBacklogAge bound how long [Project.Wait] keeps
// collecting events with no waking one among them: a caller must see what
// other actors did eventually, even if none of it needed the caller. Only the
// events of other actors count. Once either limit is reached, Wait ends and
// prints the backlog, the same as a waking event's own settle window would.
const (
	maxQuietBacklog    = 50
	maxQuietBacklogAge = 30 * time.Minute
)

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

	// TriggerPoll, when positive, is the interval at which Wait runs
	// [Project.Poll]'s pass while it waits. Zero disables it. `acs wait`
	// enforces a 30-second minimum; Wait itself does not, so a test can set
	// it lower.
	TriggerPoll time.Duration

	// Errors receives each distinct error that a TriggerPoll run returns,
	// and each distinct failure to read a changed profile, once, as a line
	// of text. While a relay runs, it receives each error of the relay's
	// pass in the same way, and again when the error comes back after a pass
	// without it. Nil discards them.
	Errors io.Writer

	// Settle is how long Wait keeps collecting events after the first
	// waking one, so that a burst of events lands in one printed batch
	// instead of ending the wait on the first of them. Zero turns settling
	// off: a waking event ends the wait at once, with nothing more
	// collected. It has no effect on [WaitOptions.EveryEvent], which never
	// settles. `acs wait --settle` defaults this to 20 seconds; the zero
	// value here, the type's own default, keeps the immediate behaviour,
	// which is what a caller that does not mention settling at all wants.
	Settle time.Duration

	// EveryEvent restores the behaviour Wait had before it learned to tell
	// a waking event from a quiet one: it ends on the first event from an
	// actor other than the caller, whatever kind it is, with no settling
	// and no quiet-backlog limit.
	EveryEvent bool
}

// WaitResult is the outcome of [Project.Wait].
type WaitResult struct {
	// Events holds every event with a sequence greater than the effective
	// After, in log order. It is set only when Matched is true.
	Events []eventlog.Event

	// Matched reports whether the wait ended on events rather than on
	// [WaitOptions.Timeout]. It is false only when Timeout elapsed first.
	Matched bool

	// Last is the last sequence in the log when Wait returned.
	Last int

	// Stale holds the tasks that went silent and that no earlier wait of
	// the same agent type reported ([Project.Stale]). A wait that ends on
	// a stale task alone has Matched true and no Events.
	Stale []StaleView

	// Background holds the tasks that [Project.Background] lists when the
	// wait ends on events or on a stale task. Such a task alone does not
	// end a wait. It is empty after a timeout and with
	// [WaitOptions.EveryEvent].
	Background []StaleView

	// LastPass is the record of the last [WaitOptions.TriggerPoll] pass of
	// this wait, nil when it ran none.
	LastPass *PollPass
}

// Wait blocks until the log has a WAKING event whose actor is not a
// ([Project.classifyEvent] decides which kind counts, per event and, for
// session.stopped, per read — see there), or until [WaitOptions.Timeout]
// elapses. An event of the actor `system` can be such a match, because a is
// never `system` ([DetectActor] refuses it).
//
// With [WaitOptions.Settle] positive, Wait does not return on the first
// waking event it finds: it keeps reading the log until Settle has passed
// since that first one, then returns with every event since the start
// point, waking and quiet alike, in one batch. With no waking event,
// [maxQuietBacklog] events of actors other than a, or [maxQuietBacklogAge]
// since the first of them, also end the wait, and it returns every event
// since the start point. Events that a itself wrote never end it by these
// limits. With Settle zero (the type's own default), a waking event ends the
// wait at once, as if there were no settling at all: a match already in the
// log when Wait starts ends the wait immediately, exactly as it always has.
//
// [WaitOptions.EveryEvent] skips all of this and restores the plain rule
// Wait had before: the first event of any kind from an actor other than a
// ends the wait, with no settling and no quiet-backlog limit.
//
// With [WaitOptions.TriggerPoll] set, Wait also runs [Project.Poll]'s pass
// at that interval while it waits, except while a relay runs for the board
// ([Project.LiveRelay]): the relay runs the pass then, and Wait reads the record
// of the last pass ([Project.LastPoll]) and writes the errors of the relay to
// [WaitOptions.Errors]. The first pass runs after
// the first read of the log. Each pass takes its states from the wait's [Follower], so a pass that
// writes nothing decodes only the events that the log gained since the wait's
// last read. A write of a pass starts from the saved state under the log's lock,
// as each write does. A move
// that a pass makes is an event of `system`, so it counts like any other. A pass
// that fails does not end the wait; each distinct error it returns goes to
// [WaitOptions.Errors] once, no matter how many passes repeat it.
//
// Wait also ends when a task turns stale ([Project.Stale]) and no earlier
// wait of the same agent type reported that silence: the tasks are in
// [WaitResult.Stale]. Wait records them, so a later wait reports a task
// again only after it has a newer event and goes silent again. It reads the
// clock to find the earliest moment a task can turn stale and does not
// sleep past it. [WaitOptions.EveryEvent] does not report stale tasks.
//
// Wait follows the log ([Follower]): after its first read, it reads only the
// new events. It reads the whole log again when the file was replaced or
// edited, and when a reloaded profile must fold events that the old one could
// not.
//
// Wait also compares the saved state ([SavedStateWitness]) about once a minute:
// the state that Wait folded from the first event is the witness. A difference
// switches the saved state off, and the event that says so ends the wait.
//
// Wait reads the profile again when a file of it changes, after each read of
// the log. A profile that does not load, or that does not agree with the log
// that was read, does not end the wait: it keeps the last good profile and
// reports the error once to [WaitOptions.Errors].
//
// Wait polls the log; it never holds the log's lock between reads, so a
// writer never waits on it. Each read takes the log's own shared lock, so a
// read during a concurrent write sees either the write's events or none of
// them, never a torn line.
func (p *Project) Wait(a Actor, opts WaitOptions) (result WaitResult, _ error) {
	var lastPass *PollPass
	defer func() { result.LastPass = lastPass }()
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
	now := p.now
	if now == nil {
		now = p.waitClock()
	}
	var deadline time.Time
	if opts.Timeout > 0 {
		deadline = time.Now().Add(opts.Timeout)
	}
	var nextTriggerPoll time.Time
	seenErrors := map[string]bool{}
	relayLive := false
	// passErrors holds the errors in seenErrors that a pass met.
	passErrors := map[string]bool{}
	if opts.TriggerPoll > 0 {
		nextTriggerPoll = time.Now()
	}
	reported := map[string]int{}
	if !opts.EveryEvent {
		var err error
		if reported, err = p.readStaleReported(a.Name); err != nil {
			return WaitResult{}, err
		}
	}
	var settleDeadline time.Time
	var backlogSince time.Time
	// The zero Reloader loads at the first pass, so that a change made since
	// the caller loaded p is not lost.
	reloader := Reloader{load: p.loadForReload}
	// The first read folds nothing, so that the first turn folds the log once,
	// with the profile that it loads after the read.
	follower := &Follower{p: p, eventsOnly: true}
	// read gives a pass the state of the wait with the events that the log
	// gained since. A follower that keeps only events ([WaitOptions.EveryEvent])
	// has no folded state, so read folds them.
	read := func() (*State, error) {
		s, err := follower.Next()
		if err != nil || !follower.eventsOnly {
			return s, err
		}
		events, err := s.Events()
		if err != nil {
			return nil, err
		}
		return p.fold(events)
	}
	passed := false
	var witness SavedStateWitness
	for {
		_, readErr := follower.Next()
		var unfit profileError
		if readErr != nil && !errors.As(readErr, &unfit) {
			return WaitResult{}, readErr
		}
		// The profile is read after the events, so that it is at least as
		// new as they are.
		next, rerr := reloader.Reload(p)
		if rerr != nil {
			reportOnce(opts.Errors, seenErrors, "could not reload the project, keeping the last good one: "+rerr.Error())
		}
		if next != p {
			var moved *Follower
			var err error
			if readErr == nil {
				moved, err = follower.moveTo(next, opts.EveryEvent)
			} else {
				// The old profile could not fold the new events: read the log
				// again with the new one.
				moved = &Follower{p: next, eventsOnly: opts.EveryEvent}
				_, err = moved.Next()
			}
			switch {
			case err == nil:
				p, follower, readErr = next, moved, nil
			case !errors.As(err, &unfit):
				return WaitResult{}, err
			default:
				reportOnce(opts.Errors, seenErrors, "the reloaded profile does not agree with the log, keeping the last good one: "+err.Error())
			}
		}
		if readErr != nil {
			return WaitResult{}, readErr
		}
		// In the first turn, the events are not folded yet when no reloaded
		// profile took them: fold them with p.
		if follower.eventsOnly != opts.EveryEvent {
			moved, err := follower.moveTo(p, opts.EveryEvent)
			if err != nil {
				return WaitResult{}, err
			}
			follower = moved
		}
		if opts.TriggerPoll > 0 && !passed && !time.Now().Before(nextTriggerPoll) {
			if relayLive = p.relayPasses(opts.Errors, seenErrors); relayLive {
				nextTriggerPoll = time.Now().Add(opts.TriggerPoll)
			}
		}
		if relayLive {
			passErrors = p.reportRelayErrors(opts.Errors, seenErrors, passErrors)
		}
		if opts.TriggerPoll > 0 && !passed && !relayLive && !time.Now().Before(nextTriggerPoll) {
			res, err := p.poll("acs wait --poll", read)
			if errors.Is(err, ErrInterrupted) {
				return WaitResult{}, err
			}
			if err != nil {
				reportOnce(opts.Errors, seenErrors, err.Error())
				passErrors[err.Error()] = true
			} else {
				lastPass = &res.Pass
			}
			for _, e := range res.Errors {
				reportOnce(opts.Errors, seenErrors, e.Error())
				passErrors[e.Error()] = true
			}
			nextTriggerPoll = time.Now().Add(opts.TriggerPoll)
			// Read what the pass wrote before the turn goes on.
			passed = true
			continue
		}
		passed = false
		st := follower.state
		if !opts.EveryEvent {
			differed, err := witness.Check(p, st, time.Now())
			if err != nil {
				reportOnce(opts.Errors, seenErrors, "could not compare the saved state: "+err.Error())
			}
			if differed {
				// Read the event that the switch-off recorded.
				continue
			}
		}
		p.traceWaitTurn()
		events, err := st.Events()
		if err != nil {
			return WaitResult{}, err
		}
		tail := eventsAfter(events, after)
		var stale []StaleView
		var nextStale time.Time
		if !opts.EveryEvent {
			var all []StaleView
			all, nextStale = p.Stale(st, now())
			stale = unreportedStale(all, reported)
		}
		done := func() (WaitResult, error) {
			if len(stale) > 0 {
				if err := p.writeStaleReported(a.Name, stale); err != nil {
					return WaitResult{}, err
				}
			}
			return WaitResult{Events: tail, Matched: true, Last: lastSeq(events), Stale: stale, Background: p.Background(st, now())}, nil
		}

		switch {
		case opts.EveryEvent:
			if countOthers(tail, a.Name) > 0 {
				return WaitResult{Events: tail, Matched: true, Last: lastSeq(events)}, nil
			}
		case len(tail) == 0:
			backlogSince, settleDeadline = time.Time{}, time.Time{}
		default:
			others := countOthers(tail, a.Name)
			if others > 0 && backlogSince.IsZero() {
				backlogSince = now()
			}
			wakingCount, err := p.countWakingIn(st, tail, a.Name)
			if err != nil {
				return WaitResult{}, err
			}
			waking := wakingCount > 0
			switch {
			case waking && settleDeadline.IsZero() && opts.Settle <= 0:
				return done()
			case waking && settleDeadline.IsZero():
				settleDeadline = now().Add(opts.Settle)
			case waking && !now().Before(settleDeadline):
				return done()
			case !waking && !settleDeadline.IsZero() && !now().Before(settleDeadline):
				// Whatever armed the window (a session.stopped whose
				// hand-over then landed inside it) reclassified as quiet,
				// and nothing else has taken its place: nothing here needs
				// the caller right now. Un-arm the window, so a later,
				// genuinely waking event starts a fresh one of its own,
				// instead of flushing at once against a stale deadline.
				settleDeadline = time.Time{}
			}
			if others >= maxQuietBacklog || (others > 0 && now().Sub(backlogSince) >= maxQuietBacklogAge) {
				return done()
			}
		}
		if len(stale) > 0 && settleDeadline.IsZero() {
			return done()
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
		if !nextStale.IsZero() {
			if remaining := nextStale.Sub(now()); remaining < sleep {
				sleep = remaining
			}
		}
		if opts.TriggerPoll > 0 {
			if remaining := time.Until(nextTriggerPoll); remaining < sleep {
				sleep = remaining
			}
		}
		if sleep > 0 {
			time.Sleep(sleep)
		}
	}
}

// relayPasses reports whether a relay runs, so that the wait runs no pass of
// its own. A record that cannot be read counts as no relay, and the error goes
// to w once.
func (p *Project) relayPasses(w io.Writer, seen map[string]bool) bool {
	_, live, err := p.LiveRelay()
	if err != nil {
		reportOnce(w, seen, "could not read the record of the relay: "+err.Error())
	}
	return live
}

// reportRelayErrors writes to w each error of the relay's last pass that seen
// does not have. met holds the errors in seen that a pass met, of this wait or
// of the relay, and the result replaces it. When a complete pass of the relay
// no longer has an error of met, the error is removed from seen, so that it is
// written again when it comes back.
func (p *Project) reportRelayErrors(w io.Writer, seen, met map[string]bool) map[string]bool {
	pass, ok, err := p.readPollRecord()
	if err != nil {
		reportOnce(w, seen, "could not read the record of the last pass: "+err.Error())
	}
	if !ok || pass.By != passByRelay {
		return met
	}
	now := map[string]bool{}
	for _, msg := range pass.Errors {
		reportOnce(w, seen, msg)
		now[msg] = true
	}
	// A pass with no end has not met each of its errors yet.
	if pass.Ended.IsZero() {
		maps.Copy(now, met)
		return now
	}
	for msg := range met {
		if !now[msg] {
			delete(seen, msg)
		}
	}
	return now
}

// reportOnce writes msg to w, followed by a newline, unless seen already
// has it. Either way, it records msg as seen. A nil w discards the message.
func reportOnce(w io.Writer, seen map[string]bool, msg string) {
	if seen[msg] {
		return
	}
	seen[msg] = true
	if w != nil {
		fmt.Fprintln(w, msg)
	}
}

// countOthers returns how many of events have an actor other than caller. A
// session of caller writes under caller's name, so its events are not counted.
func countOthers(events []eventlog.Event, caller string) int {
	n := 0
	for _, e := range events {
		if e.Actor != caller {
			n++
		}
	}
	return n
}

// countWaking returns how many of tail are waking events for the wait of
// actor caller ([Project.classifyEvent]). events is the full log as of the
// current read: classifying a note or a stopped session needs the state it
// folds to, for the current status and ownership of the task the event
// names.
func (p *Project) countWaking(events, tail []eventlog.Event, caller string) (int, error) {
	if len(tail) == 0 {
		return 0, nil
	}
	s, err := p.fold(events)
	if err != nil {
		return 0, err
	}
	return p.countWakingIn(s, tail, caller)
}

// countWakingIn is [Project.countWaking] over a state s that the caller
// already folded.
func (p *Project) countWakingIn(s *State, tail []eventlog.Event, caller string) (int, error) {
	n := 0
	for _, e := range tail {
		waking, err := p.classifyEvent(s, e, caller)
		if err != nil {
			return 0, err
		}
		if waking {
			n++
		}
	}
	return n, nil
}

// classifyEvent reports whether e is a waking event: the kind of event that
// ends a wait ([Project.Wait]) and counts toward the waking half of
// [Project.CursorStatus]'s report. s is the state the full log folds to as
// of the current read.
//
// An event whose actor is caller is never waking, whatever its kind: it is
// caller's own last move, not something for caller to wake up to.
//
// Waking: a task moved; a question asked or answered; an item that keeps a task
// in its status opened or closed, which starts or ends a wait; an item closed
// with an outcome that objects to it, such as the rejection of an assumption; the
// first failed delivery of a pointer; a task created;
// session.waiting; session.ended on a task whose status category is active,
// or with no task at all; a check.ran or action.ran that failed; an
// action.ran of agent.spawn whose result is bare "found" — agent.spawn
// already tried to wake that session itself and either could not
// (WakeError names why) or ran on a backend with no way to try at all, so
// the caller still needs to notice and wake it by hand; a note on a task
// whose status category is active, whose status is an interrupt or which waits; a
// session.stopped that [Project.stoppedIsWaking] finds so; a task.edited
// that changes the title, the body or the blockers of a task whose status
// category is not todo; session.unwatched
// and every other event with no task at all. Every other kind is quiet:
// session.started, session.turn-started, session.prompt-queued, a passed check.ran or action.ran (including agent.spawn's
// own "found and woken", and its "found, not woken (ACS_BACKEND=none)" on
// [NoneBackend], which never has a real session for anyone to wake by
// hand), task.linked, any other item.opened or item.closed, an item.delivered
// that is not a first failure, a prompt acknowledgement, approval.given, a task.edited that changes only the
// priority or that names a task in a todo status, and a note on a task in a
// todo, a done, or a frozen non-interrupt status.
func (p *Project) classifyEvent(s *State, e eventlog.Event, caller string) (bool, error) {
	if e.Actor == caller {
		return false, nil
	}
	switch e.ShortType() {
	case TypeSessionTurnStarted, TypeSessionPromptQueued:
		return false, nil
	case TypeTaskMoved, TypeTaskAsked, TypeTaskAnswered, TypeTaskCreated,
		TypeTaskAssumptionRejected, TypeSessionWaiting, TypeSessionUnwatched:
		return true, nil
	case TypeItemOpened:
		return p.holdsItsTask(s, e.Subject, e.Seq()), nil
	case TypeItemClosed:
		var d ItemClosed
		if err := e.DecodeData(&d); err != nil {
			return false, nil
		}
		return p.objects(s, e) || p.holdsItsTask(s, e.Subject, d.Item), nil
	case TypeItemDelivered:
		return firstFailure(s, e), nil
	case TypeSessionEnded:
		return e.Subject == "" || p.taskCategoryIs(s, e.Subject, profile.CategoryActive), nil
	case TypeCheckRan:
		var d CheckRan
		if err := e.DecodeData(&d); err != nil {
			return false, nil
		}
		return !d.Pass, nil
	case TypeActionRan:
		var d ActionRan
		if err := e.DecodeData(&d); err != nil {
			return false, nil
		}
		return !d.Pass || (d.Action == "agent.spawn" && d.Spawned == "found"), nil
	case TypeTaskNoted:
		t, ok := s.Tasks[e.Subject]
		if !ok {
			return false, nil
		}
		st := p.Status(t)
		return st.Category == profile.CategoryActive || st.Interrupt != "" || p.waits(t), nil
	case TypeSessionStopped:
		return p.stoppedIsWaking(s, e)
	case TypeTaskEdited:
		t, ok := s.Tasks[e.Subject]
		if !ok || p.Status(t).Category == profile.CategoryTodo {
			return false, nil
		}
		var d TaskEdited
		if err := e.DecodeData(&d); err != nil {
			return false, nil
		}
		return d.Title != nil || d.Body != nil || d.BlockedBy != nil, nil
	default:
		return e.Subject == "", nil // every other event with no task: a project fact.
	}
}

// holdsItsTask reports whether the item seq of the task id is of a type that
// keeps a task in its status: such an item opens or ends a wait.
func (p *Project) holdsItsTask(s *State, id string, seq int) bool {
	t := s.Tasks[id]
	if t == nil {
		return false
	}
	i := t.Item(seq)
	return i != nil && p.Profile.Items[i.Type].Keeps(i.Hold)
}

// taskCategoryIs reports whether the task named subject is, in s, in a
// status of the given category. A subject that names no task is not.
func (p *Project) taskCategoryIs(s *State, subject, category string) bool {
	t, ok := s.Tasks[subject]
	return ok && p.Status(t).Category == category
}

// stoppedIsWaking decides [Project.classifyEvent]'s one case that reads
// more than the event itself: a session.stopped, e. With no task (a
// project-scope session's own stop), it is waking outright, the same as any
// other event with no task. On a task, it is waking only if the task is
// still in a status that e's own actor — the stopped session's agent type —
// owns, the task does not wait, and no task.moved or task.asked by that same
// actor landed on the task after e.
//
// A hand-over moves the task away from the agent type that owned it (or
// into an interrupt status, which no agent type owns), so a session that
// stops right after one is quiet: the move already woke the caller, and the
// stop adds nothing. A session that stops mid-work, with nothing having
// moved the task since, stays waking: nobody else has any reason to know
// yet.
//
// The end of an interrupted turn ([StopInterrupted]) is always quiet: the
// prompt that records it starts the session's next turn.
//
// s is folded from the log as of the current read, so this answer can
// change between one read and the next: [Project.Wait] keeps collecting
// during its settle window, and a hand-over landing inside it reclassifies
// an e that first looked waking.
func (p *Project) stoppedIsWaking(s *State, e eventlog.Event) (bool, error) {
	if stopReason(e) == StopInterrupted {
		return false, nil
	}
	if e.Subject == "" {
		return true, nil
	}
	t, ok := s.Tasks[e.Subject]
	if !ok || p.Status(t).Owner != e.Actor || len(p.HeldBy(t)) > 0 {
		return false, nil
	}
	events, err := t.Events()
	if err != nil {
		return false, err
	}
	for _, later := range events {
		if later.Seq() <= e.Seq() || later.Actor != e.Actor {
			continue
		}
		if typ := later.ShortType(); typ == TypeTaskMoved || typ == TypeTaskAsked {
			return false, nil
		}
	}
	return true, nil
}

// stopReason returns the [SessionStopped.Reason] of a session.stopped event.
func stopReason(e eventlog.Event) string {
	var d SessionStopped
	_ = e.DecodeData(&d)
	return d.Reason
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

// objects reports whether the item.closed event e closed an item with an
// objection: an outcome that needs a note and that is not for the opener. A
// close by the engine is none.
func (p *Project) objects(s *State, e eventlog.Event) bool {
	if e.Actor == profile.ActorSystem {
		return false
	}
	var d ItemClosed
	if err := e.DecodeData(&d); err != nil {
		return false
	}
	t := s.Tasks[e.Subject]
	if t == nil {
		return false
	}
	item := t.Item(d.Item)
	if item == nil || p.Profile.Items[item.Type] == nil {
		return false
	}
	o := p.Profile.Items[item.Type].Outcomes[d.Outcome]
	return o.NoteRequired() && !slices.Contains(o.Restrict, profile.ActorOpener)
}
