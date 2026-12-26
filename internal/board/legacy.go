package board

import (
	"fmt"

	"github.com/ditrytus/acs/internal/eventlog"
	"github.com/ditrytus/acs/internal/profile"
)

// legacyEvent reports whether typ is a type of events that the log of an
// earlier version holds and that the fold reads as item events.
func legacyEvent(typ string) bool {
	switch typ {
	case TypeTaskAssumed, TypeTaskAssumptionAcked, TypeTaskAssumptionRejected, TypeTaskAssumptionWithdrawn:
		return true
	}
	return false
}

// translate returns the item events that say what the old event e says, each
// with the sequence number, the time and the actor of e. An event that closes
// several assumptions gives one item.closed for each. legacy is the map of the
// profile ([profile.Profile.Legacy]).
func translate(e eventlog.Event, legacy map[string]string) ([]eventlog.Event, error) {
	typ, ok := legacy[profile.LegacyAssumption]
	if !ok {
		return nil, fmt.Errorf("the log holds old assumption events, and the profile names no type of items for them; add `legacy: {%s: TYPE}` to the profile", profile.LegacyAssumption)
	}
	one := func(short string, data any) ([]eventlog.Event, error) {
		n, err := e.Retyped(short, data)
		return []eventlog.Event{n}, err
	}
	switch e.ShortType() {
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
