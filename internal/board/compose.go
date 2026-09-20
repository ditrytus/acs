package board

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/ditrytus/acs/internal/harness"
	"github.com/ditrytus/acs/internal/profile"
	"github.com/ditrytus/acs/internal/promptkind"
)

// A Composed prompt is the full prose ACS builds for one role, from four
// kinds of text, root to leaf: what the agent is
// ([profile.Profile.AgentProse]), the harness section
// ([harness.Harness.PromptSection]), the three ownership rules (the
// coordinator only, [profile.RootRules]), and one generated entry per
// status the role's prompt covers ([profile.Profile.RoleStatuses],
// [profile.Profile.StatusEntry]), each carrying its own (status, role)
// note ([profile.Profile.Note]).
type Composed struct {
	Role string
	Text string
}

// ComposePrompt builds the composed prompt for role: an agent type name,
// or [profile.ActorCoordinator]. With status empty, it covers every status
// [profile.Profile.RoleStatuses] gives role. With status set, it covers
// every (workflow, status) pair named status instead, as a preview: a
// status a task-scope role's own type does not own can be looked at this
// way too.
//
// The output is deterministic. A placeholder in the prose that
// [Project.promptFacts] does not know is an error that names it.
func (p *Project) ComposePrompt(role, status string) (Composed, error) {
	refs, err := p.entryRefs(role, status)
	if err != nil {
		return Composed{}, err
	}
	return p.compose(role, refs)
}

// compose builds the composed prompt for role, with refs as its generated
// entries: the shared core of [Project.ComposePrompt], which resolves refs
// by name, and [Project.Prompt], which already has the one, workflow-exact
// [profile.StatusRef] of a task.
func (p *Project) compose(role string, refs []profile.StatusRef) (Composed, error) {
	kind, err := p.Profile.AgentKind(role)
	if err != nil {
		return Composed{}, err
	}

	whatYouAre, err := p.Profile.AgentProse(role)
	if err != nil {
		return Composed{}, err
	}

	h, err := harness.Get(p.Profile.AgentHarnessName(role))
	if err != nil {
		return Composed{}, err
	}
	harnessSection, err := h.PromptSection(kind)
	if err != nil {
		return Composed{}, err
	}

	var b strings.Builder
	writeSection(&b, whatYouAre)
	writeSection(&b, harnessSection)

	if kind == promptkind.Coordinator {
		rules, err := profile.RootRules()
		if err != nil {
			return Composed{}, err
		}
		writeSection(&b, rules)
	}

	for _, ref := range refs {
		entry, err := p.Profile.StatusEntry(ref.Workflow, ref.Status)
		if err != nil {
			return Composed{}, err
		}
		note, ok, err := p.Profile.Note(ref.Workflow, ref.Status, role)
		if err != nil {
			return Composed{}, err
		}
		if ok {
			entry = strings.TrimRight(entry, "\n") + "\n\n" + note
		}
		writeSection(&b, entry)
	}

	text, err := fillPlaceholders(b.String(), p.promptFacts())
	if err != nil {
		return Composed{}, err
	}
	return Composed{Role: role, Text: text}, nil
}

// writeSection appends text to b as one more section: a blank line before
// it, unless b is still empty, and its own content with a single trailing
// newline. An empty text writes nothing.
func writeSection(b *strings.Builder, text string) {
	if text == "" {
		return
	}
	if b.Len() > 0 {
		b.WriteString("\n")
	}
	b.WriteString(strings.TrimRight(text, "\n"))
	b.WriteString("\n")
}

// entryRefs resolves the (workflow, status) pairs [Project.ComposePrompt]
// covers for role: [profile.Profile.RoleStatuses] with status empty, or
// every workflow's own status named status otherwise — status can name
// more than one workflow's own status of the same name, and a preview
// shows every one of them.
func (p *Project) entryRefs(role, status string) ([]profile.StatusRef, error) {
	if status == "" {
		return p.Profile.RoleStatuses(role)
	}
	var out []profile.StatusRef
	for wname, w := range p.Profile.Workflows {
		if w == nil {
			continue
		}
		if _, ok := w.Statuses[status]; ok {
			out = append(out, profile.StatusRef{Workflow: wname, Status: status})
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("status %q does not exist in any workflow", status)
	}
	return out, nil
}

// promptFacts returns the project facts a composed prompt's placeholders
// can name.
func (p *Project) promptFacts() map[string]string {
	return map[string]string{
		"project.name":   p.Config.Name,
		"project.prefix": p.Config.Prefix,
		"project.root":   p.Root,
	}
}

// placeholderPattern matches a {{ name }} placeholder: letters, digits,
// underscore and a dot, so that "project.name" is one token.
var placeholderPattern = regexp.MustCompile(`\{\{\s*([a-zA-Z0-9_.]+)\s*\}\}`)

// fillPlaceholders substitutes each {{ name }} placeholder in text with
// facts[name]. A placeholder that names a key facts does not have is an
// error, so that a composed prompt never reaches a session with a token in
// it that nothing has filled in.
func fillPlaceholders(text string, facts map[string]string) (string, error) {
	var unknown string
	out := placeholderPattern.ReplaceAllStringFunc(text, func(m string) string {
		key := placeholderPattern.FindStringSubmatch(m)[1]
		if v, ok := facts[key]; ok {
			return v
		}
		if unknown == "" {
			unknown = key
		}
		return m
	})
	if unknown != "" {
		return "", fmt.Errorf("prompt: unknown placeholder {{%s}}", unknown)
	}
	return out, nil
}
