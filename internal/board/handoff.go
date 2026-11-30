package board

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/ditrytus/acs/internal/eventlog"
)

// DefaultHandoffTimeout is how long acs waits for a live session to end its
// turn after the request for a handoff note. [Load] gives it to every
// project; a [Project] with a zero HandoffTimeout never asks.
const DefaultHandoffTimeout = 2 * time.Minute

// handoffPrefix starts the text of a handoff note.
const handoffPrefix = "handoff:"

// A handoffResult is what [Project.requestHandoff] found.
type handoffResult struct {
	// Asked is true when the request started a turn of the session.
	Asked bool
	// Typed is true when acs typed the request into the session's window,
	// whether or not a turn began.
	Typed bool
	// NoteSeq is the sequence of the first handoff note on the task after
	// the request, 0 when there is none.
	NoteSeq int
}

// handoffRequest is the message that asks a session for a handoff note.
func handoffRequest(task string) string {
	return fmt.Sprintf("acs is about to end this session. Write a %s note on %s now. Start from `acs show %s`: take the status from its status line, not from your memory. Say in the note what is in flight, what was tried and failed, what comes next, pointers not copies, no secret. Then end your turn.", handoffPrefix, task, task)
}

// handoffLine is the sentence for the first message of a replacement
// session: where the predecessor's note is, or that none came.
func handoffLine(task string, r handoffResult, timeout time.Duration) string {
	if r.NoteSeq > 0 {
		return fmt.Sprintf("Your predecessor left a handoff note, sequence %d: acs show %s", r.NoteSeq, task)
	}
	if !r.Asked {
		return "The session did not take the handoff request: it started no turn, so no handoff note came."
	}
	return fmt.Sprintf("No handoff note came within %s.", timeout)
}

// requestHandoff asks the session that ref names at place for a handoff note
// on task. It delivers the request the way a wake is delivered: the request is
// confirmed by the session.turn-started or session.prompt-queued of agent on
// task that carries it, with one [WakeNudger] try in between. A request that
// gets neither ends the call at once, with Asked false. Only a confirmed
// request waits up to timeout for the end of the turn: a session.stopped or a
// session.waiting of agent on task after the request, the end of an
// interrupted turn excepted (see [turnEnded]). A session that watches
// may stop only while a wait is armed, and the log then records
// session.stopped. A session.waiting means the session is blocked on a prompt
// in its own window and makes no progress, so it ends the wait too.
//
// It asks nothing, and returns a zero result, when timeout is zero, when b
// cannot type into a session (it is not a [Waker]), or when the request fails:
// the session that acs replaces or closes anyway must not block that.
func (p *Project) requestHandoff(ctx context.Context, b Backend, ref string, place Place, agent, task string, timeout time.Duration) (handoffResult, error) {
	waker, ok := b.(Waker)
	if !ok || timeout <= 0 {
		return handoffResult{}, nil
	}
	after, err := p.lastSeq()
	if err != nil {
		return handoffResult{}, err
	}
	request := handoffRequest(task)
	if err := waker.Wake(ctx, ref, place, request); err != nil {
		return handoffResult{}, nil
	}
	seen, err := p.confirmDelivery(b, ref, place, agent, task, request, after)
	if err != nil {
		return handoffResult{}, err
	}
	if !seen {
		return handoffResult{Typed: true}, nil
	}
	deadline := time.Now().Add(timeout)
	for {
		events, err := p.Log.ReadAll()
		if err != nil {
			return handoffResult{}, p.explain(err)
		}
		if turnEnded(events, agent, task, after) || !time.Now().Before(deadline) {
			return handoffResult{Asked: true, Typed: true, NoteSeq: handoffNoteSeq(events, task, after)}, nil
		}
		time.Sleep(min(wakeConfirmPoll, time.Until(deadline)))
	}
}

// turnEnded reports whether events hold a session.stopped or a
// session.waiting of agent on task after sequence number after. The end of an
// interrupted turn does not count: the prompt after the interrupt writes it,
// and the request itself can be that prompt.
func turnEnded(events []eventlog.Event, agent, task string, after int) bool {
	for _, e := range events {
		if e.Seq() <= after || e.Actor != agent || e.Subject != task {
			continue
		}
		if t := e.ShortType(); t == TypeSessionStopped && stopReason(e) != StopInterrupted || t == TypeSessionWaiting {
			return true
		}
	}
	return false
}

// handoffNoteSeq returns the sequence of the first task.noted event on task
// after sequence number after whose text starts with "handoff:", 0 if none.
func handoffNoteSeq(events []eventlog.Event, task string, after int) int {
	for _, e := range events {
		if e.Seq() <= after || e.Subject != task || e.ShortType() != TypeTaskNoted {
			continue
		}
		var d TaskNoted
		if err := e.DecodeData(&d); err == nil && strings.HasPrefix(strings.ToLower(strings.TrimSpace(d.Text)), handoffPrefix) {
			return e.Seq()
		}
	}
	return 0
}
