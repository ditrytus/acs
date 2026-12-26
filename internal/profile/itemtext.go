package profile

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
)

// ItemProseWordLimit is the largest number of words that acs check accepts in
// a when and in a sentence under roles of an item type. The composed prompt
// carries them on every turn.
const ItemProseWordLimit = 40

// OpenUsage is the arguments of the command that opens an item of the type, as
// the short command of a type takes them. withFile adds the flag that reads the
// text from a file.
func (t *ItemType) OpenUsage(withFile bool) string {
	words := []string{"ID"}
	if t.Open.Hold == ItemHoldOpener {
		words = append(words, "[--hold]")
	}
	for _, name := range slices.Sorted(maps.Keys(t.Args)) {
		if name == ItemTextArg {
			continue
		}
		word := "--arg " + name + "=VALUE"
		if !t.Args[name].Required {
			word = "[" + word + "]"
		}
		words = append(words, word)
	}
	if text, ok := t.Args[ItemTextArg]; ok {
		if withFile {
			words = append(words, "[--file F]")
		}
		if text.Required {
			words = append(words, "TEXT")
		} else {
			words = append(words, "[TEXT]")
		}
	}
	return strings.Join(words, " ")
}

// ClosesOne reports whether the short command of the outcome closes one item at
// a time: the outcome needs a note, or the close gives an answer as text.
func (t *ItemType) ClosesOne(outcome string) bool {
	return t.Outcomes[outcome].NoteRequired() || t.Response == ItemResponseText
}

// CloseUsage is the arguments of the short command that closes items of the
// type with outcome. withFile adds the flag that reads the note from a file.
func (t *ItemType) CloseUsage(outcome string, withFile bool) string {
	file := ""
	if withFile {
		file = "[--file F] "
	}
	switch {
	case t.Outcomes[outcome].NoteRequired():
		return "ID SEQ " + file + "NOTE"
	case t.ClosesOne(outcome):
		return "ID SEQ " + file + "[NOTE]"
	}
	return "ID [SEQ...] | ID SEQ " + file + "NOTE"
}

// AnswerUsage is the arguments of `acs answer`, the command of the engine that
// closes a question. withFile adds the flag that reads the text from a file.
func AnswerUsage(withFile bool) string {
	if withFile {
		return "ID [--question N] [--file F] TEXT"
	}
	return "ID [--question N] TEXT"
}

// openLine is the usage line that opens an item of the type name.
func (t *ItemType) openLine(name string) string {
	if t.Open.Command != "" {
		return "acs " + t.Open.Command + " " + t.OpenUsage(false)
	}
	_, args, _ := strings.Cut(t.OpenUsage(false), "ID")
	return "acs item open ID " + name + args
}

// closeLine is the usage line that closes an item of the type with outcome.
func (t *ItemType) closeLine(outcome string) string {
	o := t.Outcomes[outcome]
	if o.Command == CommandAnswer && t.Open.Command == CommandAsk {
		return "acs " + o.Command + " " + AnswerUsage(false)
	}
	if o.Command != "" {
		return "acs " + o.Command + " " + t.CloseUsage(outcome, false)
	}
	note := "[NOTE]"
	if o.NoteRequired() {
		note = "NOTE"
	}
	return "acs item close ID ITEM " + outcome + " " + note
}

// ItemLines is what an actor reads about how to open and close an item of the
// type name: the usage line, the help of each argument, when to open, and each
// outcome with its command and when to choose it. For an agent type it holds
// only what that role may do, with the sentences for that role, and it is empty
// when the role may do nothing with the type. An empty role reads all of it.
func (p *Profile) ItemLines(name, role string) []string {
	t := p.Items[name]
	if t == nil {
		return nil
	}
	var lines []string
	add := func(indent, text string) {
		for line := range strings.SplitSeq(strings.TrimSpace(text), "\n") {
			if line != "" {
				lines = append(lines, indent+line)
			}
		}
	}
	sentences := func(indent string, roles map[string]string) {
		if role != "" {
			add(indent, roles[role])
			return
		}
		for _, r := range slices.Sorted(maps.Keys(roles)) {
			add(indent, "For "+r+": "+roles[r])
		}
	}
	opens := role == "" || p.mayEver(t.Open.Restrict, role, false)
	if opens {
		add("", t.openLine(name))
		for _, arg := range slices.Sorted(maps.Keys(t.Args)) {
			label := arg
			if arg == ItemTextArg {
				label = "TEXT"
			}
			if help := t.Args[arg].Help; help != "" {
				add("  ", label+": "+help)
			}
		}
		add("  ", t.Open.When)
		sentences("  ", t.Open.Roles)
	}
	for _, outcome := range slices.Sorted(maps.Keys(t.Outcomes)) {
		o := t.Outcomes[outcome]
		if role != "" && !p.mayEver(o.Restrict, role, opens) {
			continue
		}
		add("  ", "Close: "+t.closeLine(outcome))
		add("    ", o.When)
		sentences("    ", o.Roles)
	}
	return lines
}

// mayEver reports whether restrict lets the agent type role act on some task.
// opens says that the role may open an item of the type.
func (p *Profile) mayEver(restrict Actors, role string, opens bool) bool {
	return slices.ContainsFunc(restrict, func(r string) bool {
		switch r {
		case ActorAny, role:
			return true
		case ActorOpener:
			return opens
		case ActorOwner:
			return p.ownsStatus(role)
		case ActorProject:
			return p.Agents[role].Scope == ScopeProject
		}
		return false
	})
}

func (p *Profile) ownsStatus(role string) bool {
	for _, w := range p.Workflows {
		for _, s := range w.Statuses {
			if s.Owner == role {
				return true
			}
		}
	}
	return false
}

// ItemsPrompt is the part of the composed prompt of the agent type role about
// the types of items, empty when the role may open and close none.
func (p *Profile) ItemsPrompt(role string) string {
	var b strings.Builder
	for _, name := range slices.Sorted(maps.Keys(p.Items)) {
		lines := p.ItemLines(name, role)
		if len(lines) == 0 {
			continue
		}
		fmt.Fprintf(&b, "\n### %s\n\n```\n%s\n```\n", name, strings.Join(lines, "\n"))
	}
	if b.Len() == 0 {
		return ""
	}
	return "## Items\n\nAn item is open on a task until an outcome closes it.\n" + b.String()
}

// LongItemProse names each when and each sentence under roles of the item types
// that is over [ItemProseWordLimit]. Only acs check refuses them: a profile with
// one still loads, so no command and no hook stops for the length of a sentence.
func (p *Profile) LongItemProse() error {
	var errs []error
	check := func(at, when string, roles map[string]string) {
		long := func(key, text string) {
			if n := len(strings.Fields(text)); n > ItemProseWordLimit {
				errs = append(errs, fmt.Errorf("%s.%s: %d words, the limit is %d words", at, key, n, ItemProseWordLimit))
			}
		}
		long("when", when)
		for _, role := range slices.Sorted(maps.Keys(roles)) {
			long("roles."+role, roles[role])
		}
	}
	for _, name := range slices.Sorted(maps.Keys(p.Items)) {
		t := p.Items[name]
		if t == nil {
			continue
		}
		at := "items." + name
		check(at+".open", t.Open.When, t.Open.Roles)
		for _, outcome := range slices.Sorted(maps.Keys(t.Outcomes)) {
			o := t.Outcomes[outcome]
			check(at+".outcomes."+outcome, o.When, o.Roles)
		}
	}
	return errors.Join(errs...)
}
