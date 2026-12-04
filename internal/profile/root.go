package profile

import (
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/ditrytus/acs/internal/frontmatter"
	"github.com/ditrytus/acs/internal/promptkind"
)

// embeddedRootFS embeds the built-in root profile: root.yaml, the prose of
// the coordinator and of the architect, the generic base prose for a task-scope and a
// project-scope agent type, and the root rules. See
// [builtinRootLevel].
//
//go:embed root
var embeddedRootFS embed.FS

// rootFS is where [ReadProse], [ProseExists] and [builtinRootLevel] read
// the built-in root profile's own files from: [embeddedRootFS] by default,
// swappable with [SetRootFS]. A composed prompt's own [Project.CheckStalePrompt]
// notice, in internal/board, needs a way to simulate what a binary upgrade
// that changes the embedded root would look like to a session that
// composed its prompt before the upgrade, without a second copy of the
// root embedded in this repository just for that.
var rootFS fs.FS = embeddedRootFS

// SetRootFS replaces the built-in root profile's own filesystem: every
// call this package makes to read it, from then on, reads fsys instead of
// the one the binary actually embeds. It returns a restore func that puts
// the previous one back; a caller that leaves it unrestored changes every
// later composed prompt in the same process, so a test defers it, or calls
// it through t.Cleanup.
func SetRootFS(fsys fs.FS) (restore func()) {
	prev := rootFS
	rootFS = fsys
	return func() { rootFS = prev }
}

// builtinDir marks a resolved path as coming from [rootFS] rather than the
// filesystem: [ReadProse] and [ProseExists] read from rootFS when a path
// has this prefix. It is not a real directory; nothing outside this
// package ever passes it to an os call, so it need not look like a path a
// real project could have. See [isBuiltinPath] and [builtinRel].
const builtinDir = "\x00acs-builtin-root"

// rootChainPath is the synthetic path of the root's own chainLevel: its
// directory, by [profileDir], is [builtinDir], but the path itself is a
// short, readable name, because it is what [Profile.Chain] and `acs
// profile show --origin` print for it.
const rootChainPath = "builtin"

// isBuiltinPath reports whether path was resolved against [builtinDir],
// and so names a file inside [rootFS] rather than on disk.
func isBuiltinPath(path string) bool {
	return path == builtinDir || strings.HasPrefix(path, builtinDir+string(filepath.Separator))
}

// builtinRel returns path, resolved against [builtinDir], as a path inside
// rootFS: rootFS's own top-level directory is "root", because
// [rootFS]'s embed directive embeds the root directory by name.
func builtinRel(path string) string {
	rel := strings.TrimPrefix(path, builtinDir+string(filepath.Separator))
	return "root/" + filepath.ToSlash(rel)
}

// ReadProse reads the file at path — a prompt, an activity, or a note,
// resolved against a chain level's own directory by a function such as
// [Profile.AgentPromptPath] or [resolveInDir] — from [rootFS] if path was
// resolved against [builtinDir], or from disk otherwise, with its own
// leading frontmatter block removed (see [frontmatter.Strip]). Every prose
// file is also a wiki page, or an Agent Skill's own SKILL.md, and neither
// format's frontmatter belongs in a composed prompt.
func ReadProse(path string) (string, error) {
	text, _, err := ReadProseAt(path)
	return text, err
}

// ReadProseAt is [ReadProse] with skipped, the number of lines that the
// frontmatter takes from the head of the file: line N of text is line
// N+skipped of the file.
func ReadProseAt(path string) (text string, skipped int, err error) {
	var data []byte
	if isBuiltinPath(path) {
		data, err = fs.ReadFile(rootFS, builtinRel(path))
	} else {
		data, err = os.ReadFile(path)
	}
	if err != nil {
		return "", 0, err
	}
	text, err = frontmatter.Strip(string(data))
	if err != nil {
		return "", 0, fmt.Errorf("%s: %w", displayPath(path), err)
	}
	return text, strings.Count(string(data), "\n") - strings.Count(text, "\n"), nil
}

// A Renderer turns the text of one prose file into the text that a prompt
// takes. skipped is the number of lines of the file ahead of text.
type Renderer func(file string, skipped int, text string) (string, error)

// renderFile reads the prose file at path, refuses an unfilled marker, and
// renders the text with render.
func renderFile(path string, render Renderer) (string, error) {
	text, skipped, err := ReadProseAt(path)
	if err != nil {
		return "", err
	}
	if err := checkFilled(path, text); err != nil {
		return "", err
	}
	return render(displayPath(path), skipped, text)
}

// displayPath returns path in a form fit for an error message a human
// reads: [rootChainPath] in place of [builtinDir] for a builtin path
// (the same name [Profile.Chain] gives it), or path unchanged otherwise.
func displayPath(path string) string {
	if isBuiltinPath(path) {
		return rootChainPath + strings.TrimPrefix(path, builtinDir)
	}
	return path
}

// ProseExists reports whether the file at path — resolved the same way
// [ReadProse] resolves one — is there.
func ProseExists(path string) bool {
	if isBuiltinPath(path) {
		_, err := fs.Stat(rootFS, builtinRel(path))
		return err == nil
	}
	_, err := os.Stat(path)
	return err == nil
}

// builtinRootLevel returns the built-in root's own chainLevel: its
// document, and [rootChainPath] as its path, so that [profileDir] resolves
// its own entries' paths to [builtinDir]. Every call to [parse] prepends
// it to the chain it climbs from data, so that the root is the implicit
// parent of every profile that names no [Profile.Extends] of its own. It
// reads [rootFS] fresh every call, not cached: root.yaml is small, and a
// cache would have to know when [SetRootFS] changed the answer.
func builtinRootLevel() (chainLevel, error) {
	data, err := fs.ReadFile(rootFS, "root/root.yaml")
	if err != nil {
		return chainLevel{}, err
	}
	node, err := unmarshalRoot(data)
	if err != nil {
		return chainLevel{}, err
	}
	expandAliases(node)
	return chainLevel{path: rootChainPath, node: node}, nil
}

// RootRules returns the root's rules: the sentence on ending processes and
// the three ownership rules, the root's own prose for part (3) of a composed
// prompt, from [rootFS]'s rules.md. It
// applies only to the coordinator; see [Profile.AgentKind].
func RootRules() (string, error) {
	return ReadProse(resolveInDir(builtinDir, "rules.md"))
}

// rootKindBase returns the root's generic "what you are" base for kind: a
// task-scope or a project-scope agent type. The coordinator has none of
// its own, because it is a kind of one: its base is its own agents/
// prose, the same mechanism as any other agent type, starting from the
// root level. See [Profile.AgentProse].
func rootKindBase(kind promptkind.Kind) (string, error) {
	var rel string
	switch kind {
	case promptkind.TaskAgent:
		rel = "base/task-agent.md"
	case promptkind.ProjectAgent:
		rel = "base/project-agent.md"
	default:
		return "", fmt.Errorf("no root base prose for kind %q", kind)
	}
	return ReadProse(resolveInDir(builtinDir, rel))
}

// AgentKind returns the kind of role that the agent type name is, for a
// composed prompt: [promptkind.Coordinator] for
// [ActorCoordinator], [promptkind.ProjectAgent] for a different
// project-scope agent type, or [promptkind.TaskAgent] otherwise.
func (p *Profile) AgentKind(name string) (promptkind.Kind, error) {
	a, ok := p.Agents[name]
	if !ok {
		return "", fmt.Errorf("%q is not an agent type (known: %s)", name, strings.Join(p.AgentNames(), ", "))
	}
	if name == ActorCoordinator {
		return promptkind.Coordinator, nil
	}
	if a.IsProjectScope() {
		return promptkind.ProjectAgent, nil
	}
	return promptkind.TaskAgent, nil
}

// agentLevelRef is one chain level's own contribution to an agent type's
// "what you are" prose: the directory to resolve it against, and that
// level's own raw prompt: and prompt_mode: values (empty if it set
// neither).
type agentLevelRef struct {
	dir    string
	prompt string
	mode   string
}

// agentLevelRefs returns, root to leaf, the chain levels whose own
// document declares the agent type name, each with its own directory and
// its own raw prompt: and prompt_mode: values.
func (p *Profile) agentLevelRefs(name string) []agentLevelRef {
	var out []agentLevelRef
	for _, lvl := range p.levels {
		agents := mappingValue(lvl.node, "agents")
		av := mappingValue(agents, name)
		if av == nil || av.Kind != yaml.MappingNode {
			continue
		}
		out = append(out, agentLevelRef{
			dir:    profileDir(lvl.path),
			prompt: stringValue(av, "prompt"),
			mode:   stringValue(av, "prompt_mode"),
		})
	}
	return out
}

// rootNamedProse returns the text of the root's agents/name.md file, or "" if
// the root has no such file.
func rootNamedProse(name string) (string, error) {
	path := resolveInDir(builtinDir, filepath.Join("agents", name+".md"))
	if !ProseExists(path) {
		return "", nil
	}
	return ReadProse(path)
}

// AgentProse returns the composed "what you are" text for the agent type
// name. The parts, in sequence:
//  1. The root's base prose for the kind of the type. The coordinator has none.
//  2. The root's agents/name.md file, if there is one and root.yaml does not
//     declare name.
//  3. The prose file of each chain level that declares name, root to leaf.
//     The root is one of these levels for a type that root.yaml declares.
//
// A level whose agent entry sets prompt_mode: replace removes all the parts
// before its own file. render renders each file, and a file that renders to
// blank text takes no place in the result.
//
// Every level's own file is optional, and silently skipped if it is not
// there, except: a level whose own entry sets an explicit prompt: path,
// which is a deliberate claim that the file is there; and the last level
// that declares name, the one [Profile.AgentPromptPath] resolves, whose
// file must exist, the same rule [Profile.ActivityPath]'s sibling, d05,
// gives the agent prose today.
func (p *Profile) AgentProse(name string, render Renderer) (string, error) {
	kind, err := p.AgentKind(name)
	if err != nil {
		return "", err
	}
	var parts []string
	add := func(text string) {
		if strings.TrimSpace(text) != "" {
			parts = append(parts, text)
		}
	}
	if kind != promptkind.Coordinator {
		base, err := rootKindBase(kind)
		if err != nil {
			return "", err
		}
		if base, err = render("the base prose of "+string(kind), 0, base); err != nil {
			return "", err
		}
		add(base)
	}

	levels := p.agentLevelRefs(name)
	// A root level that declares name supplies the root's file in the loop.
	if len(levels) == 0 || levels[0].dir != builtinDir {
		named, err := rootNamedProse(name)
		if err != nil {
			return "", err
		}
		if named != "" {
			if named, err = render(filepath.Join(rootChainPath, "agents", name+".md"), 0, named); err != nil {
				return "", err
			}
		}
		add(named)
	}
	for i, lvl := range levels {
		last := i == len(levels)-1
		ref := lvl.prompt
		explicit := ref != ""
		if ref == "" {
			ref = filepath.Join("agents", name+".md")
		}
		path := resolveInDir(lvl.dir, ref)
		text, err := renderFile(path, render)
		switch {
		case err == nil:
		case !last && !explicit && errors.Is(err, os.ErrNotExist):
			continue
		case errors.Is(err, os.ErrNotExist):
			return "", fmt.Errorf("agent prose for %s: %w", name, err)
		default:
			return "", err
		}
		if lvl.mode == PromptModeReplace {
			parts = nil
		}
		add(text)
	}
	return strings.Join(parts, "\n\n"), nil
}

// A StatusRef names one status of one workflow, for [Profile.RoleStatuses].
type StatusRef struct {
	Workflow string
	Status   string
}

// RoleStatuses returns the statuses whose generated entry a role's
// composed prompt covers: every status of every workflow for the
// coordinator or a different project-scope agent type, which work on the
// whole project; only the statuses that name's own agent type owns, plus
// each workflow's interrupt statuses, for a task-scope agent type. The
// order is deterministic: workflow names sorted, then each workflow's own
// [Workflow.generatedStatusOrder].
func (p *Profile) RoleStatuses(name string) ([]StatusRef, error) {
	kind, err := p.AgentKind(name)
	if err != nil {
		return nil, err
	}
	wnames := make([]string, 0, len(p.Workflows))
	for w := range p.Workflows {
		wnames = append(wnames, w)
	}
	sort.Strings(wnames)

	var out []StatusRef
	for _, wname := range wnames {
		w := p.Workflows[wname]
		if w == nil {
			continue
		}
		for _, sname := range w.generatedStatusOrder() {
			s := w.Statuses[sname]
			if kind == promptkind.TaskAgent && s.Owner != name && s.Interrupt == "" {
				continue
			}
			out = append(out, StatusRef{Workflow: wname, Status: sname})
		}
	}
	return out, nil
}

// statusOrder returns w's status names in the order [Profile.readStatusOrder]
// recorded, or sorted order if w carries none (a workflow built directly in
// Go, not decoded from YAML). It is the order `acs profile show` and the
// board use; [Workflow.generatedStatusOrder] is the one a composed prompt
// uses instead.
func (w *Workflow) statusOrder() []string {
	if len(w.Order) > 0 {
		return w.Order
	}
	names := make([]string, 0, len(w.Statuses))
	for n := range w.Statuses {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

// isDeferred reports whether name is an interrupt or a final status of w:
// [Workflow.generatedStatusOrder] always places these last, since neither
// is a step of the task's own path through the workflow.
func (w *Workflow) isDeferred(name string) bool {
	s := w.Statuses[name]
	return s.Final || s.Interrupt != ""
}

// generatedStatusOrder returns w's status names in the order
// [Profile.RoleStatuses] gives a composed prompt's generated entries: a
// walk from w.Initial, along its transitions, so a status a child profile
// inserts between two of its parent's own lands there too, rather than
// after every status the merge happened to append last (see [mergeNode]:
// a merged map keeps the parent's keys first, a child's own new keys
// after them, and that order otherwise would leak into the prompt). An
// interrupt or a final status always comes last, because the walk does
// not step through either. [Workflow.statusOrder] — the profile's own
// declared order — breaks a tie: it orders whatever the walk does not
// reach on its own, and the deferred statuses among themselves.
//
// It leaves w.Order untouched: `acs profile show` and the board keep
// reading statuses in the profile's own declared order.
func (w *Workflow) generatedStatusOrder() []string {
	declared := w.statusOrder()

	visited := map[string]bool{}
	var normal []string
	if _, ok := w.Statuses[w.Initial]; ok && !w.isDeferred(w.Initial) {
		queue := []string{w.Initial}
		visited[w.Initial] = true
		for len(queue) > 0 {
			cur := queue[0]
			queue = queue[1:]
			normal = append(normal, cur)
			for _, t := range w.From(cur) {
				if visited[t.To] || w.isDeferred(t.To) {
					continue
				}
				visited[t.To] = true
				queue = append(queue, t.To)
			}
		}
	}

	var tail []string
	for _, name := range declared {
		switch {
		case w.isDeferred(name):
			tail = append(tail, name)
		case !visited[name]:
			normal = append(normal, name)
		}
	}
	return append(normal, tail...)
}

// StatusEntry returns the generated text for one status of one workflow:
// its owner, the owning agent type's limit and the named limits that hold the
// status, then every transition from
// it — its name, its target, who may do it, its validators and its
// actions in words, and whether it starts or finds a session — regardless
// of which role reads the entry, so that every transition of a merged
// profile shows up somewhere in the coordinator's own composed prompt,
// which covers every status.
func (p *Profile) StatusEntry(wname, sname string) (string, error) {
	w, ok := p.Workflows[wname]
	if !ok || w == nil {
		return "", fmt.Errorf("workflow %q does not exist", wname)
	}
	st, ok := w.Statuses[sname]
	if !ok {
		return "", fmt.Errorf("status %q does not exist in workflow %q", sname, wname)
	}

	var b strings.Builder
	fmt.Fprintf(&b, "### %s (%s)\n", sname, wname)
	switch {
	case st.Interrupt == "decision":
		b.WriteString("This is the decision interrupt. A task returns from it on its own, or with `acs answer`. When your question asks the human to move the task, say that they answer first, which returns the task, and then move it.\n")
	case st.Interrupt != "":
		fmt.Fprintf(&b, "This is the %s interrupt. A task returns from it on its own, or with `acs answer`.\n", st.Interrupt)
	case st.Final:
		b.WriteString("This is a final status. Nothing moves from it.\n")
	case st.Owner == "":
		b.WriteString("This status has no owner.\n")
	default:
		fmt.Fprintf(&b, "Owner: %s.%s%s\n", st.Owner, p.limitNote(st.Owner), p.namedLimitNotes(wname, sname))
	}

	trs := w.From(sname)
	if len(trs) == 0 {
		b.WriteString("No transition leaves this status.\n")
		return b.String(), nil
	}
	for _, t := range trs {
		b.WriteString("- ")
		b.WriteString(describeTransition(t, t.To, w.Statuses[t.To]))
		b.WriteString("\n")
	}
	return b.String(), nil
}

// limitNote returns ", <owner>'s limit: N at a time." for the agent type
// owner if it declares a [Agent.Limit], or "" if it does not.
func (p *Profile) limitNote(owner string) string {
	a, ok := p.Agents[owner]
	if !ok || a.Limit == nil {
		return ""
	}
	return fmt.Sprintf(" %s's limit: %d at a time.", owner, *a.Limit)
}

// namedLimitNotes returns one " limit NAME: N at a time, over ..." sentence
// for each of [Profile.Limits] that holds the status, or "".
func (p *Profile) namedLimitNotes(wname, sname string) string {
	var b strings.Builder
	for _, name := range slices.Sorted(maps.Keys(p.Limits)) {
		l := p.Limits[name]
		if !l.Has(wname, sname) {
			continue
		}
		fmt.Fprintf(&b, " limit %s: %d at a time, over %s.", name, l.Max, l.describeSet())
	}
	return b.String()
}

// describeSet lists the statuses of l, naming each workflow only when there is
// more than one.
func (l Limit) describeSet() string {
	var workflows []string
	for _, wname := range slices.Sorted(maps.Keys(l.Statuses)) {
		if len(l.Statuses[wname]) > 0 {
			workflows = append(workflows, wname)
		}
	}
	if len(workflows) == 1 {
		return strings.Join(l.Statuses[workflows[0]], ", ")
	}
	parts := make([]string, len(workflows))
	for i, wname := range workflows {
		parts[i] = wname + ": " + strings.Join(l.Statuses[wname], ", ")
	}
	return strings.Join(parts, "; ")
}

// describeTransition renders one transition of a [Profile.StatusEntry] in
// words: its name, its target, who may do it, its validators and its
// actions, and whether it starts or finds a session.
func describeTransition(t Transition, toName string, to Status) string {
	var who string
	switch {
	case t.On != "":
		who = fmt.Sprintf("fires on the %s trigger", t.On)
	case len(t.Restrict) > 0:
		who = "open to " + strings.Join(t.Restrict, ", ")
	default:
		who = "open to any actor"
	}

	var parts []string
	for _, v := range t.Validate {
		switch v.Kind() {
		case "approval":
			parts = append(parts, "needs a human approval")
		case "blockers":
			parts = append(parts, "needs every blocker done")
		case "check":
			parts = append(parts, fmt.Sprintf("runs the check %q", v.Check))
		case "repo-check":
			parts = append(parts, "runs the check of its repository")
		case "stacked_on":
			if v.StackedOn == "branched" {
				parts = append(parts, "needs the base task to have a branch")
			} else {
				parts = append(parts, "needs the tasks it finishes after done")
			}
		case "after":
			parts = append(parts, "needs the tasks it finishes after done")
		}
	}
	for _, act := range t.Actions {
		if act == "agent.spawn" {
			continue
		}
		parts = append(parts, describeAction(act))
	}
	if slices.Contains(t.Actions, "agent.spawn") {
		if to.Owner != "" {
			parts = append(parts, fmt.Sprintf("starts or finds the %s session", to.Owner))
		} else {
			parts = append(parts, "starts or finds the next session")
		}
	}

	detail := ""
	if len(parts) > 0 {
		detail = ": " + strings.Join(parts, ", ")
	}
	return fmt.Sprintf("%s, to %s, %s%s", t.Name, toName, who, detail)
}

// describeAction renders one action name in words. agent.spawn has no case
// here: [describeTransition] renders it on its own, as the one phrase that
// names the agent type owning the transition's target status.
func describeAction(act string) string {
	switch act {
	case "branch.create":
		return "creates the branch"
	case "worktree.create":
		return "creates the worktree"
	case "worktree.remove":
		return "removes the worktree"
	case "agents.close":
		return "closes the task's other sessions"
	case "pr.create", "pr.merge":
		return act + " (not implemented yet)"
	default:
		return act
	}
}

// Note returns the (status, role) note: notes/<status>/<role>.md, from the
// nearest chain level, leaf to root, that has one; or, if role is the
// status's own owner and no chain level has one, the status's own
// activity prose (see [Profile.ActivityPath]) — today's
// activities/<status>/SKILL.md stays valid as the owner's note. render
// renders the file. ok is false if neither exists, or the file renders to
// blank text.
func (p *Profile) Note(wname, sname, role string, render Renderer) (text string, ok bool, err error) {
	found := func(path string) (string, bool, error) {
		text, err := renderFile(path, render)
		if err != nil || strings.TrimSpace(text) == "" {
			return "", false, err
		}
		return text, true, nil
	}
	w, exists := p.Workflows[wname]
	if !exists || w == nil {
		return "", false, fmt.Errorf("workflow %q does not exist", wname)
	}
	st, exists := w.Statuses[sname]
	if !exists {
		return "", false, fmt.Errorf("status %q does not exist in workflow %q", sname, wname)
	}

	ref := filepath.Join("notes", sname, role+".md")
	for i := len(p.levels) - 1; i >= 0; i-- {
		dir := profileDir(p.levels[i].path)
		path := resolveInDir(dir, ref)
		if ProseExists(path) {
			return found(path)
		}
	}

	if role != st.Owner {
		return "", false, nil
	}
	actPath, explicit := p.ActivityPath(sname, st)
	if !ProseExists(actPath) {
		if explicit {
			return "", false, fmt.Errorf("activity prose for %s: %s: %w", sname, actPath, os.ErrNotExist)
		}
		return "", false, nil
	}
	return found(actPath)
}
