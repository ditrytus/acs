package board

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/ditrytus/acs/internal/eventlog"
	"github.com/ditrytus/acs/internal/profile"
)

// The results of [ItemDelivered]. Any other result is why an attempt failed,
// except one that begins with [resultSkipped], which settles the pointer too.
const (
	resultDelivered = "delivered"
	resultSkipped   = "skipped: "
)

// ItemDelivered is the data of an item.delivered event: one attempt to give
// the pointer to the closed item Item to Role, for the entry of the outcome's
// route whose to is To. Session is the backend reference of the session.
type ItemDelivered struct {
	Item    int    `json:"item"`
	To      string `json:"to"`
	Role    string `json:"role,omitempty"`
	Session string `json:"session,omitempty"`
	Result  string `json:"result"`
}

func (d ItemDelivered) settled() bool {
	return d.Result == resultDelivered || strings.HasPrefix(d.Result, resultSkipped)
}

func (d ItemDelivered) describe(subject string) string {
	switch {
	case d.Result == resultDelivered:
		return fmt.Sprintf("delivered the pointer to #%d of **%s** to the %s", d.Item, subject, d.Role)
	case d.settled():
		return fmt.Sprintf("sent no pointer to #%d of **%s** to the %s (%s)", d.Item, subject, d.Role, strings.TrimPrefix(d.Result, resultSkipped))
	}
	return fmt.Sprintf("could not deliver the pointer to #%d of **%s** to the %s: %s", d.Item, subject, d.Role, d.Result)
}

// A Delivery is a pointer that the engine owes for one entry of a route.
type Delivery struct {
	To string
	// Role and Result are those of the last attempt, both empty before the
	// first one.
	Role   string
	Result string
	// Failed is the sequence number of the first failed attempt, 0 for none.
	Failed int
}

// delivered folds one attempt, the event with the sequence number seq.
func (i *Item) delivered(seq int, d ItemDelivered) {
	for k := range i.Owed {
		o := &i.Owed[k]
		if o.To != d.To {
			continue
		}
		if d.settled() {
			i.Owed = append(i.Owed[:k:k], i.Owed[k+1:]...)
			return
		}
		o.Role, o.Result = d.Role, d.Result
		if o.Failed == 0 {
			o.Failed = seq
		}
		return
	}
}

// firstFailure reports whether e, an item.delivered event, is the first
// failed attempt of a pointer that is still owed. A later attempt that fails
// again says nothing new.
func firstFailure(s *State, e eventlog.Event) bool {
	var d ItemDelivered
	if e.DecodeData(&d) != nil {
		return false
	}
	t := s.Tasks[e.Subject]
	if t == nil {
		return false
	}
	item := t.Item(d.Item)
	if item == nil {
		return false
	}
	for _, o := range item.Owed {
		if o.Failed == e.Seq() {
			return true
		}
	}
	return false
}

// An Undelivered is a pointer that the engine owes: the closed item, the
// outcome as a word, and the recipient. Why is empty before the first attempt.
type Undelivered struct {
	Item    int    `json:"item" yaml:"item"`
	Type    string `json:"type" yaml:"type"`
	Outcome string `json:"outcome" yaml:"outcome"`
	To      string `json:"to" yaml:"to"`
	Why     string `json:"why,omitempty" yaml:"why,omitempty"`
}

// Undelivered returns the pointers that the engine owes for the items of t.
func (p *Project) Undelivered(t *Task) []Undelivered {
	var out []Undelivered
	for _, i := range t.Items {
		for _, o := range i.Owed {
			to := o.Role
			if to == "" {
				to = o.To
			}
			out = append(out, Undelivered{Item: i.Seq, Type: i.Type, Outcome: p.ItemState(i), To: to, Why: o.Result})
		}
	}
	return out
}

// hasSessions reports whether the backend of the caller has sessions that a
// pointer can reach. With ACS_BACKEND=none it has none, so a close owes no
// pointer. A backend that cannot be chosen leaves the pointer owed, and the
// attempt records why.
func (p *Project) hasSessions() bool {
	b, err := p.chooseSpawnBackend()
	return err != nil || b.Name() != NoneBackendName
}

// deliverAdded gives the pointers that the item.closed events of added owe.
func (p *Project) deliverAdded(added []eventlog.Event) {
	for _, e := range added {
		var d ItemClosed
		if e.ShortType() == TypeItemClosed && e.DecodeData(&d) == nil && len(d.Deliver) > 0 {
			p.deliver(e.Subject, d.Item)
		}
	}
}

// runDeliveries tries again each pointer that is still owed on a task that is
// not final. It is best effort, as [Project.runDeferredReturns] is.
func (p *Project) runDeliveries(read stateReader) {
	s, err := read()
	if err != nil || !p.hasSessions() {
		return
	}
	for _, id := range s.Order {
		t := s.Tasks[id]
		if p.Status(t).Final {
			continue
		}
		for _, i := range t.Items {
			if len(i.Owed) > 0 {
				p.deliver(id, i.Seq)
			}
		}
	}
}

// deliver gives each pointer that the item seq of the task id still owes, and
// records each attempt. It holds a lock of the item, so that a command and a
// poll pass that run at the same time do not send a pointer twice. A failure
// to record is left to the next pass, which finds the pointer still owed.
func (p *Project) deliver(id string, seq int) {
	_ = withSpawnLock(p.Root, id, fmt.Sprintf("item-%d", seq), func() error {
		s, err := p.State()
		if err != nil {
			return err
		}
		t, err := s.Task(id)
		if err != nil {
			return err
		}
		item := t.Item(seq)
		if item == nil {
			return nil
		}
		for _, o := range item.Owed {
			d := p.attempt(context.Background(), s, t, item, o.To)
			_, err := p.transact(func(*State) ([]eventlog.Event, error) {
				e, err := p.event(Actor{Name: profile.ActorSystem}, TypeItemDelivered, id, d)
				return []eventlog.Event{e}, err
			})
			if err != nil {
				return err
			}
		}
		return nil
	})
}

// route returns the entry of the outcome that closed item whose to is to.
func (p *Project) route(item *Item, to string) (profile.ItemRoute, bool) {
	if typ := p.Profile.Items[item.Type]; typ != nil {
		for _, r := range typ.Outcomes[item.Outcome].Route {
			if r.To == to {
				return r, true
			}
		}
	}
	return profile.ItemRoute{}, false
}

// attempt tries once to give the pointer of the route entry to of item.
func (p *Project) attempt(ctx context.Context, s *State, t *Task, item *Item, to string) ItemDelivered {
	d := ItemDelivered{Item: item.Seq, To: to}
	r, ok := p.route(item, to)
	if !ok {
		d.Result = resultSkipped + "the profile has no such route"
		return d
	}
	d.Role = p.recipient(t, item, r)
	b, err := p.chooseSpawnBackend()
	if err == nil {
		d.Session, err = p.send(ctx, b, s, t, d.Role, p.pointer(t, item, r.Say))
	}
	d.Result = resultDelivered
	if err != nil {
		d.Result = err.Error()
	}
	return d
}

// pointer is the text that a recipient gets: the task, the item, the outcome
// and say. The note of the close stays on the board.
func (p *Project) pointer(t *Task, item *Item, say string) string {
	head := fmt.Sprintf("%s: %s #%d %s", t.ID, item.Type, item.Seq, p.ItemState(item))
	if say == "" {
		return fmt.Sprintf("%s: read acs show %s", head, t.ID)
	}
	return fmt.Sprintf("%s: %s Read acs show %s", head, say, t.ID)
}

// recipient returns the agent type that gets the pointer of r: the first of its
// to and its else that the engine can reach on t, and the coordinator when
// neither can be.
func (p *Project) recipient(t *Task, item *Item, r profile.ItemRoute) string {
	for _, word := range []string{r.To, r.Else} {
		switch word {
		case profile.ActorOpener:
			word = item.Actor
		case profile.ActorOwner:
			word = p.upOwner(t)
		}
		if p.reachable(t, word) {
			return word
		}
	}
	return profile.ActorCoordinator
}

// reachable reports whether role has a session for a pointer on t: it is an
// agent type of the project, or its session on t is alive, can be resumed, or
// is the one that the status of t needs. A final task gets no new session.
func (p *Project) reachable(t *Task, role string) bool {
	agent, ok := p.Profile.Agents[role]
	switch {
	case !ok:
		return false
	case agent.IsProjectScope():
		return true
	}
	switch p.decideTask(t, role).Kind {
	case sessionAlive:
		return true
	case sessionDead:
		return !p.Status(t).Final
	}
	return p.upOwner(t) == role
}

// send types pointer into the live session of role, or resumes or starts the
// session with it, and returns the backend reference of the session. A
// session of the project is never started.
func (p *Project) send(ctx context.Context, b Backend, s *State, t *Task, role, pointer string) (ref string, err error) {
	task := t.ID
	if p.Profile.Agents[role].IsProjectScope() {
		task = ""
	}
	err = withSpawnLock(p.Root, task, role, func() error {
		var (
			d sessionDecision
			m = upMember{agent: role, task: task}
		)
		if task == "" {
			events, err := s.ProjectEvents()
			if err != nil {
				return err
			}
			if d = p.decide(events, role); d.Kind != sessionAlive {
				return errors.New("the project has no live session of the " + role)
			}
			ref = d.Ref
			_, err = p.upWake(ctx, b, m, nil, d, pointer)
			return err
		}
		if d = p.decideTask(t, role); d.Kind == sessionAlive {
			ref = d.Ref
			_, err := p.upWake(ctx, b, m, t, d, pointer)
			return err
		}
		cwd, err := p.taskCwd(t, role)
		if err != nil {
			return err
		}
		plan, err := p.planTaskSession(t, role, cwd, "")
		if err != nil {
			return err
		}
		plan.Message += " " + pointer
		res, err := p.startOrRevive(ctx, Actor{Name: profile.ActorSystem}, b, task, plan, s, d, restoredMessage+" "+pointer, SpawnResult{Plan: plan, Backend: b.Name()})
		ref = res.Ref
		return err
	})
	return ref, err
}
