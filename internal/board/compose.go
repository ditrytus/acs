package board

import (
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"regexp"
	"slices"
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

// A ComposedPart is one named section of a composed prompt: [Project.compose]
// joins their Text, in order, with a blank line between two that are both
// non-empty, into a [Composed.Text]. [Project.CheckStalePrompt]'s notice
// compares whole prompts by hash; `acs prompt --diff` compares the parts of
// two composed prompts by name instead, so that it can name which one
// changed. Name is "what you are", "harness", "rules" (the coordinator
// only), or "STATUS (WORKFLOW)" for a generated entry, the same text
// [profile.Profile.StatusEntry]'s own heading uses.
type ComposedPart struct {
	Name string `json:"name"`
	Text string `json:"text"`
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

// ComposePromptParts builds the same composed prompt as [Project.ComposePrompt],
// as its own named [ComposedPart]s, for a project session.
func (p *Project) ComposePromptParts(role, status string) ([]ComposedPart, error) {
	refs, err := p.entryRefs(role, status)
	if err != nil {
		return nil, err
	}
	return p.composeParts(role, refs)
}

// compose builds the composed prompt for role, with refs as its generated
// entries: the shared core of [Project.ComposePrompt], which resolves refs
// by name, and [Project.Prompt], which already has the one, workflow-exact
// [profile.StatusRef] of a task.
//
// [profile.Profile.Note] is keyed by status and role, not by workflow, so
// two workflows that share a status name get the same note. compose prints
// it in full under the first of them and points the later ones at it
// instead of repeating it, since the transitions above the note still
// differ and stay per workflow.
func (p *Project) compose(role string, refs []profile.StatusRef) (Composed, error) {
	parts, err := p.composeParts(role, refs)
	if err != nil {
		return Composed{}, err
	}
	return Composed{Role: role, Text: joinParts(parts)}, nil
}

// A composedPrompt is one entry of the prompt cache: the parts that
// [Project.buildParts] built, and the hash of their joined text.
type composedPrompt struct {
	parts []ComposedPart
	hash  string
}

// composeParts returns the named parts of the composed prompt for role, with
// refs as its generated entries: the shared core of [Project.compose] and
// [Project.ComposePromptParts]. The caller owns the returned slice.
func (p *Project) composeParts(role string, refs []profile.StatusRef) ([]ComposedPart, error) {
	c, err := p.composed(role, refs)
	if err != nil {
		return nil, err
	}
	return slices.Clone(c.parts), nil
}

// composed returns the composed prompt for role and refs from the prompt
// cache, and builds it first if the cache does not have it. A command thus
// reads the prose once for each role and set of status entries, however many
// tasks it shows. A process that outlives one command calls
// [Project.ResetPromptCache].
func (p *Project) composed(role string, refs []profile.StatusRef) (composedPrompt, error) {
	key := promptCacheKey(role, refs)
	if c, ok := p.prompts.Load(key); ok {
		return c.(composedPrompt), nil
	}
	parts, err := p.buildParts(role, refs)
	if err != nil {
		return composedPrompt{}, err
	}
	c := composedPrompt{parts: parts, hash: hashText(joinParts(parts))}
	p.prompts.Store(key, c)
	return c, nil
}

// promptCacheKey names the prompt of role for refs in a cache.
func promptCacheKey(role string, refs []profile.StatusRef) string {
	return fmt.Sprintf("%q %q", role, refs)
}

// ResetPromptCache makes the next composition of each prompt read its files
// again. A process that outlives one command calls it at the start of each
// unit of work, because a prose file can change while the process runs.
func (p *Project) ResetPromptCache() { p.prompts.Clear() }

// buildParts builds the parts that [Project.composeParts] returns from the
// profile's files. Every placeholder is filled in before buildParts returns,
// so a caller never sees one, whether it reads the parts individually or
// joined by [joinParts].
func (p *Project) buildParts(role string, refs []profile.StatusRef) ([]ComposedPart, error) {
	if p.onCompose != nil {
		p.onCompose(role)
	}
	kind, err := p.Profile.AgentKind(role)
	if err != nil {
		return nil, err
	}

	whatYouAre, err := p.Profile.AgentProse(role)
	if err != nil {
		return nil, err
	}

	h, err := harness.Get(p.Profile.AgentHarnessName(role))
	if err != nil {
		return nil, err
	}
	harnessSection, err := h.PromptSection(kind, p.Profile.Agents[role].KeepsWindowQuestions())
	if err != nil {
		return nil, err
	}

	var parts []ComposedPart
	addPart := func(name, text string) {
		if text == "" {
			return
		}
		parts = append(parts, ComposedPart{Name: name, Text: text})
	}
	addPart("what you are", whatYouAre)
	addPart("harness", harnessSection)

	if kind == promptkind.Coordinator {
		rules, err := profile.RootRules()
		if err != nil {
			return nil, err
		}
		addPart("rules", rules)
	}

	noteShownAt := map[string]string{}
	type shownEntry struct {
		part      int
		body      string
		workflows []string
	}
	shownEntries := map[string][]*shownEntry{}
	for _, ref := range refs {
		entry, err := p.Profile.StatusEntry(ref.Workflow, ref.Status)
		if err != nil {
			return nil, err
		}
		note, ok, err := p.Profile.Note(ref.Workflow, ref.Status, role)
		if err != nil {
			return nil, err
		}
		_, body, _ := strings.Cut(entry, "\n")
		body = strings.TrimRight(body, "\n") + "\n\n" + note

		merged := false
		for _, s := range shownEntries[ref.Status] {
			if s.body != body {
				continue
			}
			s.workflows = append(s.workflows, ref.Workflow)
			label := fmt.Sprintf("%s (%s)", ref.Status, strings.Join(s.workflows, ", "))
			parts[s.part].Name = label
			_, rest, _ := strings.Cut(parts[s.part].Text, "\n")
			parts[s.part].Text = "### " + label + "\n" + rest
			merged = true
			break
		}
		if merged {
			continue
		}

		if ok {
			if first, dup := noteShownAt[ref.Status]; dup {
				note = fmt.Sprintf("Note: as for %s (%s) above.", ref.Status, first)
			} else {
				noteShownAt[ref.Status] = ref.Workflow
			}
			entry = strings.TrimRight(entry, "\n") + "\n\n" + note
		}
		shownEntries[ref.Status] = append(shownEntries[ref.Status], &shownEntry{
			part: len(parts), body: body, workflows: []string{ref.Workflow},
		})
		addPart(fmt.Sprintf("%s (%s)", ref.Status, ref.Workflow), entry)
	}

	facts := p.promptFacts()
	for i := range parts {
		text, err := fillPlaceholders(parts[i].Text, facts)
		if err != nil {
			return nil, p.explainSetting(err)
		}
		parts[i].Text = text
	}
	return parts, nil
}

// joinParts returns parts' Text, in order, as one composed prompt: a blank
// line between two parts that are both there, nothing for an empty one.
func joinParts(parts []ComposedPart) string {
	var b strings.Builder
	for _, pt := range parts {
		writeSection(&b, pt.Text)
	}
	return b.String()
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
// shows every one of them, in the order of the workflow names.
func (p *Project) entryRefs(role, status string) ([]profile.StatusRef, error) {
	if status == "" {
		return p.Profile.RoleStatuses(role)
	}
	var out []profile.StatusRef
	for _, wname := range slices.Sorted(maps.Keys(p.Profile.Workflows)) {
		w := p.Profile.Workflows[wname]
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
	facts := map[string]string{
		"project.name":   p.Config.Name,
		"project.prefix": p.Config.Prefix,
		"project.root":   p.Root,
	}
	for n, v := range p.Config.Settings {
		facts["setting."+n] = v
	}
	return facts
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
		return "", &UnknownPlaceholderError{Key: unknown}
	}
	return out, nil
}

// An UnknownPlaceholderError reports a {{ key }} placeholder that the
// facts of a prompt do not have.
type UnknownPlaceholderError struct {
	// Key is the name inside the braces, for example "setting.review_team".
	Key string
}

// Error describes e in one line.
func (e *UnknownPlaceholderError) Error() string {
	return fmt.Sprintf("prompt: unknown placeholder {{%s}}", e.Key)
}

// explainSetting adds to a compose error about an unfilled
// {{setting.NAME}} placeholder the prose files that name it. Any other
// error returns unchanged.
func (p *Project) explainSetting(err error) error {
	var unknown *UnknownPlaceholderError
	if !errors.As(err, &unknown) {
		return err
	}
	name, ok := strings.CutPrefix(unknown.Key, "setting.")
	if !ok {
		return err
	}
	files := p.Profile.ProseFilesNaming(placeholderPattern, unknown.Key)
	where := "a prose file"
	if len(files) > 0 {
		where = strings.Join(files, ", ")
	}
	return fmt.Errorf("prompt: %s names setting %s, and %s supplies no value for it", where, name, filepath.Join(p.Root, ConfigFile))
}
