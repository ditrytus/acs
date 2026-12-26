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
	// Choice is the option that the close chose, for a type whose options the
	// opener gives.
	Choice string `json:"choice,omitempty"`
	Note   string `json:"note,omitempty"`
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
	Hold   bool
	// Outcome is empty while the item is open. Choice is the option of the
	// opener that the close chose, empty for a close with no option. ClosedBy
	// is the actor who closed the item, and Note is what that actor added.
	Outcome  string
	Choice   string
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
			i.Outcome, i.Choice, i.ClosedBy, i.Note = d.Outcome, d.Choice, e.Actor, d.Note
			for _, to := range d.Deliver {
				i.Owed = append(i.Owed, Delivery{To: to})
			}
		}
	}
	return nil
}

// options returns what the opener of i gave to choose from, nil when the type
// takes no options or i has none.
func (p *Project) options(i *Item) []string {
	typ := p.Profile.Items[i.Type]
	if typ == nil || typ.OptionsArg() == "" {
		return nil
	}
	return profile.Options(i.Args[typ.OptionsArg()])
}

// ItemState is "open", the option that closed the item, or the word of the
// profile for the outcome that closed it. When the profile has no such word, it
// is "withdrawn" for the outcome withdraw, else the name of the outcome.
func (p *Project) ItemState(i *Item) string {
	if i.Open() {
		return itemOpen
	}
	if i.Choice != "" {
		return i.Choice
	}
	var o profile.ItemOutcome
	if typ := p.Profile.Items[i.Type]; typ != nil {
		o = typ.Outcomes[i.Outcome]
	}
	return stateWord(i.Outcome, o)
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
		if it.Args[name].Kind == profile.ItemArgOptions {
			if err := checkOptions(it, name, profile.Options(args[name])); err != nil {
				return err
			}
		}
	}
	return nil
}

// checkOptions checks the options that the argument name holds. An option
// closes the item, is typed into a session as a part of a pointer, and is read
// as the state of the closed item. So it cannot be the name of an outcome, hold
// a control character, or be a word that an item can read as its state.
func checkOptions(it *profile.ItemType, name string, options []string) error {
	states := stateWords(it)
	seen := map[string]bool{}
	for _, o := range options {
		switch {
		case o == "":
			return fmt.Errorf("the argument %q has an empty option", name)
		case seen[o]:
			return fmt.Errorf("the argument %q has the option %q twice", name, o)
		case !profile.OneLine(o):
			return fmt.Errorf("the argument %q: the option %q must be one line with no control character", name, o)
		}
		if _, ok := it.Outcomes[o]; ok {
			return fmt.Errorf("the argument %q: the option %q is the name of an outcome of the type", name, o)
		}
		if states[o] {
			return fmt.Errorf("the argument %q: the option %q is a word for the state of an item", name, o)
		}
		seen[o] = true
	}
	return nil
}

// stateWords are the words that [Project.ItemState] can give an item of the
// type it, other than an option.
func stateWords(it *profile.ItemType) map[string]bool {
	words := map[string]bool{itemOpen: true}
	for name, o := range it.Outcomes {
		words[stateWord(name, o)] = true
	}
	return words
}

// stateWord is the word for an item that the outcome name closed.
func stateWord(name string, o profile.ItemOutcome) string {
	if o.Done != "" {
		return o.Done
	}
	if name == profile.ItemOutcomeWithdraw {
		return "withdrawn"
	}
	return name
}

// CloseItem closes the open item seq of the task id with an outcome of its
// type, records note with it and gives the pointers of the outcome's route. The
// actor a, from a session on the task session, must be one that the outcome
// lets choose it. Only a human can close an item whose type the profile does
// not have, with any outcome.
func (p *Project) CloseItem(a Actor, session, id string, seq int, outcome, note string) error {
	added, err := p.transact(func(s *State) ([]eventlog.Event, error) {
		t, err := s.Task(id)
		if err != nil {
			return nil, err
		}
		e, err := p.closeEvent(actorOnTask{Actor: a, session: session}, t, seq, outcome, strings.TrimSpace(note))
		return []eventlog.Event{e}, err
	})
	if err != nil {
		return p.explain(err)
	}
	p.deliverAdded(added)
	return nil
}

// CloseItems closes, in one write, the items seqs on the task id, and records
// note with each. outcomes gives, for each type of items that it closes, the
// outcome. With seqs empty it closes every open item of those types. It gives
// the pointers of each outcome's route. It is the close of a command that a
// profile names, so it refuses an item of another type. The actor a, from a
// session on the task session, must be one that the outcome lets choose it. It
// returns the types of the items it closed, in the order of seqs.
func (p *Project) CloseItems(a Actor, session, id string, outcomes map[string]string, seqs []int, note string) ([]string, error) {
	types := strings.Join(slices.Sorted(maps.Keys(outcomes)), " or ")
	var closed []string
	added, err := p.transact(func(s *State) ([]eventlog.Event, error) {
		closed = nil
		t, err := s.Task(id)
		if err != nil {
			return nil, err
		}
		want := seqs
		if len(want) == 0 {
			for _, i := range t.OpenItems() {
				if outcomes[i.Type] != "" {
					want = append(want, i.Seq)
				}
			}
			if len(want) == 0 {
				return nil, fmt.Errorf("%s has no open %s", t.ID, types)
			}
		}
		var out []eventlog.Event
		done := map[int]bool{}
		for _, seq := range want {
			if done[seq] {
				continue
			}
			done[seq] = true
			i := t.Item(seq)
			if i == nil || outcomes[i.Type] == "" {
				return nil, fmt.Errorf("%s has no %s #%d", t.ID, types, seq)
			}
			closed = append(closed, i.Type)
			e, err := p.closeEvent(actorOnTask{Actor: a, session: session}, t, seq, outcomes[i.Type], strings.TrimSpace(note))
			if err != nil {
				return nil, err
			}
			out = append(out, e)
		}
		return out, nil
	})
	if err != nil {
		return nil, p.explain(err)
	}
	p.deliverAdded(added)
	return closed, nil
}

// closeEvent is the event that closes one item, after its checks.
func (p *Project) closeEvent(a actorOnTask, t *Task, seq int, outcome, note string) (eventlog.Event, error) {
	item := t.Item(seq)
	if item == nil {
		return eventlog.Event{}, fmt.Errorf("%s has no item #%d", t.ID, seq)
	}
	it := p.Profile.Items[item.Type]
	var deliver []string
	var choice string
	chosen := outcome
	if it != nil && outcome != "" {
		if options := p.options(item); len(options) > 0 {
			_, declared := it.Outcomes[outcome]
			switch {
			case declared && outcome != it.ChoiceOutcome():
			case slices.Contains(options, outcome):
				choice, outcome = outcome, it.ChoiceOutcome()
			default:
				return eventlog.Event{}, noOption(item, it, outcome, options)
			}
		}
	}
	switch {
	case outcome == "":
		return eventlog.Event{}, errors.New("the close needs an outcome")
	case it == nil:
		if !a.IsHuman() {
			return eventlog.Event{}, fmt.Errorf("only a human can close %s #%d, because the profile has no type %q; you are %s", item.Type, seq, item.Type, a)
		}
	default:
		o, ok := it.Outcomes[outcome]
		if !ok {
			return eventlog.Event{}, fmt.Errorf("the type %q has no outcome %q (known: %s)", item.Type, outcome, strings.Join(slices.Sorted(maps.Keys(it.Outcomes)), ", "))
		}
		if !p.may(o.Restrict, a, t, item) {
			return eventlog.Event{}, fmt.Errorf("only %s can %s %s #%d; you are %s", whoMay(o.Restrict, t, item), chosen, item.Type, seq, a)
		}
		if o.NoteRequired() && note == "" {
			return eventlog.Event{}, fmt.Errorf("the outcome %q needs a note that says why", outcome)
		}
		if p.hasSessions() {
			for _, r := range o.Route {
				deliver = append(deliver, r.To)
			}
		}
	}
	if !item.Open() {
		return eventlog.Event{}, fmt.Errorf("%s #%d of %s is not open: it was %s", item.Type, seq, t.ID, p.ItemState(item))
	}
	return p.event(a.Actor, TypeItemClosed, t.ID, ItemClosed{Item: seq, Outcome: outcome, Choice: choice, Note: note, Deliver: deliver})
}

// noOption refuses a close of an item with options by a word that is neither
// an option nor an outcome that closes it by its name.
func noOption(item *Item, it *profile.ItemType, word string, options []string) error {
	others := slices.DeleteFunc(slices.Sorted(maps.Keys(it.Outcomes)), func(name string) bool { return name == it.ChoiceOutcome() })
	text := fmt.Sprintf("%s #%d does not close with %q: give one of its options (%s)", item.Type, item.Seq, word, strings.Join(options, ", "))
	if len(others) > 0 {
		text += ", or the outcome " + strings.Join(others, " or ")
	}
	return errors.New(text)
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

// cardOutcomes returns the words that the card of the item i of t offers to
// the human, and none when "Needs you" shows no card for i. For an item with
// options, they are the options, in the order of the opener. Else they are the
// names of outcomes, sorted: those that the human may choose on t and that are
// not for the opener to choose, such as a withdrawal. A type whose every outcome
// of the human is also the opener's offers them all.
func (p *Project) cardOutcomes(t *Task, i *Item) []string {
	typ := p.Profile.Items[i.Type]
	if typ == nil || !typ.Show.Card {
		return nil
	}
	human := actorOnTask{Actor: Actor{Name: profile.ActorHuman}}
	if options := p.options(i); len(options) > 0 {
		if o, ok := typ.Outcomes[typ.ChoiceOutcome()]; ok && p.may(o.Restrict, human, t, i) {
			return options
		}
		return nil
	}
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
