package profile

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// writeProfile writes content to path, making its directory first.
func writeProfile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// writeProbe writes an executable probe script at path that always exits 0.
func writeProbe(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
}

// sandboxHome points os.UserHomeDir() at an empty directory, so a test's
// bare extends: name cannot accidentally resolve against whatever the
// machine that runs the test happens to have under
// ~/.config/acs/profiles.
func sandboxHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	return home
}

const parentBody = `
profile: parent
description: the parent library profile
agents:
  dev: {model: sonnet, prompt: agents/dev.md}
triggers:
  approved: {probe: triggers/approved.sh}
task_types:
  feature: w
workflows:
  w:
    statuses:
      new:  {category: todo, owner: dev}
      done: {category: done, final: true}
    transitions:
      finish:  {from: new, to: done, restrict: dev}
      approve: {from: new, to: done, restrict: dev, on: approved}
`

func TestExtendsMapMergesByKey(t *testing.T) {
	sandboxHome(t)
	dir := t.TempDir()
	writeProfile(t, filepath.Join(dir, "parent.yaml"), parentBody)
	writeProbe(t, filepath.Join(dir, "triggers", "approved.sh"))
	writeProfile(t, filepath.Join(dir, "child.yaml"), `
extends: parent
profile: child
agents:
  qa: {model: sonnet}
`)

	p, err := Load(filepath.Join(dir, "child.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := p.Agents["dev"]; !ok {
		t.Error("agents: the parent's own entry must still be there")
	}
	if _, ok := p.Agents["qa"]; !ok {
		t.Error("agents: the child's new entry must be there")
	}
	if _, ok := p.Agents[ActorCoordinator]; !ok {
		t.Error("agents: the built-in root's coordinator must still be there")
	}
	if len(p.Agents) != 3 {
		t.Errorf("agents: got %v, want dev, qa and the built-in coordinator only", p.AgentNames())
	}
}

func TestExtendsScalarAndListReplacedWhole(t *testing.T) {
	sandboxHome(t)
	dir := t.TempDir()
	writeProfile(t, filepath.Join(dir, "parent.yaml"), parentBody)
	writeProbe(t, filepath.Join(dir, "triggers", "approved.sh"))
	writeProfile(t, filepath.Join(dir, "child.yaml"), `
extends: parent
profile: child
description: the child's own description
workflows:
  w:
    transitions:
      finish: {from: new, to: done, restrict: [dev, human]}
`)

	p, err := Load(filepath.Join(dir, "child.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if p.Description != "the child's own description" {
		t.Errorf("a scalar: description = %q, want the child's own", p.Description)
	}
	tr := p.Workflows["w"].Transitions.ByName["finish"]
	if !slices.Equal(tr.Restrict, []string{"dev", "human"}) {
		t.Errorf("a list: restrict = %v, want the child's own [dev human], not a merge with the parent's [dev]", tr.Restrict)
	}
}

func TestExtendsNullRemoves(t *testing.T) {
	sandboxHome(t)
	dir := t.TempDir()
	writeProfile(t, filepath.Join(dir, "parent.yaml"), `
profile: parent
agents:
  dev: {model: sonnet}
  qa:  {model: sonnet}
triggers:
  approved: {probe: triggers/approved.sh}
task_types:
  feature: w
workflows:
  w:
    statuses:
      new:      {category: todo,   owner: dev}
      review:   {category: active, owner: qa}
      done:     {category: done,   final: true}
    transitions:
      finish:      {from: new, to: done, restrict: dev}
      send-review: {from: new, to: review, restrict: dev}
      approve:     {from: review, to: done, restrict: qa, on: approved}
`)
	writeProbe(t, filepath.Join(dir, "triggers", "approved.sh"))
	writeProfile(t, filepath.Join(dir, "child.yaml"), `
extends: parent
profile: child
agents: {qa: ~}
triggers: {approved: ~}
workflows:
  w:
    statuses: {review: ~}
    transitions: {send-review: ~, approve: ~}
`)

	p, err := Load(filepath.Join(dir, "child.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := p.Agents["qa"]; ok {
		t.Error("null must remove an agent type")
	}
	if _, ok := p.Triggers["approved"]; ok {
		t.Error("null must remove a trigger")
	}
	if _, ok := p.Workflows["w"].Statuses["review"]; ok {
		t.Error("null must remove a status")
	}
	if _, ok := p.Workflows["w"].Transitions.ByName["send-review"]; ok {
		t.Error("null must remove a transition")
	}
	if _, ok := p.Agents["dev"]; !ok {
		t.Error("an entry the child does not name must survive")
	}
}

func TestExtendsRemovalDanglingReferenceIsValidationError(t *testing.T) {
	sandboxHome(t)
	dir := t.TempDir()
	writeProfile(t, filepath.Join(dir, "parent.yaml"), parentBody)
	writeProbe(t, filepath.Join(dir, "triggers", "approved.sh"))
	// The child removes "done", the status that "finish" (unchanged, still
	// inherited) moves into: a dangling reference in the merged result.
	writeProfile(t, filepath.Join(dir, "child.yaml"), `
extends: parent
profile: child
workflows:
  w:
    statuses: {done: ~}
`)

	_, err := Load(filepath.Join(dir, "child.yaml"))
	if err == nil || !strings.Contains(err.Error(), `"done" does not exist`) {
		t.Errorf("err = %v, want a dangling reference to the removed status", err)
	}
}

func TestExtendsChangesTheTriggerOfANamedTransition(t *testing.T) {
	sandboxHome(t)
	dir := t.TempDir()
	writeProfile(t, filepath.Join(dir, "parent.yaml"), parentBody)
	writeProbe(t, filepath.Join(dir, "triggers", "approved.sh"))
	writeProfile(t, filepath.Join(dir, "child.yaml"), `
extends: parent
profile: child
triggers:
  merged: {probe: triggers/merged.sh}
workflows:
  w:
    transitions:
      approve: {on: merged}
`)
	writeProbe(t, filepath.Join(dir, "triggers", "merged.sh"))

	p, err := Load(filepath.Join(dir, "child.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	tr := p.Workflows["w"].Transitions.ByName["approve"]
	if tr.On != "merged" {
		t.Errorf("on = %q, want the child's merged", tr.On)
	}
	// The rest of the transition, which the child never mentioned, must
	// still be the parent's.
	if tr.From != "new" || tr.To != "done" || !slices.Equal(tr.Restrict, []string{"dev"}) {
		t.Errorf("approve = %+v, want from/to/restrict inherited from the parent", tr)
	}
}

func TestExtendsCycleIsAnError(t *testing.T) {
	sandboxHome(t)
	dir := t.TempDir()
	writeProfile(t, filepath.Join(dir, "a.yaml"), `
extends: b
profile: a
`)
	writeProfile(t, filepath.Join(dir, "b.yaml"), `
extends: a
profile: b
`)

	_, err := Load(filepath.Join(dir, "a.yaml"))
	if err == nil || !strings.Contains(err.Error(), "cycle") {
		t.Errorf("err = %v, want a cycle error", err)
	}
}

func TestExtendsMissingParentIsAnError(t *testing.T) {
	sandboxHome(t)
	dir := t.TempDir()
	writeProfile(t, filepath.Join(dir, "child.yaml"), `
extends: no-such-profile
profile: child
`)

	_, err := Load(filepath.Join(dir, "child.yaml"))
	if err == nil || !strings.Contains(err.Error(), "no-such-profile") || !strings.Contains(err.Error(), "not found") {
		t.Errorf("err = %v, want it to name the missing parent", err)
	}
}

func TestExtendsThreeLevels(t *testing.T) {
	sandboxHome(t)
	dir := t.TempDir()
	writeProfile(t, filepath.Join(dir, "grandparent.yaml"), `
profile: grandparent
description: from the grandparent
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
	writeProfile(t, filepath.Join(dir, "parent.yaml"), `
extends: grandparent
profile: parent
agents:
  qa: {model: sonnet}
`)
	writeProfile(t, filepath.Join(dir, "child.yaml"), `
extends: parent
profile: child
description: from the child
`)

	p, err := Load(filepath.Join(dir, "child.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if p.Description != "from the child" {
		t.Errorf("description = %q, want the child's own override", p.Description)
	}
	if _, ok := p.Agents["dev"]; !ok {
		t.Error("an entry from the grandparent, untouched by parent and child, must survive two levels")
	}
	if _, ok := p.Agents["qa"]; !ok {
		t.Error("an entry from the parent must survive to the child")
	}
	if got := p.Chain(); len(got) != 4 ||
		got[0] != "builtin" ||
		got[1] != filepath.Join(dir, "grandparent.yaml") ||
		got[2] != filepath.Join(dir, "parent.yaml") ||
		got[3] != filepath.Join(dir, "child.yaml") {
		t.Errorf("Chain() = %v, want the built-in root, then grandparent, parent, child in that order", got)
	}
}

// TestExtendsCompactAtIsInheritedThenOverridden proves that compact_at
// merges the same way any other agent field does: a child that never
// mentions it keeps the parent's own value, and a child that sets its own
// replaces it, not merges with it.
func TestExtendsCompactAtIsInheritedThenOverridden(t *testing.T) {
	sandboxHome(t)
	dir := t.TempDir()
	writeProfile(t, filepath.Join(dir, "parent.yaml"), `
profile: parent
agents:
  dev: {model: sonnet, compact_at: 40}
task_types: {feature: w}
workflows:
  w:
    statuses:
      new:  {category: todo, owner: dev}
      done: {category: done, final: true}
    transitions:
      finish: {from: new, to: done, restrict: dev}
`)
	writeProfile(t, filepath.Join(dir, "inherits.yaml"), `
extends: parent
profile: inherits
`)
	writeProfile(t, filepath.Join(dir, "overrides.yaml"), `
extends: parent
profile: overrides
agents:
  dev: {compact_at: 20}
`)

	inherited, err := Load(filepath.Join(dir, "inherits.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if got := inherited.Agents["dev"].CompactAt; got == nil || *got != 40 {
		t.Errorf("a child that names no compact_at: got %v, want the parent's own 40", got)
	}

	overridden, err := Load(filepath.Join(dir, "overrides.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if got := overridden.Agents["dev"].CompactAt; got == nil || *got != 20 {
		t.Errorf("a child that sets its own compact_at: got %v, want its own 20, not merged with the parent's 40", got)
	}
	if got := overridden.Agents["dev"].Model; got != "sonnet" {
		t.Errorf("the sibling field model: got %q, want the parent's own %q, untouched by the child's compact_at override", got, "sonnet")
	}
}

// TestExtendsProbeResolvesInTheParentDirectory proves that a trigger the
// child never mentions keeps resolving its probe against the parent's own
// directory, not the child's: [Profile.TriggerProbePath] must find it
// there even though the two profiles live in different directories.
func TestExtendsProbeResolvesInTheParentDirectory(t *testing.T) {
	sandboxHome(t)
	parentDir := t.TempDir()
	writeProfile(t, filepath.Join(parentDir, "profile.yaml"), parentBody)
	writeProbe(t, filepath.Join(parentDir, "triggers", "approved.sh"))

	childDir := t.TempDir()
	writeProfile(t, filepath.Join(childDir, "profile.yaml"), `
extends: `+parentDir+`/profile.yaml
profile: child
`)

	p, err := Load(filepath.Join(childDir, "profile.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	got, err := p.TriggerProbePath("approved")
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(parentDir, "triggers", "approved.sh")
	if got != want {
		t.Errorf("TriggerProbePath(approved) = %q, want %q (the parent's own directory)", got, want)
	}
}

func TestExtendsSearchesProjectRootThenLibraryThenACSProfilePath(t *testing.T) {
	sandboxHome(t)

	// Tier 1: a name that resolves right beside the extending profile.
	projectDir := t.TempDir()
	writeProfile(t, filepath.Join(projectDir, "lib.yaml"), `
profile: lib
task_types: {feature: w}
workflows:
  w:
    statuses: {new: {category: todo, owner: dev}, done: {category: done, final: true}}
    transitions: {finish: {from: new, to: done, restrict: dev}}
  `)
	writeProfile(t, filepath.Join(projectDir, "profile.yaml"), `
extends: lib
profile: project
agents: {dev: {model: sonnet}}
`)
	if _, err := Load(filepath.Join(projectDir, "profile.yaml")); err != nil {
		t.Fatalf("tier 1, the project's own directory: %v", err)
	}

	// Tier 3: a name found only through ACS_PROFILE_PATH, once the
	// project's own directory and the (sandboxed, empty) home library
	// have neither.
	pathDir := t.TempDir()
	writeProfile(t, filepath.Join(pathDir, "shared", "profile.yaml"), `
profile: shared
task_types: {feature: w}
workflows:
  w:
    statuses: {new: {category: todo, owner: dev}, done: {category: done, final: true}}
    transitions: {finish: {from: new, to: done, restrict: dev}}
`)
	otherProjectDir := t.TempDir()
	writeProfile(t, filepath.Join(otherProjectDir, "profile.yaml"), `
extends: shared
profile: project2
agents: {dev: {model: sonnet}}
`)
	if _, err := Load(filepath.Join(otherProjectDir, "profile.yaml")); err == nil {
		t.Fatal("shared must not resolve before ACS_PROFILE_PATH names it")
	}
	t.Setenv("ACS_PROFILE_PATH", pathDir)
	if _, err := Load(filepath.Join(otherProjectDir, "profile.yaml")); err != nil {
		t.Errorf("tier 3, ACS_PROFILE_PATH: %v", err)
	}
}

// TestDocumentedChildExampleExtendsPersonal proves the documented example,
// examples/child.yaml: it extends examples/personal/profile.yaml, keeps
// everything that profile declares, and adds the one status the example
// promises.
func TestDocumentedChildExampleExtendsPersonal(t *testing.T) {
	base, err := Load("../../examples/personal/profile.yaml")
	if err != nil {
		t.Fatal(err)
	}
	p, err := Load("../../examples/child.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if p.Name == base.Name {
		t.Errorf("profile = %q, want the child's own name, not the parent's", p.Name)
	}
	for name := range base.Agents {
		if _, ok := p.Agents[name]; !ok {
			t.Errorf("agent type %q from personal must survive in the child", name)
		}
	}
	w := p.Workflows["delivery"]
	if _, ok := w.Statuses["triaged"]; !ok {
		t.Error(`the child must add the status "triaged"`)
	}
	for name := range base.Workflows["delivery"].Statuses {
		if _, ok := w.Statuses[name]; !ok {
			t.Errorf("status %q from personal must survive in the child", name)
		}
	}
	for name := range base.Workflows["delivery"].Transitions.ByName {
		if _, ok := w.Transitions.ByName[name]; !ok {
			t.Errorf("transition %q from personal must survive in the child", name)
		}
	}
}

func TestOriginTracksWhichLevelLastSetEachEntry(t *testing.T) {
	sandboxHome(t)
	dir := t.TempDir()
	writeProfile(t, filepath.Join(dir, "parent.yaml"), parentBody)
	writeProbe(t, filepath.Join(dir, "triggers", "approved.sh"))
	childPath := filepath.Join(dir, "child.yaml")
	writeProfile(t, childPath, `
extends: parent
profile: child
agents:
  qa: {model: sonnet}
`)
	parentPath := filepath.Join(dir, "parent.yaml")

	p, err := Load(childPath)
	if err != nil {
		t.Fatal(err)
	}
	if got, ok := p.Origin("agents.dev"); !ok || got != parentPath {
		t.Errorf(`Origin("agents.dev") = %q, %v, want %q, true (untouched by the child)`, got, ok, parentPath)
	}
	if got, ok := p.Origin("agents.qa"); !ok || got != childPath {
		t.Errorf(`Origin("agents.qa") = %q, %v, want %q, true (the child's own entry)`, got, ok, childPath)
	}
	if got, ok := p.Origin("profile"); !ok || got != childPath {
		t.Errorf(`Origin("profile") = %q, %v, want %q, true (the child sets its own profile: name)`, got, ok, childPath)
	}
	if got, ok := p.Origin("workflows.w.transitions.finish"); !ok || got != parentPath {
		t.Errorf(`Origin("workflows.w.transitions.finish") = %q, %v, want %q, true`, got, ok, parentPath)
	}

	out, err := p.MergedYAML(true)
	if err != nil {
		t.Fatal(err)
	}
	text := string(out)
	if !strings.Contains(text, "qa:") || !strings.Contains(text, "from "+childPath) {
		t.Errorf("MergedYAML(true) must mark the child's own agent with the child's path:\n%s", text)
	}
	if !strings.Contains(text, "from "+parentPath) {
		t.Errorf("MergedYAML(true) must mark an inherited entry with the parent's path:\n%s", text)
	}
}

func TestExtendsMergesTaskTypesAndResources(t *testing.T) {
	sandboxHome(t)
	dir := t.TempDir()
	writeProfile(t, filepath.Join(dir, "parent.yaml"), `
profile: parent
agents:
  dev: {model: sonnet}
resources:
  env: {policy: exclusive}
task_types: {feature: w, bug: w}
workflows:
  w:
    statuses: {new: {category: todo, owner: dev}, done: {category: done, final: true}}
    transitions: {finish: {from: new, to: done, restrict: dev}}
`)
	writeProfile(t, filepath.Join(dir, "child.yaml"), `
extends: parent
profile: child
task_types: {chore: w, bug: ~}
`)

	p, err := Load(filepath.Join(dir, "child.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := p.TaskTypes["feature"]; !ok {
		t.Error("task_types: the parent's own entry must survive")
	}
	if _, ok := p.TaskTypes["chore"]; !ok {
		t.Error("task_types: the child's new entry must be there")
	}
	if _, ok := p.TaskTypes["bug"]; ok {
		t.Error("task_types: null must remove the parent's entry")
	}
	if _, ok := p.Resources["env"]; !ok {
		t.Error("resources: an untouched entry must survive")
	}
}

func TestChildAddsASettingDeclarationWithItsOrigin(t *testing.T) {
	sandboxHome(t)
	dir := t.TempDir()
	writeProfile(t, filepath.Join(dir, "parent.yaml"), parentBody+"settings:\n  review_team: the team that reviews a PR\n")
	writeProbe(t, filepath.Join(dir, "triggers", "approved.sh"))
	childPath := filepath.Join(dir, "child.yaml")
	writeProfile(t, childPath, "extends: parent\nprofile: child\nsettings:\n  deploy_env: where a build lands\n")

	p, err := Load(childPath)
	if err != nil {
		t.Fatal(err)
	}
	got := p.SettingDeclarations()
	if len(got) != 2 || got[0].Name != "deploy_env" || got[0].File != childPath || got[1].Name != "review_team" || got[1].File != filepath.Join(dir, "parent.yaml") {
		t.Errorf("SettingDeclarations = %+v", got)
	}
	out, err := p.MergedYAML(true)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), "from "+childPath) || !strings.Contains(string(out), "review_team") {
		t.Errorf("merged view lacks the settings and their origin:\n%s", out)
	}
}

func TestSettingNameMustMatchThePattern(t *testing.T) {
	sandboxHome(t)
	dir := t.TempDir()
	path := filepath.Join(dir, "p.yaml")
	writeProfile(t, path, parentBody+"settings:\n  Review-Team: x\n")
	writeProbe(t, filepath.Join(dir, "triggers", "approved.sh"))
	if _, err := Load(path); err == nil || !strings.Contains(err.Error(), "Review-Team") {
		t.Errorf("Load error = %v, want it to name Review-Team", err)
	}
}

func TestChildAddsFormerNamesToAnInheritedWorkflow(t *testing.T) {
	sandboxHome(t)
	dir := t.TempDir()
	parentPath := filepath.Join(dir, "parent.yaml")
	writeProfile(t, parentPath, parentBody)
	writeProbe(t, filepath.Join(dir, "triggers", "approved.sh"))
	childPath := filepath.Join(dir, "child.yaml")
	writeProfile(t, childPath, `
extends: parent
profile: child
workflows:
  w:
    was: [old]
`)

	p, err := Load(childPath)
	if err != nil {
		t.Fatal(err)
	}
	if got := p.Workflows["w"].Was; !slices.Equal(got, []string{"old"}) {
		t.Errorf("Was = %v, want [old]", got)
	}
	if got, ok := p.Origin("workflows.w.was"); !ok || got != childPath {
		t.Errorf(`Origin("workflows.w.was") = %q, %v, want %q, true`, got, ok, childPath)
	}
	out, err := p.MergedYAML(true)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), "was: [old] # from "+childPath) {
		t.Errorf("MergedYAML(true) must mark was with the child's path:\n%s", out)
	}
}
