package board

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/ditrytus/acs/internal/eventlog"
	"github.com/ditrytus/acs/internal/profile"
)

// A holdError is the refusal of a move that open items hold, and that no
// validator refuses: one error for each item, and one for each full limit.
type holdError struct{ errs []error }

func (e holdError) Error() string { return errors.Join(e.errs...).Error() }

// Unwrap returns the errors of the refusal.
func (e holdError) Unwrap() []error { return e.errs }

// holds returns the holds of the item i, none when i holds nothing. The type of
// an item is read from the profile now, so a change of the type applies to an
// item that is open.
func (p *Project) holds(i *Item) []profile.Hold {
	typ := p.Profile.Items[i.Type]
	if typ == nil || typ.Open.Hold == profile.ItemHoldOpener && !i.Hold {
		return nil
	}
	return typ.Holds
}

// keepsInStatus reports whether a hold of the item i keeps t in the status
// that t is in.
func (p *Project) keepsInStatus(t *Task, i *Item) bool {
	w := p.Profile.Workflows[t.Workflow]
	return slices.ContainsFunc(p.holds(i), func(h profile.Hold) bool {
		return h.Leave != nil && h.Leave.Has(w, t.Status, i.Status)
	})
}

// HeldBy returns the open items that keep t in its status. A task with such an
// item waits: it takes no slot of a limit and is never stale.
func (p *Project) HeldBy(t *Task) []*Item {
	var out []*Item
	for _, i := range t.OpenItems() {
		if p.keepsInStatus(t, i) {
			out = append(out, i)
		}
	}
	return out
}

// resumes reports whether closing the items closing of t ends its wait in a way
// that the owner of its status must be told: the actor a is not that owner, and
// no route of the outcomes reaches it.
func (p *Project) resumes(t *Task, closing []ItemClosed, a actorOnTask) bool {
	held := p.HeldBy(t)
	owner := p.Status(t).Owner
	agent, known := p.Profile.Agents[owner]
	if len(held) == 0 || !known {
		return false
	}
	if a.Name == owner && (a.session == t.ID || a.session == "" && agent.IsProjectScope()) {
		return false
	}
	closes := func(seq int) bool {
		return slices.ContainsFunc(closing, func(c ItemClosed) bool { return c.Item == seq })
	}
	if slices.ContainsFunc(held, func(i *Item) bool { return !closes(i.Seq) }) {
		return false
	}
	for _, c := range closing {
		item := t.Item(c.Item)
		for _, to := range c.Deliver {
			if to == owner || to == profile.ActorOwner || to == profile.ActorOpener && item.Actor == owner {
				return false
			}
		}
	}
	return true
}

// Held reports whether an open item of t holds the move tr.
func (p *Project) Held(t *Task, tr profile.Transition) bool { return len(p.held(t, tr)) > 0 }

// held returns a line for each open item of t that holds the move tr.
func (p *Project) held(t *Task, tr profile.Transition) []error {
	if tr.IgnoresHolds {
		return nil
	}
	w := p.Profile.Workflows[t.Workflow]
	var errs []error
	for _, i := range t.OpenItems() {
		for _, h := range p.holds(i) {
			if h.Leave != nil && tr.From != tr.To && h.Leave.Has(w, tr.From, i.Status) ||
				h.Enter != nil && !h.Enter.Has(w, tr.From, i.Status) && h.Enter.Has(w, tr.To, i.Status) {
				errs = append(errs, fmt.Errorf("held by the open item %s #%d: %s", i.Type, i.Seq, strings.ReplaceAll(i.Text(), "\n", " ")))
				break
			}
		}
	}
	return errs
}

// withdrawals are the events that close each open item of t that holds it,
// because t enters the done status to. An item that holds nothing stays open.
func (p *Project) withdrawals(t *Task, to string) ([]eventlog.Event, error) {
	var out []eventlog.Event
	for _, i := range t.OpenItems() {
		if len(p.holds(i)) == 0 {
			continue
		}
		e, err := p.event(Actor{Name: profile.ActorSystem}, TypeItemClosed, t.ID, ItemClosed{
			Item: i.Seq, Outcome: profile.ItemOutcomeWithdraw, Note: fmt.Sprintf("the task reached %s", to),
		})
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, nil
}
