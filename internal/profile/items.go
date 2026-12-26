package profile

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"unicode"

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
	// ItemArgOptions is the kind of an argument that holds the options of a
	// choice, with a comma between them.
	ItemArgOptions = "options"
	// ItemResponseNone means that the close of an item gives no answer.
	ItemResponseNone = "none"
	// ItemResponseText means that the close of an item gives an answer as text.
	ItemResponseText = "text"
	// ItemResponseChoice means that the human closes an item with one of its
	// options: the outcomes of the type, or what the opener gave as an argument
	// of the kind [ItemArgOptions].
	ItemResponseChoice = "choice"
	// ItemNoteRequired is the note of an outcome that needs a note.
	ItemNoteRequired = "required"
	// ItemHoldOpener means that the opener of an item says if the item holds.
	ItemHoldOpener = "opener"
	// ItemOutcomeWithdraw is the outcome that closes each open item that holds a
	// task, when the task enters a done status.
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
	// Response is [ItemResponseNone], also when empty, [ItemResponseText] or
	// [ItemResponseChoice].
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

// OptionsArg is the name of the argument of the kind [ItemArgOptions], empty
// when the type has none.
func (t *ItemType) OptionsArg() string {
	for _, name := range slices.Sorted(maps.Keys(t.Args)) {
		if t.Args[name].Kind == ItemArgOptions {
			return name
		}
	}
	return ""
}

// ChoiceOutcome is the outcome that closes an item of a type with an argument
// of options: the one outcome that the human can choose and that is not for
// the opener. It is empty when the type has no such argument, or not exactly
// one such outcome.
func (t *ItemType) ChoiceOutcome() string {
	if t.OptionsArg() == "" {
		return ""
	}
	if names := t.humanOutcomes(); len(names) == 1 {
		return names[0]
	}
	return ""
}

// humanOutcomes returns the outcomes that the restrict gives to the human and
// not to the opener.
func (t *ItemType) humanOutcomes() []string {
	var names []string
	for _, name := range slices.Sorted(maps.Keys(t.Outcomes)) {
		r := t.Outcomes[name].Restrict
		if (slices.Contains(r, ActorHuman) || slices.Contains(r, ActorAny)) && !slices.Contains(r, ActorOpener) {
			names = append(names, name)
		}
	}
	return names
}

// Options splits the value of an argument of the kind [ItemArgOptions].
func Options(value string) []string {
	if strings.TrimSpace(value) == "" {
		return nil
	}
	options := strings.Split(value, ",")
	for i := range options {
		options[i] = strings.TrimSpace(options[i])
	}
	return options
}

// OneLine reports whether text, without the space around it, can be typed into
// a session as one prompt: it has no line break and no other control character.
func OneLine(text string) bool {
	text = strings.TrimSpace(text)
	if strings.ContainsFunc(text, unicode.IsControl) {
		return false
	}
	return !slices.ContainsFunc(keys, func(k string) bool { return strings.Contains(text, k) })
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
		if !OneLine(r.Say) {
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

// closeForm says what a command that closes an item with o, an outcome of t,
// takes.
func closeForm(t *ItemType, o ItemOutcome) string {
	switch {
	case o.NoteRequired():
		return "with a required note"
	case t.Response == ItemResponseText:
		return "with an answer"
	}
	return "by number, with an optional note"
}

// validateOptions checks the argument of options of one type.
func (p *Profile) validateOptions(add func(string, ...any), at string, t *ItemType) {
	var args []string
	for _, name := range slices.Sorted(maps.Keys(t.Args)) {
		if t.Args[name].Kind == ItemArgOptions {
			args = append(args, name)
		}
	}
	switch {
	case len(args) == 0:
		return
	case len(args) > 1:
		add("%s.args: a type has at most one argument of the kind %q", at, ItemArgOptions)
	case t.Response != ItemResponseChoice:
		add("%s.args.%s: the kind %q needs response: %s", at, args[0], ItemArgOptions, ItemResponseChoice)
	case !t.Args[args[0]].Required:
		add("%s.args.%s: an argument of the kind %q is required", at, args[0], ItemArgOptions)
	case len(t.humanOutcomes()) != 1:
		add("%s.outcomes: with an argument of the kind %q, exactly one outcome can be the human's and not the opener's, which records the option (found %d)", at, ItemArgOptions, len(t.humanOutcomes()))
	}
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
	// commands gives the first type that names each command, and whether the
	// command opens an item there. A command that closes can be named by more
	// than one type.
	type named struct {
		typ   string
		opens bool
	}
	commands := map[string]named{}
	closers := map[string]bool{}
	// forms gives the first type that closes with each command, and the form
	// of its command.
	type shared struct{ typ, form string }
	forms := map[string]shared{}
	// names checks the command and the flag that the part where of a type names.
	names := func(where, typ, command, flagName string, opens bool) {
		if command != "" {
			other, dup := commands[command]
			again := closers[command+"\x00"+typ] || dup && other.typ == typ
			dup = dup && (opens || other.opens || again)
			switch {
			case slices.Contains(engineCommands, command):
				add("%s.command: %q is a command of the engine", where, command)
			case !transitionNamePattern.MatchString(command):
				add("%s.command: the name %q must match %s", where, command, transitionNamePattern)
			case dup && again:
				add("%s.command: the command %q is named twice by the type %q", where, command, typ)
			case dup:
				add("%s.command: the command %q is named twice, by the types %q and %q", where, command, other.typ, typ)
			default:
				if _, ok := commands[command]; !ok {
					commands[command] = named{typ: typ, opens: opens}
				}
				if !opens {
					closers[command+"\x00"+typ] = true
				}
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
		if slices.Contains(pageKinds, name) {
			add("%s: the dashboard page has a kind of its own with the name %q; use another name", at, name)
		}
		for _, arg := range slices.Sorted(maps.Keys(t.Args)) {
			if !transitionNamePattern.MatchString(arg) {
				add("%s.args.%s: the name must match %s", at, arg, transitionNamePattern)
			}
			if kind := t.Args[arg].Kind; kind != ItemArgText && kind != ItemArgOptions {
				errs = append(errs, fmt.Errorf("%s.args.%s: the kind %q is %w (known: %s, %s)", at, arg, kind, ErrNotImplemented, ItemArgOptions, ItemArgText))
			}
		}
		p.validateOptions(add, at, t)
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
		names(at+".open", name, t.Open.Command, t.Open.Flag, true)
		switch t.Response {
		case "", ItemResponseNone, ItemResponseText, ItemResponseChoice:
		default:
			errs = append(errs, fmt.Errorf("%s: the response %q is %w (known: %s, %s, %s)", at, t.Response, ErrNotImplemented, ItemResponseNone, ItemResponseText, ItemResponseChoice))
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
			if o.Command != "" {
				form := closeForm(t, o)
				if first, ok := forms[o.Command]; !ok {
					forms[o.Command] = shared{typ: name, form: form}
				} else if first.typ != name && first.form != form {
					add("%s.command: types that share a command must take the same form: %q closes an item of the type %q %s, and of the type %q %s",
						where, o.Command, first.typ, first.form, name, form)
				}
			}
			actors(where, o.Restrict)
			roles(where, o.Roles)
			names(where, name, o.Command, o.Flag, false)
			if o.Command != "" && outcome == t.ChoiceOutcome() {
				errs = append(errs, fmt.Errorf("%s.command: a command for the outcome that takes an option is %w", where, ErrNotImplemented))
			}
			p.validateRoute(add, where+".route", o.Route, p.rootRoute(name, outcome))
			if !OneLine(o.Done) {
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
