package profile

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
)

// The actor words that only the restrict of an item type can name, beside an
// agent type and [ActorHuman].
const (
	// ActorAny is every actor.
	ActorAny = "any"
	// ActorOpener is the agent type that opened the item, from a session on the
	// task of the item or for the project.
	ActorOpener = "opener"
	// ActorOwner is the owner of the task's status, from a session on the task
	// or for the project.
	ActorOwner = "owner"
	// ActorProject is an agent type whose scope is the project, from a session
	// of the project.
	ActorProject = "project"
)

// The values of the keys of an item type.
const (
	// ItemArgText is the kind of an argument that holds text.
	ItemArgText = "text"
	// ItemResponseNone means that the close of an item gives no answer.
	ItemResponseNone = "none"
	// ItemResponseText means that the close of an item gives an answer as text.
	ItemResponseText = "text"
	// ItemNoteRequired is the note of an outcome that needs a note.
	ItemNoteRequired = "required"
	// ItemHoldOpener means that the opener of an item says if the item holds.
	ItemHoldOpener = "opener"
	// ItemOutcomeWithdraw is the outcome that closes each open item of a task
	// that enters a done status.
	ItemOutcomeWithdraw = "withdraw"
	// holdCurrent is the set of a hold that is the status of the task at the
	// time the item was opened.
	holdCurrent = "current"
)

// LegacyAssumption is the kind of the old assumption events, as a key of
// [Profile.Legacy].
const LegacyAssumption = "assumption"

// ErrNotImplemented identifies a profile feature that the engine parses but
// does not do yet.
var ErrNotImplemented = errors.New("not implemented yet")

// legacyOutcomes gives, for each kind of old events that the engine translates
// to items, the outcomes that the type which takes them must have.
var legacyOutcomes = map[string][]string{LegacyAssumption: {"acknowledge", "reject", ItemOutcomeWithdraw}}

// pageKinds are the kinds of needs, cards and notes that the dashboard page has
// itself: a type of items with one of these names would be drawn as two things.
var pageKinds = []string{"answer", "blocked", "move", "note", "nothing", "permission", "proposal", "question", "review", "status"}

// An ItemType is a kind of thing that can be open on a task until an outcome
// closes it.
type ItemType struct {
	// Description says what an item of this type means for its task.
	Description string             `yaml:"description"`
	Args        map[string]ItemArg `yaml:"args"`
	Open        ItemOpen           `yaml:"open"`
	// Response is [ItemResponseNone], also when empty, or [ItemResponseText].
	Response string                 `yaml:"response"`
	Outcomes map[string]ItemOutcome `yaml:"outcomes"`
	Show     ItemShow               `yaml:"show"`
	// Holds lists the moves of the task that an open item refuses.
	Holds []Hold `yaml:"holds"`
}

// A Hold names the moves that an open item refuses. Exactly one field is set.
type Hold struct {
	// Leave refuses a move out of a status of the set.
	Leave *StatusSet `yaml:"leave"`
	// Enter refuses a move from outside the set into it.
	Enter *StatusSet `yaml:"enter"`
}

// Set returns the key of the hold that is set, leave or enter, and its set.
func (h Hold) Set() (key string, set *StatusSet) {
	if h.Leave != nil {
		return "leave", h.Leave
	}
	return "enter", h.Enter
}

// A StatusSet is a set of statuses of a workflow. In YAML it is the word
// current, a list of status names, or {category: NAME}.
type StatusSet struct {
	// Current means the status of the task at the time the item was opened.
	Current  bool
	Statuses []string
	Category string
}

// UnmarshalYAML accepts the three forms of a [StatusSet].
func (s *StatusSet) UnmarshalYAML(n *yaml.Node) error {
	bad := fmt.Errorf("line %d: a set of statuses is %s, a list of statuses, or {category: NAME}", n.Line, holdCurrent)
	switch n.Kind {
	case yaml.ScalarNode:
		if n.Value != holdCurrent {
			return bad
		}
		s.Current = true
		return nil
	case yaml.SequenceNode:
		return n.Decode(&s.Statuses)
	case yaml.MappingNode:
		var m struct {
			Category string `yaml:"category"`
		}
		if err := strictDecode(n, &m); err != nil {
			return err
		}
		s.Category = m.Category
		return nil
	}
	return bad
}

// String names the set in the words of a profile.
func (s *StatusSet) String() string {
	switch {
	case s.Current:
		return holdCurrent
	case s.Category != "":
		return "category " + s.Category
	}
	return strings.Join(s.Statuses, ", ")
}

// Has reports whether the set holds the status name of w. opened is the status
// of the task at the time the item was opened.
func (s *StatusSet) Has(w *Workflow, name, opened string) bool {
	switch {
	case s.Current:
		return name == opened
	case s.Category != "":
		return w.Statuses[name].Category == s.Category
	}
	return slices.Contains(s.Statuses, name)
}

// An ItemArg is one value that the opener of an item gives.
type ItemArg struct {
	Kind     string `yaml:"kind"`
	Required bool   `yaml:"required"`
	Help     string `yaml:"help"`
}

// ItemOpen says who opens an item of a type, and when.
type ItemOpen struct {
	Restrict Actors `yaml:"restrict"`
	// When is for the opener: the circumstances in which to open an item.
	When string `yaml:"when"`
	// Roles adds a sentence to When for one agent type.
	Roles map[string]string `yaml:"roles"`
	// Hold is [ItemHoldOpener], or empty. When it is empty, each item of the
	// type holds what [ItemType.Holds] says.
	Hold string `yaml:"hold"`
}

// An ItemOutcome is one way to close an item.
type ItemOutcome struct {
	Restrict Actors `yaml:"restrict"`
	// Note is [ItemNoteRequired], or empty.
	Note  string            `yaml:"note"`
	When  string            `yaml:"when"`
	Roles map[string]string `yaml:"roles"`
	// Done is the word for an item that this outcome closed. The name of the
	// outcome is the word when Done is empty.
	Done string `yaml:"done"`
}

// ItemShow says how an item of a type is drawn.
type ItemShow struct {
	// Card draws a card in "Needs you" while the item is open and the human can
	// close it.
	Card bool `yaml:"card"`
}

// NoteRequired reports whether the outcome needs a note.
func (o ItemOutcome) NoteRequired() bool { return o.Note == ItemNoteRequired }

// MayCard reports whether "Needs you" can show a card for an item of the type:
// the type says so, and an outcome can be the human's on some task.
func (t *ItemType) MayCard() bool {
	if !t.Show.Card {
		return false
	}
	for _, o := range t.Outcomes {
		if slices.ContainsFunc(o.Restrict, func(a string) bool {
			return a == ActorHuman || a == ActorAny || a == ActorOwner || a == ActorOpener
		}) {
			return true
		}
	}
	return false
}

func (p *Profile) validateHold(at string, h Hold) []error {
	var errs []error
	add := func(format string, args ...any) { errs = append(errs, fmt.Errorf(format, args...)) }
	if (h.Leave == nil) == (h.Enter == nil) {
		add("%s: a hold has one of leave and enter", at)
		return errs
	}
	key, set := h.Set()
	switch {
	case set.Current:
	case set.Category != "":
		if !slices.Contains(Categories, set.Category) {
			add("%s.%s: category %q is not known (known: %s)", at, key, set.Category, strings.Join(Categories, ", "))
		}
	case len(set.Statuses) == 0:
		add("%s.%s: the set of statuses is empty", at, key)
	default:
		for _, name := range set.Statuses {
			if !p.hasStatus(name) {
				add("%s.%s: no workflow has the status %q", at, key, name)
			}
		}
	}
	return errs
}

func (p *Profile) hasStatus(name string) bool {
	for _, w := range p.Workflows {
		if _, ok := w.Statuses[name]; ok {
			return true
		}
	}
	return false
}

// validateItems checks the item types and the legacy map.
func (p *Profile) validateItems() []error {
	var errs []error
	add := func(format string, args ...any) { errs = append(errs, fmt.Errorf(format, args...)) }
	actors := func(where string, restrict Actors) {
		if len(restrict) == 0 {
			add("%s: restrict is empty", where)
		}
		for _, a := range restrict {
			switch a {
			case ActorHuman, ActorAny, ActorOpener, ActorOwner, ActorProject:
				continue
			}
			if _, ok := p.Agents[a]; !ok {
				add("%s: restrict %q is not an agent type, human, any, opener, owner or project", where, a)
			}
		}
	}
	roles := func(where string, m map[string]string) {
		for _, name := range slices.Sorted(maps.Keys(m)) {
			if _, ok := p.Agents[name]; !ok && name != ActorHuman {
				add("%s.roles: %q is not an agent type", where, name)
			}
		}
	}
	for _, name := range slices.Sorted(maps.Keys(p.Items)) {
		at := "items." + name
		t := p.Items[name]
		if t == nil {
			add("%s: the type is empty", at)
			continue
		}
		if !transitionNamePattern.MatchString(name) {
			add("%s: the name must match %s", at, transitionNamePattern)
		}
		if slices.Contains(pageKinds, name) {
			add("%s: the dashboard page has a kind of its own with the name %q; use another name", at, name)
		}
		for _, arg := range slices.Sorted(maps.Keys(t.Args)) {
			if !transitionNamePattern.MatchString(arg) {
				add("%s.args.%s: the name must match %s", at, arg, transitionNamePattern)
			}
			if kind := t.Args[arg].Kind; kind != ItemArgText {
				errs = append(errs, fmt.Errorf("%s.args.%s: the kind %q is %w (known: %s)", at, arg, kind, ErrNotImplemented, ItemArgText))
			}
		}
		actors(at+".open", t.Open.Restrict)
		if slices.Contains(t.Open.Restrict, ActorOpener) {
			add("%s.open: restrict %q names nobody: an item has no opener before it is open", at, ActorOpener)
		}
		roles(at+".open", t.Open.Roles)
		switch t.Open.Hold {
		case "":
		case ItemHoldOpener:
			if len(t.Holds) == 0 {
				add("%s.open: hold %q needs holds: the type holds nothing", at, ItemHoldOpener)
			}
		default:
			errs = append(errs, fmt.Errorf("%s.open: the hold %q is %w (known: %s)", at, t.Open.Hold, ErrNotImplemented, ItemHoldOpener))
		}
		for n, h := range t.Holds {
			errs = append(errs, p.validateHold(fmt.Sprintf("%s.holds[%d]", at, n), h)...)
		}
		switch t.Response {
		case "", ItemResponseNone, ItemResponseText:
		default:
			errs = append(errs, fmt.Errorf("%s: the response %q is %w (known: %s, %s)", at, t.Response, ErrNotImplemented, ItemResponseNone, ItemResponseText))
		}
		if len(t.Outcomes) == 0 {
			add("%s: the type has no outcome", at)
		}
		for _, outcome := range slices.Sorted(maps.Keys(t.Outcomes)) {
			where := at + ".outcomes." + outcome
			o := t.Outcomes[outcome]
			if !transitionNamePattern.MatchString(outcome) {
				add("%s: the name must match %s", where, transitionNamePattern)
			}
			actors(where, o.Restrict)
			roles(where, o.Roles)
			if o.Note != "" && o.Note != ItemNoteRequired {
				add("%s: note %q is not known (known: %s)", where, o.Note, ItemNoteRequired)
			}
		}
	}
	for _, kind := range slices.Sorted(maps.Keys(p.Legacy)) {
		outcomes, known := legacyOutcomes[kind]
		if !known {
			errs = append(errs, fmt.Errorf("legacy.%s: the kind is %w (known: %s)", kind, ErrNotImplemented, LegacyAssumption))
			continue
		}
		typ := p.Items[p.Legacy[kind]]
		if typ == nil {
			add("legacy.%s: %q is not a type of items", kind, p.Legacy[kind])
			continue
		}
		for _, outcome := range outcomes {
			if _, ok := typ.Outcomes[outcome]; !ok {
				add("legacy.%s: the type %q has no outcome %q, which an old event closes an item with", kind, p.Legacy[kind], outcome)
			}
		}
	}
	return errs
}
