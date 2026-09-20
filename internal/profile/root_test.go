package profile

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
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
	got, err := p.AgentProse("dev")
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
	got, err := p.AgentProse("dev")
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

	text, ok, err := p.Note("w", "new", "dev")
	if err != nil || !ok {
		t.Fatalf("Note(new, dev) = %q, %v, %v", text, ok, err)
	}
	if !strings.Contains(text, "child's own note") {
		t.Errorf("Note(new, dev) = %q, want the child's own override", text)
	}

	text, ok, err = p.Note("w", "old", "dev")
	if err != nil || !ok {
		t.Fatalf("Note(old, dev) = %q, %v, %v", text, ok, err)
	}
	if !strings.Contains(text, "standing in as dev's note") {
		t.Errorf("Note(old, dev) = %q, want the fallback to old's own activity prose", text)
	}

	if _, ok, err := p.Note("w", "done", "dev"); err != nil || ok {
		t.Errorf("Note(done, dev) = %v, %v, want no note and no error", ok, err)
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
