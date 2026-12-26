package board

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/ditrytus/acs/internal/eventlog"
	"github.com/ditrytus/acs/internal/profile"
)

// ItemOpened is the data of an item.opened event: an item of a type opened on
// the task that is the subject of the event. The sequence number of the event
// is the id of the item.
type ItemOpened struct {
	Type string            `json:"type"`
	Args map[string]string `json:"args,omitempty"`
	// Hold is the choice of the opener, for a type that lets the opener
	// choose whether the item holds.
	Hold bool `json:"hold,omitempty"`
}

// ItemClosed is the data of an item.closed event: the outcome closed the item
// with the id Item. The first close wins.
type ItemClosed struct {
	Item    int    `json:"item"`
	Outcome string `json:"outcome"`
	Note    string `json:"note,omitempty"`
	// Deliver names the to of each entry of the outcome's route: the pointers
	// that the engine owes until an item.delivered settles them.
	Deliver []string `json:"deliver,omitempty"`
}

// itemOpen is the state of an item that no outcome closed, as
// [Project.ItemState] gives it.
const itemOpen = "open"

// An Item is one thing that is open on a task until an outcome closes it. The
// profile says what its type means; the item holds only the name of the type
// and what the opener gave.
type Item struct {
	Seq   int
	Type  string
	Actor string
	Args  map[string]string
	// Status is the status of the task at the time the item was opened.
	Status string
	// Interrupt is the interrupt status that a question of a log of an earlier
	// version moved the task to, empty for every other item.
	Interrupt string
	Hold      bool
	// Outcome is empty while the item is open. ClosedBy is the actor who closed
	// it, and Note is what that actor added.
	Outcome  string
	ClosedBy string
	Note     string
	// Owed holds the pointers of the outcome's route that are not delivered.
	Owed []Delivery
}

// Open reports whether no outcome closed the item.
func (i *Item) Open() bool { return i.Outcome == "" }

// Text is the text of the item: its argument of that name, or all its
// arguments.
func (i *Item) Text() string {
	if s, ok := i.Args[profile.ItemTextArg]; ok {
		return s
	}
	var parts []string
	for _, name := range slices.Sorted(maps.Keys(i.Args)) {
		parts = append(parts, name+"="+i.Args[name])
	}
	return strings.Join(parts, " ")
}

// Item returns the item of t with the id seq, or nil if t has none.
func (t *Task) Item(seq int) *Item {
	for _, i := range t.Items {
		if i.Seq == seq {
			return i
		}
	}
	return nil
}

// OpenItems returns the open items of t, in the order they were opened.
func (t *Task) OpenItems() []*Item {
	var open []*Item
	for _, i := range t.Items {
		if i.Open() {
			open = append(open, i)
		}
	}
	return open
}

// applyItem folds an item event.
func (s *State) applyItem(e eventlog.Event) error {
	t, err := s.Task(e.Subject)
	if err != nil {
		return err
	}
	switch e.ShortType() {
	case TypeItemOpened:
		var d ItemOpened
		if err := e.DecodeData(&d); err != nil {
			return err
		}
		t.Items = append(t.Items, &Item{Seq: e.Seq(), Type: d.Type, Actor: e.Actor, Args: maps.Clone(d.Args), Status: t.Status, Hold: d.Hold})
	case TypeItemDelivered:
		var d ItemDelivered
		if err := e.DecodeData(&d); err != nil {
			return err
		}
		if i := t.Item(d.Item); i != nil {
			i.delivered(e.Seq(), d)
		}
	case TypeItemClosed:
		var d ItemClosed
		if err := e.DecodeData(&d); err != nil {
			return err
		}
		if i := t.Item(d.Item); i != nil && i.Open() {
			i.Outcome, i.ClosedBy, i.Note = d.Outcome, e.Actor, d.Note
			for _, to := range d.Deliver {
				i.Owed = append(i.Owed, Delivery{To: to})
			}
		}
	}
	return nil
}

// ItemState is "open", or the word of the profile for the outcome that closed
// the item. When the profile has no such word, it is "withdrawn" for the
// outcome withdraw, else the name of the outcome.
func (p *Project) ItemState(i *Item) string {
	if i.Open() {
		return itemOpen
	}
	if typ := p.Profile.Items[i.Type]; typ != nil {
		if done := typ.Outcomes[i.Outcome].Done; done != "" {
			return done
		}
	}
	if i.Outcome == profile.ItemOutcomeWithdraw {
		return "withdrawn"
	}
	return i.Outcome
}

// An actorOnTask is who asks to open or close an item: the actor, and the task
// of its session, empty for a project session or a human.
type actorOnTask struct {
	Actor
	session string
}

func (a actorOnTask) String() string {
	if a.session != "" {
		return a.Name + " on " + a.session
	}
	return a.Name
}

// may reports whether a restrict of an item type lets a do it on the task t.
// item is the item to close, nil for an open.
func (p *Project) may(restrict profile.Actors, a actorOnTask, t *Task, item *Item) bool {
	here := a.session == "" || a.session == t.ID
	for _, r := range restrict {
		switch r {
		case profile.ActorAny:
			return true
		case profile.ActorOpener:
			if item != nil && a.Name == item.Actor && here {
				return true
			}
		case profile.ActorOwner:
			if a.Name == p.Status(t).Owner && here {
				return true
			}
		case profile.ActorProject:
			if a.session == "" && p.Profile.Agents[a.Name].Scope == profile.ScopeProject {
				return true
			}
		default:
			if a.Name == r {
				return true
			}
		}
	}
	return false
}

// whoMay names the actors that restrict lets act on the task t.
func whoMay(restrict profile.Actors, t *Task, item *Item) string {
	var names []string
	for _, r := range restrict {
		switch r {
		case profile.ActorHuman:
			continue
		case profile.ActorOpener:
			if item == nil || item.Actor == profile.ActorHuman {
				continue
			}
			names = append(names, fmt.Sprintf("%s session on %s or for the project", withArticle(item.Actor), t.ID))
		case profile.ActorOwner:
			names = append(names, "the owner of the status of "+t.ID)
		case profile.ActorProject:
			names = append(names, "a session of the project")
		default:
			names = append(names, withArticle(r))
		}
	}
	if slices.Contains(restrict, profile.ActorHuman) || slices.Contains(restrict, profile.ActorOpener) && len(names) == 0 {
		if len(names) == 0 {
			return "a human"
		}
		return strings.Join(names, ", ") + ", or a human,"
	}
	return strings.Join(names, " or ")
}

// OpenItem opens an item of the type typ on the task id with args, and returns
// its id. The actor a, from a session on the task session (empty for a project
// session or a human), must be one that the type lets open an item. hold is the
// choice of the opener that the item holds, which only a type with the key hold
// takes.
func (p *Project) OpenItem(a Actor, session, id, typ string, args map[string]string, hold bool) (int, error) {
	added, err := p.transact(func(s *State) ([]eventlog.Event, error) {
		t, err := s.Task(id)
		if err != nil {
			return nil, err
		}
		it := p.Profile.Items[typ]
		if it == nil {
			return nil, fmt.Errorf("the profile has no type of items %q (known: %s)", typ, strings.Join(slices.Sorted(maps.Keys(p.Profile.Items)), ", "))
		}
		who := actorOnTask{Actor: a, session: session}
		if !p.may(it.Open.Restrict, who, t, nil) {
			return nil, fmt.Errorf("only %s can open an item of the type %q; you are %s", whoMay(it.Open.Restrict, t, nil), typ, who)
		}
		if err := checkItemArgs(typ, it, args); err != nil {
			return nil, err
		}
		if hold && it.Open.Hold != profile.ItemHoldOpener {
			return nil, fmt.Errorf("the type %q does not let the opener choose the hold", typ)
		}
		if p.Status(t).Final && it.Keeps(hold) {
			return nil, fmt.Errorf("%s is in %s, which is final: nothing there can wait for an item of the type %q", t.ID, t.Status, typ)
		}
		e, err := p.event(a, TypeItemOpened, t.ID, ItemOpened{Type: typ, Args: args, Hold: hold})
		return []eventlog.Event{e}, err
	})
	if err != nil {
		return 0, p.explain(err)
	}
	return added[0].Seq(), nil
}

func checkItemArgs(typ string, it *profile.ItemType, args map[string]string) error {
	for _, name := range slices.Sorted(maps.Keys(args)) {
		if _, ok := it.Args[name]; !ok {
			return fmt.Errorf("the type %q has no argument %q (known: %s)", typ, name, strings.Join(slices.Sorted(maps.Keys(it.Args)), ", "))
		}
	}
	for _, name := range slices.Sorted(maps.Keys(it.Args)) {
		if it.Args[name].Required && strings.TrimSpace(args[name]) == "" {
			return fmt.Errorf("the type %q needs the argument %q: %s", typ, name, it.Args[name].Help)
		}
	}
	return nil
}

// CloseItem closes the open item seq of the task id with an outcome of its
// type, records note with it and gives the pointers of the outcome's route. The
// actor a, from a session on the task session, must be one that the outcome
// lets choose it. Only a human can close an item whose type the profile does
// not have, with any outcome. When the close ends the wait of the task, the
// owner of its status gets a pointer too.
func (p *Project) CloseItem(a Actor, session, id string, seq int, outcome, note string) error {
	return p.closeItems(a, session, id, outcome, note, func(*Task) ([]int, error) { return []int{seq}, nil })
}

// CloseItems closes, in one write, the items seqs of the type typ on the task
// id with an outcome, and records note with each. With seqs empty it closes
// every open item of the type. It gives the pointers of the outcome's route. It
// is the close of a command that a profile names, so it refuses an item of
// another type. The actor a, from a session on the task session, must be one
// that the outcome lets choose it.
func (p *Project) CloseItems(a Actor, session, id, typ string, seqs []int, outcome, note string) error {
	return p.closeItems(a, session, id, outcome, note, func(t *Task) ([]int, error) {
		want := seqs
		if len(want) == 0 {
			for _, i := range t.OpenItems() {
				if i.Type == typ {
					want = append(want, i.Seq)
				}
			}
			if len(want) == 0 {
				return nil, fmt.Errorf("%s has no open %s", t.ID, typ)
			}
		}
		for _, seq := range want {
			if i := t.Item(seq); i == nil || i.Type != typ {
				return nil, fmt.Errorf("%s has no %s #%d", t.ID, typ, seq)
			}
		}
		return want, nil
	})
}

// closeItems closes, in one write, the items of the task id that pick names,
// and gives the pointers.
func (p *Project) closeItems(a Actor, session, id, outcome, note string, pick func(*Task) ([]int, error)) error {
	who := actorOnTask{Actor: a, session: session}
	added, err := p.transact(func(s *State) ([]eventlog.Event, error) {
		t, err := s.Task(id)
		if err != nil {
			return nil, err
		}
		seqs, err := pick(t)
		if err != nil {
			return nil, err
		}
		var closing []ItemClosed
		done := map[int]bool{}
		for _, seq := range seqs {
			if done[seq] {
				continue
			}
			done[seq] = true
			c, err := p.closeData(who, t, seq, outcome, strings.TrimSpace(note))
			if err != nil {
				return nil, err
			}
			closing = append(closing, c)
		}
		if len(closing) > 0 && p.hasSessions() && p.resumes(t, closing, who) {
			last := &closing[len(closing)-1]
			last.Deliver = append(last.Deliver, profile.ActorOwner)
		}
		var out []eventlog.Event
		for _, c := range closing {
			e, err := p.event(a, TypeItemClosed, t.ID, c)
			if err != nil {
				return nil, err
			}
			out = append(out, e)
		}
		return out, nil
	})
	if err != nil {
		return p.explain(err)
	}
	p.deliverAdded(added)
	return nil
}

// closeData is the data of the event that closes one item, after its checks.
func (p *Project) closeData(a actorOnTask, t *Task, seq int, outcome, note string) (ItemClosed, error) {
	var none ItemClosed
	item := t.Item(seq)
	if item == nil {
		return none, fmt.Errorf("%s has no item #%d", t.ID, seq)
	}
	it := p.Profile.Items[item.Type]
	var deliver []string
	switch {
	case outcome == "":
		return none, errors.New("the close needs an outcome")
	case it == nil:
		if !a.IsHuman() {
			return none, fmt.Errorf("only a human can close %s #%d, because the profile has no type %q; you are %s", item.Type, seq, item.Type, a)
		}
	default:
		o, ok := it.Outcomes[outcome]
		if !ok {
			return none, fmt.Errorf("the type %q has no outcome %q (known: %s)", item.Type, outcome, strings.Join(slices.Sorted(maps.Keys(it.Outcomes)), ", "))
		}
		if !p.may(o.Restrict, a, t, item) {
			return none, fmt.Errorf("only %s can %s %s #%d; you are %s", whoMay(o.Restrict, t, item), outcome, item.Type, seq, a)
		}
		if o.NoteRequired() && note == "" {
			return none, fmt.Errorf("the outcome %q needs a note that says why", outcome)
		}
		if p.hasSessions() {
			for _, r := range o.Route {
				deliver = append(deliver, r.To)
			}
		}
	}
	if !item.Open() {
		return none, fmt.Errorf("%s #%d of %s is not open: it was %s", item.Type, seq, t.ID, p.ItemState(item))
	}
	return ItemClosed{Item: seq, Outcome: outcome, Note: note, Deliver: deliver}, nil
}

// GoneItems returns a line for each open item of s whose type the profile does
// not have: it has no card, and only a human can close it.
func (p *Project) GoneItems(s *State) []string {
	var lines []string
	for _, id := range s.Order {
		for _, i := range s.Tasks[id].OpenItems() {
			if p.Profile.Items[i.Type] == nil {
				lines = append(lines, fmt.Sprintf("%s #%d: an open item of the type %q, which the profile does not have; only a human can close it, with `acs item close %s %d OUTCOME`", id, i.Seq, i.Type, id, i.Seq))
			}
		}
	}
	return lines
}

// An ItemCount is how many open items of one type a task has.
type ItemCount struct {
	Type  string `json:"type"`
	Count int    `json:"count"`
}

// CardCounts counts, by type and in the order of the types' names, the open
// items of t that "Needs you" shows as cards.
func (p *Project) CardCounts(t *Task) []ItemCount {
	n := map[string]int{}
	for _, i := range t.OpenItems() {
		if len(p.cardOutcomes(t, i)) > 0 {
			n[i.Type]++
		}
	}
	var out []ItemCount
	for _, typ := range slices.Sorted(maps.Keys(n)) {
		out = append(out, ItemCount{Type: typ, Count: n[typ]})
	}
	return out
}

// cardOutcomes returns the names of the outcomes that the card of the item i
// of t offers to the human, sorted, and none when "Needs you" shows no card for
// i. They are the outcomes that the human may choose on t and that are not for
// the opener to choose, such as a withdrawal. A type whose every outcome of the
// human is also the opener's offers them all.
func (p *Project) cardOutcomes(t *Task, i *Item) []string {
	typ := p.Profile.Items[i.Type]
	// The items of the question type are drawn as questions.
	if q, _ := p.Profile.QuestionType(); typ == nil || !typ.Show.Card || i.Type == q {
		return nil
	}
	human := actorOnTask{Actor: Actor{Name: profile.ActorHuman}}
	var own, all []string
	for _, name := range slices.Sorted(maps.Keys(typ.Outcomes)) {
		o := typ.Outcomes[name]
		if !p.may(o.Restrict, human, t, i) {
			continue
		}
		all = append(all, name)
		if !slices.Contains(o.Restrict, profile.ActorOpener) {
			own = append(own, name)
		}
	}
	if len(own) == 0 {
		return all
	}
	return own
}
