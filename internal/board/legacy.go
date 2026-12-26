package board

import (
	"fmt"

	"github.com/ditrytus/acs/internal/eventlog"
	"github.com/ditrytus/acs/internal/profile"
)

// outcomeAnswer is the outcome that an old answer closes its question with.
const outcomeAnswer = "answer"

// legacyEvent reports whether e is an event that the log of an earlier version
// holds and that the fold reads as item events. t is the task of e as the
// events before e leave it, nil when there is none. An answer to a wait on a
// task is not one: that wait still moves the task.
func legacyEvent(e eventlog.Event, t *Task) (bool, error) {
	switch e.ShortType() {
	case TypeTaskAssumed, TypeTaskAssumptionAcked, TypeTaskAssumptionRejected, TypeTaskAssumptionWithdrawn:
		return true, nil
	case TypeTaskAsked:
		var d TaskAsked
		if err := e.DecodeData(&d); err != nil {
			return false, err
		}
		return d.Kind == profile.InterruptDecision, nil
	case TypeTaskAnswered:
		return t != nil && t.ReturnTo == "", nil
	}
	return false, nil
}

// translate returns the item events that say what the old event e of the task t
// says, each with the sequence number, the time and the actor of e. An event
// that closes several assumptions gives one item.closed for each, and an answer
// with no open question gives none. legacy is the map of the profile
// ([profile.Profile.Legacy]).
func translate(e eventlog.Event, t *Task, legacy map[string]string) ([]eventlog.Event, error) {
	kind, what := profile.LegacyAssumption, "old assumption events"
	if typ := e.ShortType(); typ == TypeTaskAsked || typ == TypeTaskAnswered {
		kind, what = profile.LegacyQuestion, "old questions"
	}
	typ, ok := legacy[kind]
	if !ok {
		return nil, fmt.Errorf("the log holds %s, and the profile names no type of items for them; add `legacy: {%s: TYPE}` to the profile", what, kind)
	}
	one := func(short string, data any) ([]eventlog.Event, error) {
		n, err := e.Retyped(short, data)
		return []eventlog.Event{n}, err
	}
	switch e.ShortType() {
	case TypeTaskAsked:
		var d TaskAsked
		if err := e.DecodeData(&d); err != nil {
			return nil, err
		}
		if t.Status != d.From {
			return nil, fmt.Errorf("task %s is in %s, not %s", t.ID, t.Status, d.From)
		}
		return one(TypeItemOpened, &ItemOpened{Type: typ, Args: map[string]string{profile.ItemTextArg: d.Question}})
	case TypeTaskAnswered:
		var d TaskAnswered
		if err := e.DecodeData(&d); err != nil {
			return nil, err
		}
		open := t.OpenItems()
		for k := len(open) - 1; k >= 0; k-- {
			if open[k].Type == typ {
				return one(TypeItemClosed, &ItemClosed{Item: open[k].Seq, Outcome: outcomeAnswer, Note: d.Answer})
			}
		}
		return nil, nil
	case TypeTaskAssumed:
		var d TaskAssumed
		if err := e.DecodeData(&d); err != nil {
			return nil, err
		}
		return one(TypeItemOpened, &ItemOpened{Type: typ, Args: map[string]string{profile.ItemTextArg: d.Text}})
	case TypeTaskAssumptionAcked:
		var d TaskAssumptionAcked
		if err := e.DecodeData(&d); err != nil {
			return nil, err
		}
		var out []eventlog.Event
		for _, seq := range d.Sequences {
			n, err := e.Retyped(TypeItemClosed, &ItemClosed{Item: seq, Outcome: outcomeAcknowledge})
			if err != nil {
				return nil, err
			}
			out = append(out, n)
		}
		return out, nil
	case TypeTaskAssumptionRejected:
		var d TaskAssumptionRejected
		if err := e.DecodeData(&d); err != nil {
			return nil, err
		}
		return one(TypeItemClosed, &ItemClosed{Item: d.Sequence, Outcome: outcomeReject, Note: d.Note})
	case TypeTaskAssumptionWithdrawn:
		var d TaskAssumptionWithdrawn
		if err := e.DecodeData(&d); err != nil {
			return nil, err
		}
		return one(TypeItemClosed, &ItemClosed{Item: d.Sequence, Outcome: profile.ItemOutcomeWithdraw, Note: d.Note})
	}
	return nil, fmt.Errorf("%s is not an old event", e.ShortType())
}
