package profile

import (
	"errors"
	"fmt"
	"maps"
	"slices"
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
)

// LegacyAssumption is the kind of the old assumption events, as a key of
// [Profile.Legacy].
const LegacyAssumption = "assumption"

// legacyKinds are the kinds of old events that the engine translates to items.
var legacyKinds = []string{LegacyAssumption}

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

// HumanCloses reports whether the human can choose the outcome.
func (o ItemOutcome) HumanCloses() bool {
	return slices.Contains(o.Restrict, ActorHuman) || slices.Contains(o.Restrict, ActorAny)
}

// CardOutcomes returns the names of the outcomes that a card of the type
// offers to the human, sorted: the ones that the human can choose and that are
// not for the opener to choose, such as a withdrawal. A type whose every
// outcome of the human is also the opener's offers them all.
func (t *ItemType) CardOutcomes() []string {
	var own, all []string
	for _, name := range slices.Sorted(maps.Keys(t.Outcomes)) {
		o := t.Outcomes[name]
		if !o.HumanCloses() {
			continue
		}
		all = append(all, name)
		if !slices.Contains(o.Restrict, ActorOpener) {
			own = append(own, name)
		}
	}
	if len(own) == 0 {
		return all
	}
	return own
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
		for _, arg := range slices.Sorted(maps.Keys(t.Args)) {
			if !transitionNamePattern.MatchString(arg) {
				add("%s.args.%s: the name must match %s", at, arg, transitionNamePattern)
			}
			if kind := t.Args[arg].Kind; kind != ItemArgText {
				errs = append(errs, fmt.Errorf("%s.args.%s: the kind %q is %w (known: %s)", at, arg, kind, errItemFeature, ItemArgText))
			}
		}
		actors(at+".open", t.Open.Restrict)
		roles(at+".open", t.Open.Roles)
		switch t.Response {
		case "", ItemResponseNone, ItemResponseText:
		default:
			errs = append(errs, fmt.Errorf("%s: the response %q is %w (known: %s, %s)", at, t.Response, errItemFeature, ItemResponseNone, ItemResponseText))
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
		if !slices.Contains(legacyKinds, kind) {
			errs = append(errs, fmt.Errorf("legacy.%s: the kind is %w (known: %s)", kind, errItemFeature, legacyKinds[0]))
			continue
		}
		if _, ok := p.Items[p.Legacy[kind]]; !ok {
			add("legacy.%s: %q is not a type of items", kind, p.Legacy[kind])
		}
	}
	return errs
}

// errItemFeature ends the error of a key of an item type that the engine does
// not know.
var errItemFeature = errors.New("not implemented yet")
