package profile

import (
	"io/fs"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

// minimalBody is a workflow with one agent type, dev, and no coordinator of
// its own: the built-in root supplies it. It is the base for the tests in
// this file that do not need their own extends chain.
const minimalBody = `
profile: p
agents:
  dev: {model: sonnet, prompt: agents/dev.md}
task_types: {feature: w}
workflows:
  w:
    statuses:
      new:  {category: todo, owner: dev}
      done: {category: done, final: true}
    transitions:
      finish: {from: new, to: done, restrict: dev}
`

// TestCoordinatorIsMandatoryByDefault proves that every profile gets a
// usable coordinator agent type from the built-in root, with no profile of
// its own naming one.
func TestCoordinatorIsMandatoryByDefault(t *testing.T) {
	p, err := Parse([]byte(minimalBody))
	if err != nil {
		t.Fatal(err)
	}
	a, ok := p.Agents[ActorCoordinator]
	if !ok {
		t.Fatal("the built-in root must supply the coordinator agent type")
	}
	if !a.IsProjectScope() {
		t.Error("the built-in coordinator must be project-scope")
	}
	if kind, err := p.AgentKind(ActorCoordinator); err != nil || kind != "coordinator" {
		t.Errorf("AgentKind(coordinator) = %v, %v, want the coordinator kind", kind, err)
	}
}

// TestCoordinatorCannotBeRemoved proves that a profile that sets
// agents.coordinator: null — the merge rule's usual way to remove an
// entry — is invalid: the mandatory rule catches what the merge rule alone
// would silently allow.
func TestCoordinatorCannotBeRemoved(t *testing.T) {
	_, err := Parse([]byte(`
profile: p
agents:
  coordinator: null
  dev: {model: sonnet, prompt: agents/dev.md}
task_types: {feature: w}
workflows:
  w:
    statuses:
      new:  {category: todo, owner: dev}
      done: {category: done, final: true}
    transitions:
      finish: {from: new, to: done, restrict: dev}
`))
	if err == nil || !strings.Contains(err.Error(), "mandatory") {
		t.Errorf("removing the coordinator must be a validation error naming it mandatory, got: %v", err)
	}
}

// TestAgentKindUnknownName proves that AgentKind refuses a name that is
// neither the coordinator nor a declared agent type.
func TestAgentKindUnknownName(t *testing.T) {
	p, err := Parse([]byte(minimalBody))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.AgentKind("ghost"); err == nil {
		t.Error("AgentKind of an unknown name must be an error")
	}
}

// TestAgentProsePromptModeReplace proves that a level whose own agent entry
// sets prompt_mode: replace discards everything a composed prompt
// accumulated so far for that agent type, instead of appending to it.
func TestAgentProsePromptModeReplace(t *testing.T) {
	sandboxHome(t)
	parentDir := t.TempDir()
	writeProfile(t, filepath.Join(parentDir, "profile.yaml"), `
profile: parent
agents:
  dev: {model: sonnet}
task_types: {feature: w}
workflows:
  w:
    statuses:
      new:  {category: todo, owner: dev}
      done: {category: done, final: true}
    transitions:
      finish: {from: new, to: done, restrict: dev}
`)
	writeProfile(t, filepath.Join(parentDir, "agents", "dev.md"), "parent dev prose\n")

	childDir := t.TempDir()
	writeProfile(t, filepath.Join(childDir, "profile.yaml"), `
extends: `+parentDir+`/profile.yaml
profile: child
agents:
  dev: {model: sonnet, prompt_mode: replace}
`)
	writeProfile(t, filepath.Join(childDir, "agents", "dev.md"), "child dev prose, replacing the parent's\n")

	p, err := Load(filepath.Join(childDir, "profile.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	got, err := p.AgentProse("dev", verbatim)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(got, "parent dev prose") {
		t.Errorf("prompt_mode: replace must drop the parent's own prose: %q", got)
	}
	if !strings.Contains(got, "child dev prose, replacing the parent's") {
		t.Errorf("prompt_mode: replace must keep the child's own prose: %q", got)
	}
}

// architectProfile writes a profile that declares a project-scope architect,
// with the given prompt_mode, and returns its composed prose.
func architectProfile(t *testing.T, mode string) string {
	t.Helper()
	sandboxHome(t)
	dir := t.TempDir()
	writeProfile(t, filepath.Join(dir, "profile.yaml"), `
profile: p
agents:
  architect: {model: opus, scope: project`+mode+`}
task_types: {feature: w}
workflows:
  w:
    statuses:
      new:  {category: todo, owner: architect}
      done: {category: done, final: true}
    transitions:
      finish: {from: new, to: done, restrict: architect}
`)
	writeProfile(t, filepath.Join(dir, "agents", "architect.md"), "level architect prose\n")
	p, err := Load(filepath.Join(dir, "profile.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	got, err := p.AgentProse("architect", verbatim)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// embeddedProse returns the text of a prose file of the built-in root.
func embeddedProse(t *testing.T, rel string) string {
	t.Helper()
	data, err := fs.ReadFile(rootFS, rel)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestAgentProseAddsRootFileForUndeclaredType(t *testing.T) {
	got := architectProfile(t, "")
	want := strings.Join([]string{
		embeddedProse(t, "root/base/project-agent.md"),
		embeddedProse(t, "root/agents/architect.md"),
		"level architect prose\n",
	}, "\n\n")
	if got != want {
		t.Errorf("AgentProse(architect) = %q, want the base, the root's file, then the level's file: %q", got, want)
	}
}

func TestAgentProsePromptModeReplaceDropsRootFile(t *testing.T) {
	got := architectProfile(t, ", prompt_mode: replace")
	if got != "level architect prose\n" {
		t.Errorf("prompt_mode: replace must keep only the level's own prose: %q", got)
	}
}

func TestAgentProseReadsRootFileOnceForDeclaredType(t *testing.T) {
	t.Cleanup(SetRootFS(fstest.MapFS{
		"root/root.yaml":             {Data: []byte("profile: root\nagents:\n  coordinator: {scope: project}\n  architect: {scope: project}\n")},
		"root/agents/coordinator.md": {Data: []byte("coordinator prose\n")},
		"root/agents/architect.md":   {Data: []byte("root architect prose\n")},
		"root/base/project-agent.md": {Data: []byte("project base\n")},
	}))
	got := architectProfile(t, "")
	if n := strings.Count(got, "root architect prose"); n != 1 {
		t.Errorf("the root's file is in the prompt %d times, want 1: %q", n, got)
	}
}

// TestReadProseStripsFrontmatter proves that ReadProse removes a prose
// file's own leading frontmatter block — the header that makes the same
// file a wiki page, or an Agent Skill's own SKILL.md — before a composed
// prompt ever sees it.
func TestReadProseStripsFrontmatter(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "agents", "dev.md")
	writeProfile(t, path, "---\ntype: Prompt\ntitle: dev\n---\n\ndev prose\n")

	got, err := ReadProse(path)
	if err != nil {
		t.Fatal(err)
	}
	if want := "dev prose\n"; got != want {
		t.Errorf("ReadProse(%s) = %q, want %q", path, got, want)
	}
}

// TestReadProseUnclosedFrontmatterNamesFile proves that a leading "---"
// with no closing line is an error naming the file, not a silent
// pass-through of a broken block into a composed prompt.
func TestReadProseUnclosedFrontmatterNamesFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "agents", "dev.md")
	writeProfile(t, path, "---\ntype: Prompt\ndev prose\n")

	_, err := ReadProse(path)
	if err == nil || !strings.Contains(err.Error(), path) {
		t.Errorf("ReadProse(%s) = %v, want an error naming the file", path, err)
	}
}

// TestAgentProseAppendsAcrossLevels proves the default behavior, the
// opposite of prompt_mode: replace: each level's own prose, root to leaf,
// appends to what came before it. dev is a task-scope type, so the root's
// generic task-agent base leads.
func TestAgentProseAppendsAcrossLevels(t *testing.T) {
	sandboxHome(t)
	parentDir := t.TempDir()
	writeProfile(t, filepath.Join(parentDir, "profile.yaml"), `
profile: parent
agents:
  dev: {model: sonnet}
task_types: {feature: w}
workflows:
  w:
    statuses:
      new:  {category: todo, owner: dev}
      done: {category: done, final: true}
    transitions:
      finish: {from: new, to: done, restrict: dev}
`)
	writeProfile(t, filepath.Join(parentDir, "agents", "dev.md"), "parent dev prose\n")

	childDir := t.TempDir()
	writeProfile(t, filepath.Join(childDir, "profile.yaml"), `
extends: `+parentDir+`/profile.yaml
profile: child
agents:
  dev: {model: sonnet}
`)
	writeProfile(t, filepath.Join(childDir, "agents", "dev.md"), "child dev prose\n")

	p, err := Load(filepath.Join(childDir, "profile.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	got, err := p.AgentProse("dev", verbatim)
	if err != nil {
		t.Fatal(err)
	}
	wantOrder := []string{"You work on exactly one task", "parent dev prose", "child dev prose"}
	last := -1
	for _, want := range wantOrder {
		i := strings.Index(got, want)
		if i < 0 {
			t.Fatalf("AgentProse = %q, missing %q", got, want)
		}
		if i < last {
			t.Errorf("AgentProse = %q, want %q in order: root base, parent, child", got, wantOrder)
		}
		last = i
	}
}

// TestNoteNearestWinsAndFallsBackToActivity proves that [Profile.Note]
// searches the chain leaf to root for notes/<status>/<role>.md, and, for
// the status's own owner with no such file anywhere, falls back to the
// status's own activity prose.
func TestNoteNearestWinsAndFallsBackToActivity(t *testing.T) {
	sandboxHome(t)
	parentDir := t.TempDir()
	writeProfile(t, filepath.Join(parentDir, "profile.yaml"), `
profile: parent
agents:
  dev: {model: sonnet}
task_types: {feature: w}
workflows:
  w:
    statuses:
      new:  {category: todo, owner: dev}
      old:  {category: active, owner: dev}
      done: {category: done, final: true}
    transitions:
      start:  {from: new, to: old, restrict: dev}
      finish: {from: old, to: done, restrict: dev}
`)
	writeProfile(t, filepath.Join(parentDir, "agents", "dev.md"), "dev prose\n")
	writeProfile(t, filepath.Join(parentDir, "notes", "new", "dev.md"), "parent's note on new, to be overridden\n")
	writeProfile(t, filepath.Join(parentDir, "activities", "old", "SKILL.md"), "old's own activity, standing in as dev's note\n")

	childDir := t.TempDir()
	writeProfile(t, filepath.Join(childDir, "profile.yaml"), `
extends: `+parentDir+`/profile.yaml
profile: child
`)
	writeProfile(t, filepath.Join(childDir, "notes", "new", "dev.md"), "child's own note on new, overriding the parent\n")

	p, err := Load(filepath.Join(childDir, "profile.yaml"))
	if err != nil {
		t.Fatal(err)
	}

	text, ok, err := p.Note("w", "new", "dev", verbatim)
	if err != nil || !ok {
		t.Fatalf("Note(new, dev) = %q, %v, %v", text, ok, err)
	}
	if !strings.Contains(text, "child's own note") {
		t.Errorf("Note(new, dev) = %q, want the child's own override", text)
	}

	text, ok, err = p.Note("w", "old", "dev", verbatim)
	if err != nil || !ok {
		t.Fatalf("Note(old, dev) = %q, %v, %v", text, ok, err)
	}
	if !strings.Contains(text, "standing in as dev's note") {
		t.Errorf("Note(old, dev) = %q, want the fallback to old's own activity prose", text)
	}

	if _, ok, err := p.Note("w", "done", "dev", verbatim); err != nil || ok {
		t.Errorf("Note(done, dev) = %v, %v, want no note and no error", ok, err)
	}
}

// TestDescribeTransitionAgentSpawnOnePhrase proves that a transition whose
// actions include agent.spawn yields exactly one phrase about starting or
// finding a session, naming the agent type that owns the target status —
// not that phrase plus a second, generic one from describeAction.
func TestDescribeTransitionAgentSpawnOnePhrase(t *testing.T) {
	tr := Transition{Name: "start", From: "new", To: "in-progress", Restrict: Actors{"coordinator"}, Actions: []string{"agent.spawn"}}
	to := Status{Owner: "developer"}

	got := describeTransition(tr, tr.To, to)
	if n := strings.Count(got, "starts or finds"); n != 1 {
		t.Errorf("describeTransition = %q, want exactly one %q phrase, got %d", got, "starts or finds", n)
	}
	if !strings.Contains(got, "starts or finds the developer session") {
		t.Errorf("describeTransition = %q, want it to contain %q", got, "starts or finds the developer session")
	}
}

// TestRoleStatusesScopesByKind proves that RoleStatuses covers every status
// of every workflow for a project-scope role, and only the statuses a
// task-scope agent type owns, plus every workflow's interrupt statuses,
// for a task-scope role.
func TestRoleStatusesScopesByKind(t *testing.T) {
	p, err := Parse([]byte(`
profile: p
agents:
  dev: {model: sonnet, prompt: agents/dev.md}
  lead: {model: opus, scope: project, prompt: agents/lead.md}
task_types: {feature: w}
workflows:
  w:
    statuses:
      new:               {category: todo,   owner: lead}
      in-progress:       {category: active, owner: dev}
      awaiting-decision: {category: frozen, interrupt: decision}
      done:              {category: done,   final: true}
    transitions:
      start:  {from: new, to: in-progress, restrict: lead}
      finish: {from: in-progress, to: done, restrict: dev}
`))
	if err != nil {
		t.Fatal(err)
	}

	devStatuses, err := p.RoleStatuses("dev")
	if err != nil {
		t.Fatal(err)
	}
	var devNames []string
	for _, r := range devStatuses {
		devNames = append(devNames, r.Status)
	}
	if want := []string{"in-progress", "awaiting-decision"}; !slices.Equal(devNames, want) {
		t.Errorf("RoleStatuses(dev) = %v, want %v (its own status plus the interrupt)", devNames, want)
	}

	leadStatuses, err := p.RoleStatuses("lead")
	if err != nil {
		t.Fatal(err)
	}
	var leadNames []string
	for _, r := range leadStatuses {
		leadNames = append(leadNames, r.Status)
	}
	if want := []string{"new", "in-progress", "awaiting-decision", "done"}; !slices.Equal(leadNames, want) {
		t.Errorf("RoleStatuses(lead) = %v, want every status (a project-scope role)", leadNames)
	}
}

// TestRoleStatusesChildInsertionWalksFromInitial proves acceptance
// criterion 3: a status a child profile adds between two of its parent's
// own lands there in RoleStatuses's own order, rather than after every
// status the parent already declared — the merged statuses map would
// otherwise list it last, since [mergeNode] keeps the parent's keys first
// and appends the child's own new keys after them. The child here inserts
// "reviewing" between in-progress and done, by pointing the parent's own
// finish transition at it and adding its own transition onward to done.
// Interrupts and final statuses still come last.
func TestRoleStatusesChildInsertionWalksFromInitial(t *testing.T) {
	sandboxHome(t)
	parentDir := t.TempDir()
	writeProfile(t, filepath.Join(parentDir, "profile.yaml"), `
profile: parent
agents:
  dev:  {model: sonnet}
  lead: {model: opus, scope: project}
task_types: {feature: w}
workflows:
  w:
    initial: new
    statuses:
      new:               {category: todo,   owner: lead}
      in-progress:       {category: active, owner: dev}
      awaiting-decision: {category: frozen, interrupt: decision}
      done:              {category: done,   final: true}
    transitions:
      start:  {from: new, to: in-progress, restrict: lead}
      finish: {from: in-progress, to: done, restrict: dev}
`)

	childDir := t.TempDir()
	writeProfile(t, filepath.Join(childDir, "profile.yaml"), `
extends: `+filepath.Join(parentDir, "profile.yaml")+`
profile: child
workflows:
  w:
    statuses:
      reviewing: {category: active, owner: dev}
    transitions:
      finish:  {to: reviewing}
      advance: {from: reviewing, to: done, restrict: dev}
`)

	p, err := Load(filepath.Join(childDir, "profile.yaml"))
	if err != nil {
		t.Fatal(err)
	}

	leadStatuses, err := p.RoleStatuses("lead")
	if err != nil {
		t.Fatal(err)
	}
	var leadNames []string
	for _, r := range leadStatuses {
		leadNames = append(leadNames, r.Status)
	}
	want := []string{"new", "in-progress", "reviewing", "awaiting-decision", "done"}
	if !slices.Equal(leadNames, want) {
		t.Errorf("RoleStatuses(lead) = %v, want %v: reviewing between in-progress and done, interrupt and final last", leadNames, want)
	}

	devStatuses, err := p.RoleStatuses("dev")
	if err != nil {
		t.Fatal(err)
	}
	var devNames []string
	for _, r := range devStatuses {
		devNames = append(devNames, r.Status)
	}
	if want := []string{"in-progress", "reviewing", "awaiting-decision"}; !slices.Equal(devNames, want) {
		t.Errorf("RoleStatuses(dev) = %v, want %v", devNames, want)
	}
}

// rootProseFiles is every hand-written file of the built-in root: the
// prose of the coordinator and of the architect, the generic bases for a task-scope and a
// project-scope agent type, and the three ownership rules. It excludes the
// harness section, which is [harness.Harness]'s own prose, not the root's.
var rootProseFiles = []string{
	"root/agents/coordinator.md",
	"root/agents/architect.md",
	"root/base/task-agent.md",
	"root/base/project-agent.md",
	"root/rules.md",
}

// wholeWord matches name as a whole token: neither side may touch a letter,
// a digit or a hyphen. Plain \b treats a hyphen as a boundary on its own,
// which would wrongly catch "blocked" inside the unrelated CLI flag
// `--blocked-by`; this pattern does not, so "blockers" still does not match
// "block", but neither does the flag match the status name "blocked".
func wholeWord(name string) *regexp.Regexp {
	edge := `(?:[^A-Za-z0-9-]|^|$)`
	return regexp.MustCompile(edge + regexp.QuoteMeta(name) + edge)
}

// rootPhrasesWithStatus are the phrases of the root prose that name a status
// on purpose: the adopt task goes to the status of released work.
var rootPhrasesWithStatus = []string{
	"releases it to `new`",
	"move it to new",
}

// TestRootProseNamesNothingProfileSpecific proves acceptance criterion 1 of
// ACS-65: the root's own prose does not depend on how one profile happens
// to name its statuses, its task-scope agent types or its transitions. It
// checks every one of those names in examples/personal against every root
// prose file. "start" is left out of the transition names: it is the
// ordinary word for beginning a task, not a name the root prose could avoid
// without becoming unnatural, and the root text itself, agreed with the
// human, uses it that way ("start ready work"). The coordinator is the one
// agent type the root is allowed to name, since the root declares it, so
// [Profile.TaskScopeAgentNames] is the right source: it never includes the
// coordinator.
func TestRootProseNamesNothingProfileSpecific(t *testing.T) {
	p, err := Load("../../examples/personal/profile.yaml")
	if err != nil {
		t.Fatal(err)
	}

	var banned []string
	for _, w := range p.Workflows {
		for name := range w.Statuses {
			banned = append(banned, name)
		}
		for _, tr := range w.AllTransitions() {
			if tr.Name == "start" {
				continue
			}
			banned = append(banned, tr.Name)
		}
	}
	banned = append(banned, p.TaskScopeAgentNames()...)

	for _, rel := range rootProseFiles {
		data, err := fs.ReadFile(rootFS, rel)
		if err != nil {
			t.Fatal(err)
		}
		text := strings.Join(strings.Fields(string(data)), " ")
		for _, phrase := range rootPhrasesWithStatus {
			text = strings.ReplaceAll(text, phrase, "")
		}
		for _, name := range banned {
			if wholeWord(name).MatchString(text) {
				t.Errorf("%s: names %q, a status, task-scope agent type or transition of examples/personal; the root must stay generic", rel, name)
			}
		}
	}
}

// claudeCodeToolNames are identifiers of Claude Code's own tools: names
// that only the harness section, not the generic root prose, may carry.
// Left out on purpose: "Read", "Write", "Edit" and "Task" — ordinary
// English words an instruction needs regardless of any tool, so a match on
// them would not show that the root prose leaked a harness's tool, only
// that it used a common verb or noun.
var claudeCodeToolNames = []string{
	"Bash", "Glob", "Grep", "TodoWrite", "WebFetch", "WebSearch",
	"NotebookEdit", "ExitPlanMode", "EnterPlanMode", "ListAgents", "SendMessage",
}

// TestRootProseNamesNoHarnessTool proves the other half of acceptance
// criterion 1: the generic root prose — as opposed to a harness's own
// [harness.Harness.PromptSection], which does name Claude Code's tools —
// carries no tool name of any coding-agent harness.
func TestRootProseNamesNoHarnessTool(t *testing.T) {
	for _, rel := range rootProseFiles {
		data, err := fs.ReadFile(rootFS, rel)
		if err != nil {
			t.Fatal(err)
		}
		text := string(data)
		for _, name := range claudeCodeToolNames {
			if wholeWord(name).MatchString(text) {
				t.Errorf("%s: names the tool %q; only a harness section may name a coding-agent tool", rel, name)
			}
		}
	}
}

func TestBothRootRulesTellARoleToWithdrawAnOutdatedDefault(t *testing.T) {
	const want = "When a default you recorded no longer holds, withdraw it: " +
		"`acs withdraw ID SEQ \"why\"`; do not leave it for the human to clear."
	for _, name := range []string{"root/base/task-agent.md", "root/base/project-agent.md"} {
		prose := strings.Join(strings.Fields(embeddedProse(t, name)), " ")
		if !strings.Contains(prose, want) {
			t.Errorf("%s does not carry %q", name, want)
		}
	}
}

// verbatim renders a prose file as it is.
func verbatim(_ string, _ int, text string) (string, error) { return text, nil }
