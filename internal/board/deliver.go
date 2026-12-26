package board

import (
	"cmp"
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
// the pointer to the closed item Item. To is the to of the route entry, Role is
// the agent type that it resolved to, and Session is the backend reference of
// the session.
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

// failed reports whether the attempt did not give the pointer, so that it is
// still owed.
func (d ItemDelivered) failed() bool { return !d.settled() }

func (d ItemDelivered) describe(subject string) string {
	role := cmp.Or(d.Role, d.To)
	switch {
	case d.Result == resultDelivered:
		return fmt.Sprintf("delivered the pointer to #%d on **%s** to the %s", d.Item, subject, role)
	case d.settled():
		return fmt.Sprintf("sent no pointer to #%d on **%s** to the %s (%s)", d.Item, subject, role, strings.TrimPrefix(d.Result, resultSkipped))
	}
	return fmt.Sprintf("could not deliver the pointer to #%d on **%s** to the %s: %s", d.Item, subject, role, d.Result)
}

// failedDelivery reports whether e is an item.delivered event of a failed
// attempt.
func failedDelivery(e eventlog.Event) bool {
	var d ItemDelivered
	return e.ShortType() == TypeItemDelivered && e.DecodeData(&d) == nil && d.failed()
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
// The command that wrote them has passed the checks of a write, and a failure
// to record stays with the next pass, which finds the pointer still owed.
func (p *Project) deliverAdded(added []eventlog.Event) {
	for _, e := range added {
		var d ItemClosed
		if e.ShortType() == TypeItemClosed && e.DecodeData(&d) == nil && len(d.Deliver) > 0 {
			_ = p.deliver(e.Subject, d.Item)
		}
	}
}

// runDeliveries tries again each pointer that is still owed on a task that is
// not final, and returns why an attempt could not be made or recorded.
func (p *Project) runDeliveries(read stateReader) []error {
	s, err := read()
	if err != nil {
		return []error{err}
	}
	if !p.hasSessions() {
		return nil
	}
	var errs []error
	for _, id := range s.Order {
		t := s.Tasks[id]
		if p.Status(t).Final {
			continue
		}
		for _, i := range t.Items {
			if len(i.Owed) == 0 {
				continue
			}
			if err := p.deliver(id, i.Seq); err != nil {
				errs = append(errs, fmt.Errorf("%s: the pointer to #%d: %w", id, i.Seq, err))
			}
		}
	}
	return errs
}

// deliver gives each pointer that the item seq of the task id still owes, and
// records each attempt. It holds a lock of the item, so that a command and a
// poll pass that run at the same time do not send a pointer twice. A build
// that may not write to the board sends nothing.
func (p *Project) deliver(id string, seq int) error {
	if err := p.checkLiveBoard(); err != nil {
		return err
	}
	return withSpawnLock(p.Root, id, fmt.Sprintf("item-%d", seq), func() error {
		_, item, err := p.owingItem(id, seq)
		if err != nil || item == nil {
			return err
		}
		for _, o := range item.Owed {
			// Each entry reads the board again: the one before it can have
			// started the session that this one needs.
			t, item, err := p.owingItem(id, seq)
			if err != nil || item == nil {
				return err
			}
			d := p.attempt(context.Background(), t, item, o)
			_, err = p.transact(func(*State) ([]eventlog.Event, error) {
				e, err := p.event(Actor{Name: profile.ActorSystem}, TypeItemDelivered, id, d)
				return []eventlog.Event{e}, err
			})
			if err != nil {
				return p.explain(err)
			}
		}
		return nil
	})
}

// owingItem reads the task id and its item seq, nil when the task has no such
// item.
func (p *Project) owingItem(id string, seq int) (*Task, *Item, error) {
	s, err := p.State()
	if err != nil {
		return nil, nil, err
	}
	t, err := s.Task(id)
	if err != nil {
		return nil, nil, err
	}
	return t, t.Item(seq), nil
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
	// The pointer of a resume, which no outcome names.
	if to == profile.ActorOwner {
		return profile.ItemRoute{To: to}, true
	}
	return profile.ItemRoute{}, false
}

// attempt tries once to give the pointer that o owes for item. A pointer whose
// last attempt saw no turn can have started one since: it is delivered then,
// and is not typed again.
func (p *Project) attempt(ctx context.Context, t *Task, item *Item, o Delivery) ItemDelivered {
	d := ItemDelivered{Item: item.Seq, To: o.To}
	r, ok := p.route(item, o.To)
	if !ok {
		d.Result = resultSkipped + "the profile has no such route"
		return d
	}
	pointer := p.pointer(t, item, r.Say)
	if o.Role != "" {
		// The pointer names the outcome, so no prompt before the close holds it.
		seen, err := p.awaitPrompt(o.Role, p.subjectOf(o.Role, t), pointer, item.Seq, 0)
		if err == nil && seen {
			d.Role, d.Result = o.Role, resultDelivered
			return d
		}
	}
	d.Role = p.recipient(t, item, r)
	b, err := p.chooseSpawnBackend()
	if err == nil {
		d.Session, err = p.send(ctx, b, t.ID, d.Role, pointer)
	}
	d.Result = resultDelivered
	if err != nil {
		d.Result = err.Error()
	}
	return d
}

// subjectOf is the subject of the events of the session of role that gets a
// pointer on t: the task, or "" for an agent type of the scope project.
func (p *Project) subjectOf(role string, t *Task) string {
	if p.Profile.Agents[role].IsProjectScope() {
		return ""
	}
	return t.ID
}

// pointer is the text that a recipient gets: the task, the item, the outcome
// and say. The note of the close stays on the board.
func (p *Project) pointer(t *Task, item *Item, say string) string {
	// The profile holds each text to one line, but for the space around it.
	say = strings.TrimSpace(say)
	head := fmt.Sprintf("%s: %s #%d %s", t.ID, item.Type, item.Seq, strings.TrimSpace(p.ItemState(item)))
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
			word = p.Status(t).Owner
		}
		if p.reachable(t, word) {
			return word
		}
	}
	return profile.ActorCoordinator
}

// reachable reports whether a pointer on t can go to role. An agent type of the
// scope project always can, with or without a live session. An agent type of
// the scope task can when its session on t is alive, or is dead and t is not
// final, or when it owns the status of t.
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
	return p.Status(t).Owner == role
}

// send types pointer into the live session of role for the task id, or resumes
// or starts the session with it, and returns the backend reference of the
// session. It reads the board and decides under the lock of the session, as
// [Project.Up] does. A session of the project is never started.
func (p *Project) send(ctx context.Context, b Backend, id, role, pointer string) (ref string, err error) {
	project := p.Profile.Agents[role].IsProjectScope()
	task := id
	if project {
		task = ""
	}
	err = withSpawnLock(p.Root, task, role, func() error {
		s, err := p.State()
		if err != nil {
			return err
		}
		m := upMember{agent: role, task: task}
		if project {
			events, err := s.ProjectEvents()
			if err != nil {
				return err
			}
			d := p.decide(events, role)
			if d.Kind != sessionAlive {
				return errors.New("the project has no live session of the " + role)
			}
			ref = d.Ref
			_, err = p.upWake(ctx, b, m, nil, d, pointer)
			return err
		}
		t, err := s.Task(id)
		if err != nil {
			return err
		}
		d := p.decideTask(t, role)
		if d.Kind == sessionAlive {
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
		if d.Kind == sessionNone && p.Profile.Workflows[t.Workflow].Statuses[t.Status].Instance == "reuse" {
			events, err := t.Events()
			if err != nil {
				return err
			}
			var window string
			if d, window, err = p.unloggedWindow(ctx, b, plan, events); err != nil {
				return err
			}
			if window != "" {
				ref = window
				_, err := p.upWake(ctx, b, m, t, sessionDecision{Ref: window}, pointer)
				return err
			}
		}
		plan.Message += " " + pointer
		res, err := p.startOrRevive(ctx, Actor{Name: profile.ActorSystem}, b, id, plan, s, d, restoredMessage+" "+pointer, SpawnResult{Plan: plan, Backend: b.Name()})
		ref = res.Ref
		return err
	})
	return ref, err
}
