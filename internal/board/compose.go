package board

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"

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
// Each text is a template (see [Project.render]) over no task. The output is
// deterministic. A text that does not parse or does not execute is a
// [TemplateError].
func (p *Project) ComposePrompt(role, status string) (Composed, error) {
	return p.ComposeTaskPrompt(role, status, nil)
}

// ComposeTaskPrompt is [Project.ComposePrompt] with the templates over the
// facts of task t. A nil t is no task.
func (p *Project) ComposeTaskPrompt(role, status string, t *Task) (Composed, error) {
	refs, err := p.entryRefs(role, status)
	if err != nil {
		return Composed{}, err
	}
	return p.compose(role, refs, t)
}

// ComposePromptParts builds the same composed prompt as [Project.ComposePrompt],
// as its own named [ComposedPart]s, for a project session.
func (p *Project) ComposePromptParts(role, status string) ([]ComposedPart, error) {
	refs, err := p.entryRefs(role, status)
	if err != nil {
		return nil, err
	}
	return p.composeParts(role, refs, nil)
}

// compose builds the composed prompt for role, with refs as its generated
// entries and t as its task: the shared core of [Project.ComposePrompt], which resolves refs
// by name, and [Project.Prompt], which already has the one, workflow-exact
// [profile.StatusRef] of a task.
//
// [profile.Profile.Note] is keyed by status and role, not by workflow, so
// two workflows that share a status name get the same note. compose prints
// it in full under the first of them and points the later ones at it
// instead of repeating it, since the transitions above the note still
// differ and stay per workflow.
func (p *Project) compose(role string, refs []profile.StatusRef, t *Task) (Composed, error) {
	parts, err := p.composeParts(role, refs, t)
	if err != nil {
		return Composed{}, err
	}
	return Composed{Role: role, Text: joinParts(parts)}, nil
}

// A composedPrompt is one entry of the prompt cache: the parts that
// [Project.buildParts] built, the hash of their joined text, and the facts of
// the task that the templates read.
type composedPrompt struct {
	parts []ComposedPart
	hash  string
	reads factReads
}

// A promptCache keeps composed prompts. One key holds one composition for
// each set of values of the facts that its templates read, so that two tasks
// that give a template the same values share one composition. The zero value
// is ready to use, and it is safe for concurrent use.
type promptCache struct {
	mu      sync.Mutex
	entries map[string][]composedPrompt
}

// get returns the composition of key whose facts have the values that facts
// gives.
func (c *promptCache) get(key string, facts taskFacts) (composedPrompt, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, e := range c.entries[key] {
		if facts.match(e.reads) {
			return e, true
		}
	}
	return composedPrompt{}, false
}

func (c *promptCache) put(key string, e composedPrompt) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.entries == nil {
		c.entries = map[string][]composedPrompt{}
	}
	c.entries[key] = append(c.entries[key], e)
}

func (c *promptCache) clear() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.entries = nil
}

// composeParts returns the named parts of the composed prompt for role, with
// refs as its generated entries and t as its task: the shared core of
// [Project.compose] and [Project.ComposePromptParts]. The caller owns the
// returned slice.
func (p *Project) composeParts(role string, refs []profile.StatusRef, t *Task) ([]ComposedPart, error) {
	c, err := p.composed(role, refs, t)
	if err != nil {
		return nil, err
	}
	return slices.Clone(c.parts), nil
}

// composed returns the composed prompt for role, refs and t from the prompt
// cache, and builds it first if the cache does not have it. A command thus
// reads the prose once for each role, set of status entries and set of fact
// values, however many tasks it shows. A process that outlives one command
// calls [Project.ResetPromptCache].
func (p *Project) composed(role string, refs []profile.StatusRef, t *Task) (composedPrompt, error) {
	key := promptCacheKey(role, refs)
	facts := taskFacts{p, t}
	if c, ok := p.prompts.get(key, facts); ok {
		return c, nil
	}
	parts, reads, err := p.buildParts(role, refs, facts)
	if err != nil {
		return composedPrompt{}, err
	}
	c := composedPrompt{parts: parts, hash: hashText(joinParts(parts)), reads: reads}
	p.prompts.put(key, c)
	return c, nil
}

// promptCacheKey names the prompt of role for refs in a cache.
func promptCacheKey(role string, refs []profile.StatusRef) string {
	return fmt.Sprintf("%q %q", role, refs)
}

// ResetPromptCache makes the next composition of each prompt read its files
// again. A process that outlives one command calls it at the start of each
// unit of work, because a prose file can change while the process runs.
func (p *Project) ResetPromptCache() { p.prompts.clear() }

// buildParts builds the parts that [Project.composeParts] returns from the
// profile's files, and the facts that its templates read. Each text is
// rendered on its own, so that an error names the file and the line.
func (p *Project) buildParts(role string, refs []profile.StatusRef, facts taskFacts) ([]ComposedPart, factReads, error) {
	if p.onCompose != nil {
		p.onCompose(role)
	}
	kind, err := p.Profile.AgentKind(role)
	if err != nil {
		return nil, nil, err
	}

	reads := factReads{}
	render := p.renderer(facts, reads)

	whatYouAre, err := p.Profile.AgentProseWith(role, render)
	if err != nil {
		return nil, nil, p.explainSetting(err)
	}

	h, err := harness.Get(p.Profile.AgentHarnessName(role))
	if err != nil {
		return nil, nil, err
	}
	harnessSection, err := h.PromptSection(kind, p.Profile.Agents[role].KeepsWindowQuestions())
	if err != nil {
		return nil, nil, err
	}

	var parts []ComposedPart
	addPart := func(name, text string) {
		if text == "" {
			return
		}
		parts = append(parts, ComposedPart{Name: name, Text: text})
	}
	if harnessSection, err = render("the harness section", 0, harnessSection); err != nil {
		return nil, nil, p.explainSetting(err)
	}
	addPart("what you are", whatYouAre)
	addPart("harness", harnessSection)

	if kind == promptkind.Coordinator {
		rules, err := profile.RootRules()
		if err != nil {
			return nil, nil, err
		}
		if rules, err = render("the root rules", 0, rules); err != nil {
			return nil, nil, p.explainSetting(err)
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
			return nil, nil, err
		}
		if entry, err = render(fmt.Sprintf("the entry of %s (%s)", ref.Status, ref.Workflow), 0, entry); err != nil {
			return nil, nil, p.explainSetting(err)
		}
		note, ok, err := p.Profile.NoteWith(ref.Workflow, ref.Status, role, render)
		if err != nil {
			return nil, nil, p.explainSetting(err)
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

	return parts, reads, nil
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
