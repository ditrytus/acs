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
	// ItemTextArg is the name of the argument that holds the text of an item,
	// which the commands of a type take as their TEXT.
	ItemTextArg = "text"
	// ItemResponseNone means that the close of an item gives no answer.
	ItemResponseNone = "none"
	// ItemResponseText means that the close of an item gives an answer as text.
	ItemResponseText = "text"
	// ItemNoteRequired is the note of an outcome that needs a note.
	ItemNoteRequired = "required"
	// ItemHoldOpener means that the opener of an item says if the item holds.
	ItemHoldOpener = "opener"
	// ItemOutcomeWithdraw is the outcome that closes each open item that holds a
	// task, when the task enters a done status.
	ItemOutcomeWithdraw = "withdraw"
	// ItemOutcomeAnswer is the outcome that an answer of a log of an earlier
	// version closes its question with.
	ItemOutcomeAnswer = "answer"
	// holdCurrent is the set of a hold that is the status of the task at the
	// time the item was opened.
	holdCurrent = "current"
)

// The kinds of old events, as keys of [Profile.Legacy].
const (
	// LegacyAssumption is the kind of the old assumption events.
	LegacyAssumption = "assumption"
	// LegacyQuestion is the kind of the old questions and their answers.
	LegacyQuestion = "question"
)

// The names of the commands of the engine that work on the type of items which
// names them: ask opens an item of it, and answer closes one.
const (
	CommandAsk    = "ask"
	CommandAnswer = "answer"
)

// QuestionType returns the name of the type of items that `acs ask` opens, and
// the outcome that `acs answer` closes its items with. Both are empty when no
// type names the command ask.
func (p *Profile) QuestionType() (typ, outcome string) {
	for _, name := range slices.Sorted(maps.Keys(p.Items)) {
		t := p.Items[name]
		if t == nil || t.Open.Command != CommandAsk {
			continue
		}
		for _, o := range slices.Sorted(maps.Keys(t.Outcomes)) {
			if t.Outcomes[o].Command == CommandAnswer {
				return name, o
			}
		}
		return name, ""
	}
	return "", ""
}

// ErrNotImplemented identifies a profile feature that the engine parses but
// does not do yet.
var ErrNotImplemented = errors.New("not implemented yet")

// legacyOutcomes gives, for each kind of old events that the engine translates
// to items, the outcomes that the type which takes them must have.
var legacyOutcomes = map[string][]string{
	LegacyAssumption: {"acknowledge", "reject", ItemOutcomeWithdraw},
	LegacyQuestion:   {ItemOutcomeAnswer, ItemOutcomeWithdraw},
}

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

// HoldsOf returns the holds of an item of the type, none when it holds nothing.
// chosen is the choice of the opener, which counts only for a type that lets
// the opener choose.
func (t *ItemType) HoldsOf(chosen bool) []Hold {
	if t == nil || t.Open.Hold == ItemHoldOpener && !chosen {
		return nil
	}
	return t.Holds
}

// Keeps reports whether an item of the type can keep a task in its status:
// whether one of its [ItemType.HoldsOf] is a leave hold.
func (t *ItemType) Keeps(chosen bool) bool {
	return slices.ContainsFunc(t.HoldsOf(chosen), func(h Hold) bool { return h.Leave != nil })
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
	// Command is the name of a command of acs that opens an item of the type,
	// in addition to acs item open.
	Command string `yaml:"command"`
	// Flag is a flag of acs create and acs edit that opens an item. The engine
	// does not do it yet, so a profile cannot name one.
	Flag string `yaml:"flag"`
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
	// Command is the command of acs that closes an item with the outcome.
	Command string `yaml:"command"`
	// Flag is a flag of acs edit that closes an item. The engine does not do it
	// yet, so a profile cannot name one.
	Flag string `yaml:"flag"`
	// Note is [ItemNoteRequired], or empty.
	Note  string            `yaml:"note"`
	When  string            `yaml:"when"`
	Roles map[string]string `yaml:"roles"`
	// Done is the word for an item that this outcome closed. The name of the
	// outcome is the word when Done is empty.
	Done string `yaml:"done"`
	// Route names who gets a pointer when the outcome closes an item.
	Route []ItemRoute `yaml:"route"`
}

// An ItemRoute is one recipient of the pointer to a closed item. To and Else
// are each an agent type, [ActorOpener] or [ActorOwner]. The engine uses Else
// when it cannot reach To: an agent type of the scope task that has no session
// on the task and does not own its status. It uses the coordinator when it can
// reach neither. An agent type of the scope project is always reached.
type ItemRoute struct {
	To   string `yaml:"to"`
	Else string `yaml:"else"`
	// Say is a sentence that the pointer carries.
	Say string `yaml:"say"`
}

// ItemShow says how an item of a type is drawn.
type ItemShow struct {
	// Card draws a card in "Needs you" while the item is open and the human can
	// close it.
	Card bool `yaml:"card"`
	// Mark is what a task shows while an item of the type holds it in its
	// status, such as "waits for an answer".
	Mark string `yaml:"mark"`
}

// engineCommands and engineFlags are the commands of acs and their flags. A
// profile cannot give one of these names to a command or a flag of its own.
var engineCommands = []string{
	"adopt", "answer", "approve", "ask", "check", "checkpoint", "create", "dashboard", "edit", "help", "hook", "hooks",
	"init", "item", "limits", "link", "list", "log", "move", "note", "otel", "poll", "profile", "prompt", "relay",
	"render", "repair", "restore", "show", "spawn", "start", "up", "version", "wait", "whoami", "workflow",
}

var engineFlags = []string{
	"C", "ack", "add-after", "add-blocker", "after", "all", "arg", "blocked-by", "body", "body-file", "checkpoint",
	"color", "cursor", "cwd", "diff", "dir", "dry-run", "event", "every-event", "file", "force", "force-new", "full", "h",
	"help", "history-full", "hold", "id", "knowledge", "label", "last", "live", "logs", "merged", "n", "name", "no-dashboard", "no-otel",
	"no-reexec", "no-relay", "note", "o", "once", "open", "origin", "output", "owner", "permission-mode", "poll", "port",
	"prefix", "priority", "profile", "push", "push-only", "question", "remove-after", "remove-blocker", "replay",
	"reset-cursor", "role", "sections", "settle", "since", "stacked-on", "stale", "status", "task", "timeout", "title",
	"type", "unlabel", "unstack", "until", "url", "where", "workdir", "worktrees",
}

// A ShortCommand is a command of acs that a profile names for a type of items.
type ShortCommand struct {
	Name string
	// Type is the type of items that the command works on.
	Type string
	// Outcome is the outcome that the command closes an item with, empty for
	// the command that opens an item.
	Outcome string
}

// ShortCommands returns the commands that the types of items name: by type,
// the command that opens first, then those of the outcomes by name.
func (p *Profile) ShortCommands() []ShortCommand {
	var out []ShortCommand
	for _, name := range slices.Sorted(maps.Keys(p.Items)) {
		t := p.Items[name]
		if t == nil {
			continue
		}
		if t.Open.Command != "" {
			out = append(out, ShortCommand{Name: t.Open.Command, Type: name})
		}
		for _, outcome := range slices.Sorted(maps.Keys(t.Outcomes)) {
			if c := t.Outcomes[outcome].Command; c != "" {
				out = append(out, ShortCommand{Name: c, Type: name, Outcome: outcome})
			}
		}
	}
	return out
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

// rootRoute is the route that the built-in root gives the outcome.
func (p *Profile) rootRoute(typ, outcome string) []ItemRoute {
	if t := p.rootItems[typ]; t != nil {
		return t.Outcomes[outcome].Route
	}
	return nil
}

// validateRoute checks the route of one outcome. An entry that is one of
// builtin, the route of the built-in root, may have an else that the profile
// does not have, because the root cannot know which agent types a project has.
func (p *Profile) validateRoute(add func(string, ...any), where string, route, builtin []ItemRoute) {
	known := func(word string) bool {
		_, ok := p.Agents[word]
		return ok || word == ActorOpener || word == ActorOwner
	}
	seen := map[string]bool{}
	for _, r := range route {
		switch {
		case r.To == "":
			add("%s: an entry has no to", where)
		case !known(r.To):
			add("%s: to %q is not an agent type, opener or owner", where, r.To)
		case seen[r.To]:
			add("%s: to %q is there twice", where, r.To)
		}
		seen[r.To] = true
		if !oneLine(r.Say) {
			add("%s: say %q must be one line: a pointer is typed into a session, where a line break or a tab is a key", where, r.Say)
		}
		if r.Else != "" && !known(r.Else) && !slices.Contains(builtin, r) {
			add("%s: else %q is not an agent type, opener or owner", where, r.Else)
		}
	}
}

// keys are what a backend types as a key and not as text: the characters
// themselves, and the two characters that name one of them.
var keys = []string{"\n", "\r", "\t", `\n`, `\r`, `\t`}

// oneLine reports whether text, without the space around it, can be typed into
// a session as one prompt.
func oneLine(text string) bool {
	text = strings.TrimSpace(text)
	return !slices.ContainsFunc(keys, func(k string) bool { return strings.Contains(text, k) })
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
	commands := map[string]string{}
	// shared holds the commands that only outcomes with a required note name:
	// their call names the item, so the engine knows its type.
	shared := map[string]bool{}
	// names checks the command and the flag that the part where of a type names.
	// engine is the one command of the engine that this part can name.
	names := func(where, typ, command, flagName, engine string, noted bool) {
		if command != "" {
			switch other, dup := commands[command]; {
			case command == engine && !dup:
				commands[command] = typ
			case slices.Contains(engineCommands, command) && command != engine:
				add("%s.command: %q is a command of the engine", where, command)
			case !transitionNamePattern.MatchString(command):
				add("%s.command: the name %q must match %s", where, command, transitionNamePattern)
			case dup && !(noted && shared[command] && other != typ):
				add("%s.command: the command %q is named twice, by the types %q and %q", where, command, other, typ)
			default:
				commands[command] = typ
				shared[command] = noted
			}
		}
		switch {
		case flagName == "":
		case slices.Contains(engineFlags, flagName):
			add("%s.flag: %q is a flag of the engine", where, flagName)
		default:
			errs = append(errs, fmt.Errorf("%s.flag: a flag of a type of items is %w", where, ErrNotImplemented))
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
		// The page draws the items that acs ask opens as its questions.
		if slices.Contains(pageKinds, name) && (name != LegacyQuestion || t.Open.Command != CommandAsk) {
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
		names(at+".open", name, t.Open.Command, t.Open.Flag, CommandAsk, false)
		if t.Open.Command == CommandAsk {
			if _, ok := t.Args["text"]; !ok {
				add("%s.open: the command %q needs the argument text", at, CommandAsk)
			}
			if !slices.ContainsFunc(slices.Collect(maps.Values(t.Outcomes)), func(o ItemOutcome) bool { return o.Command == CommandAnswer }) {
				add("%s.open: the command %q needs an outcome with the command %q", at, CommandAsk, CommandAnswer)
			}
		}
		if !oneLine(t.Show.Mark) {
			add("%s.show: mark %q must be one line", at, t.Show.Mark)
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
			engine := ""
			if t.Open.Command == CommandAsk {
				engine = CommandAnswer
			}
			names(where, name, o.Command, o.Flag, engine, o.NoteRequired())
			p.validateRoute(add, where+".route", o.Route, p.rootRoute(name, outcome))
			if !oneLine(o.Done) {
				add("%s: done %q must be one line: a pointer is typed into a session, where a line break or a tab is a key", where, o.Done)
			}
			if o.Note != "" && o.Note != ItemNoteRequired {
				add("%s: note %q is not known (known: %s)", where, o.Note, ItemNoteRequired)
			}
		}
	}
	for _, kind := range slices.Sorted(maps.Keys(p.Legacy)) {
		outcomes, known := legacyOutcomes[kind]
		if !known {
			errs = append(errs, fmt.Errorf("legacy.%s: the kind is %w (known: %s)", kind, ErrNotImplemented, strings.Join(slices.Sorted(maps.Keys(legacyOutcomes)), ", ")))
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
