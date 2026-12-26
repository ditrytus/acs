package profile

import (
	"fmt"
	"maps"
	"slices"
	"strings"
)

// ItemProseWordLimit is the largest number of words of a when and of a
// sentence under roles of an item type. The composed prompt carries them on
// every turn.
const ItemProseWordLimit = 40

// argText is the argument that the commands of a type take as their TEXT.
const argText = "text"

// OpenUsage is the arguments of the command that opens an item of the type, as
// the short command of a type takes them. withFile adds the flag that reads the
// text from a file.
func (t *ItemType) OpenUsage(withFile bool) string {
	words := []string{"ID"}
	if t.Open.Hold == ItemHoldOpener {
		words = append(words, "[--hold]")
	}
	for _, name := range slices.Sorted(maps.Keys(t.Args)) {
		if name == argText {
			continue
		}
		word := "--arg " + name + "=VALUE"
		if !t.Args[name].Required {
			word = "[" + word + "]"
		}
		words = append(words, word)
	}
	if text, ok := t.Args[argText]; ok {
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

// TakesOne reports whether the short command of the outcome closes one item at
// a time: the outcome needs a note, or the close gives an answer as text.
func (t *ItemType) TakesOne(outcome string) bool {
	return t.Outcomes[outcome].NoteRequired() || t.Response == ItemResponseText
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
	note := "[NOTE]"
	if o.NoteRequired() {
		note = "NOTE"
	}
	switch {
	case o.Command == "":
		return "acs item close ID SEQ " + outcome + " " + note
	case t.TakesOne(outcome):
		return "acs " + o.Command + " ID SEQ " + note
	}
	return "acs " + o.Command + " ID [SEQ...]"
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
			if arg == argText {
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

// validateItemProse checks the length of the text that the prompt carries for
// the key at of an item type.
func validateItemProse(at, when string, roles map[string]string) []error {
	var errs []error
	check := func(key, text string) {
		if n := len(strings.Fields(text)); n > ItemProseWordLimit {
			errs = append(errs, fmt.Errorf("%s.%s: %d words, the limit is %d words", at, key, n, ItemProseWordLimit))
		}
	}
	check("when", when)
	for _, role := range slices.Sorted(maps.Keys(roles)) {
		check("roles."+role, roles[role])
	}
	return errs
}
