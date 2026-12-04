package profile

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ditrytus/acs/internal/harness"
	"github.com/ditrytus/acs/internal/harness/claudecode"
	"github.com/ditrytus/acs/internal/promptkind"
)

// stubHarness is a second, fully inert [harness.Harness], registered only so
// that these tests can prove that a profile can select a harness other than
// [claudecode.Name].
type stubHarness struct{ name string }

func (s stubHarness) Name() string                                           { return s.name }
func (stubHarness) Launch(harness.LaunchPlan) ([]harness.Arg, error)         { return nil, nil }
func (stubHarness) Resume(harness.LaunchPlan, string) ([]harness.Arg, error) { return nil, nil }
func (stubHarness) ValidateModel(string) error                               { return nil }
func (stubHarness) PermissionModes() []string                                { return nil }
func (stubHarness) DefaultPermissionMode() string                            { return "" }
func (stubHarness) ValidatePermissionMode(string) error                      { return nil }
func (stubHarness) DetectSession(func(string) string) (string, bool)         { return "", false }
func (stubHarness) HookDir(harness.HookKind) (string, error)                 { return "", nil }
func (stubHarness) HookScriptName() string                                   { return "" }
func (stubHarness) DefaultHookDir() (string, error)                          { return "", nil }
func (stubHarness) HookScript(harness.HookKind) ([]byte, error)              { return nil, nil }
func (stubHarness) IsHookScript([]byte) bool                                 { return false }
func (stubHarness) PromptSection(promptkind.Kind, bool) (string, error)      { return "", nil }
func (stubHarness) HasQuestionTool() bool                                    { return false }
func (stubHarness) FindProcess([]harness.Process) (int, bool)                { return 0, false }
func (stubHarness) IsSessionProcess(harness.Process, string) bool            { return false }
func (stubHarness) ParseHook(harness.HookKind, []byte) (harness.HookData, error) {
	return harness.HookData{}, nil
}
func (stubHarness) RefuseStop(stdin []byte, reason string) ([]byte, bool, error) {
	return nil, false, nil
}
func (stubHarness) CompactAtEnv(int) (string, string, bool) { return "", "", false }

func init() {
	harness.Register("stub-harness", stubHarness{name: "stub-harness"})
}

func TestLoadValidProfiles(t *testing.T) {
	for _, path := range []string{"../../examples/personal/profile.yaml", "../../examples/child.yaml", "../../examples/settings/profile.yaml", "testdata/full.yaml"} {
		t.Run(path, func(t *testing.T) {
			p, err := Load(path)
			if err != nil {
				t.Fatal(err)
			}
			if p.Path != path {
				t.Errorf("Path = %q, want %q", p.Path, path)
			}
		})
	}
}

func TestStatusOrderIsKept(t *testing.T) {
	p, err := Load("testdata/full.yaml")
	if err != nil {
		t.Fatal(err)
	}
	w := p.Workflows["delivery"]
	want := []string{"new", "in-planning", "in-development", "in-review", "in-testing",
		"human-review", "ready", "done", "awaiting-decision", "awaiting-env"}
	if !slices.Equal(w.Order, want) {
		t.Errorf("Order = %v, want %v", w.Order, want)
	}
	if w.Initial != "new" {
		t.Errorf("Initial = %q, want the first status", w.Initial)
	}
}

func TestRestrictAcceptsScalarAndList(t *testing.T) {
	p, err := Load("testdata/full.yaml")
	if err != nil {
		t.Fatal(err)
	}
	cands := p.Workflows["delivery"].ManualFrom("new", "in-planning")
	if len(cands) != 1 || !slices.Equal(cands[0].Restrict, []string{"coordinator"}) {
		t.Errorf("scalar restrict = %v", cands)
	}
	p, err = Load("../../examples/personal/profile.yaml")
	if err != nil {
		t.Fatal(err)
	}
	cands = p.Workflows["delivery"].ManualFrom("new", "in-progress")
	if len(cands) != 1 || !slices.Equal(cands[0].Restrict, []string{"coordinator", "human"}) {
		t.Errorf("list restrict = %v", cands)
	}
}

func TestNeedsAndExcerptParse(t *testing.T) {
	p, err := Load("testdata/full.yaml")
	if err != nil {
		t.Fatal(err)
	}
	st := p.Workflows["delivery"].Statuses["human-review"]
	if st.Needs != "Review the PR and merge it, or send it back with a note." {
		t.Errorf("Needs = %q", st.Needs)
	}
	if st.Excerpt != ExcerptNote {
		t.Errorf("Excerpt = %q, want %q", st.Excerpt, ExcerptNote)
	}
	if p.Workflows["delivery"].Statuses["new"].Excerpt != "" {
		t.Error("a status with no excerpt: must parse to the empty string")
	}
}

func TestTransitionsMapFormNamesAndOrder(t *testing.T) {
	p, err := Load("testdata/full.yaml")
	if err != nil {
		t.Fatal(err)
	}
	w := p.Workflows["delivery"]
	if w.Transitions.Legacy {
		t.Error("Legacy must be false for the map form")
	}
	tr, ok := w.Transitions.ByName["propose"]
	if !ok {
		t.Fatal(`no transition named "propose"`)
	}
	if tr.Name != "propose" || tr.From != "new" || tr.To != "in-planning" {
		t.Errorf("propose = %+v", tr)
	}
	approve, ok := w.Transitions.ByName["approve-on-review"]
	if !ok || approve.Order == nil || *approve.Order != 1 {
		t.Fatalf("approve-on-review = %+v, ok=%v", approve, ok)
	}
	sendBack, ok := w.Transitions.ByName["send-back-on-review"]
	if !ok || sendBack.Order == nil || *sendBack.Order != 2 {
		t.Fatalf("send-back-on-review = %+v, ok=%v", sendBack, ok)
	}
	finish, ok := w.Transitions.ByName["finish"]
	if !ok || finish.EffectiveOrder() != defaultTransitionOrder {
		t.Errorf("finish with no order: field must default to %d, got %+v", defaultTransitionOrder, finish)
	}
}

func TestLegacyListFormGeneratesNamesAndOrder(t *testing.T) {
	p, err := Parse([]byte(base))
	if err != nil {
		t.Fatal(err)
	}
	w := p.Workflows["w"]
	if !w.Transitions.Legacy {
		t.Error("Legacy must be true for the deprecated list form")
	}
	tr, ok := w.Transitions.ByName["new-to-done"]
	if !ok {
		t.Fatalf(`no generated name "new-to-done"; have %v`, w.Transitions.Order)
	}
	if tr.Name != "new-to-done" || tr.Order == nil || *tr.Order != 1 {
		t.Errorf("new-to-done = %+v", tr)
	}
	if got := p.LegacyWorkflows(); !slices.Equal(got, []string{"w"}) {
		t.Errorf("LegacyWorkflows() = %v, want [w]", got)
	}
}

func TestLegacyWorkflowsIsEmptyForTheMapForm(t *testing.T) {
	p, err := Load("testdata/full.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if got := p.LegacyWorkflows(); len(got) != 0 {
		t.Errorf("LegacyWorkflows() = %v, want none", got)
	}
}

// duplicateTriggerBase declares two transitions from review to accepted,
// with the same on:, but different names: [Profile.Validate] must refuse
// this as a duplicate, since it is the same from, to and trigger.
const duplicateTriggerBase = `
profile: t
task_types: {feature: w}
triggers:
  merged: {probe: does-not-matter.sh}
workflows:
  w:
    statuses:
      review:   {category: active, owner: human}
      accepted: {category: done, final: true}
    transitions:
      accept-a: {from: review, to: accepted, on: merged}
      accept-b: {from: review, to: accepted, on: merged}
`

func TestDuplicateFromToTriggerRefused(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "does-not-matter.sh"), []byte("#!/bin/sh\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "profile.yaml")
	if err := os.WriteFile(path, []byte(duplicateTriggerBase), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := Load(path)
	if err == nil || !strings.Contains(err.Error(), "has the same from, to and trigger") {
		t.Errorf("err = %v, want a duplicate from/to/trigger error", err)
	}
}

// sameToDifferentTriggerBase gives review -> accepted two transitions: a
// manual one and one that fires on a trigger. They differ by trigger
// (a manual move then uses the manual one; see
// [TestManualFromExcludesTheTriggeredTransition]).
const sameToDifferentTriggerBase = `
profile: t
task_types: {feature: w}
triggers:
  merged: {probe: does-not-matter.sh}
workflows:
  w:
    statuses:
      review:   {category: active, owner: human}
      accepted: {category: done, final: true}
    transitions:
      accept:           {from: review, to: accepted, restrict: human}
      accept-on-merge:  {from: review, to: accepted, on: merged}
`

func sameToDifferentTriggerProfile(t *testing.T) *Profile {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "does-not-matter.sh"), []byte("#!/bin/sh\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "profile.yaml")
	if err := os.WriteFile(path, []byte(sameToDifferentTriggerBase), 0o644); err != nil {
		t.Fatal(err)
	}
	p, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestSameFromToDifferentTriggerIsNotADuplicate(t *testing.T) {
	sameToDifferentTriggerProfile(t) // Load must not fail
}

func TestManualFromExcludesTheTriggeredTransition(t *testing.T) {
	p := sameToDifferentTriggerProfile(t)
	w := p.Workflows["w"]
	cands := w.ManualFrom("review", "accepted")
	if len(cands) != 1 || cands[0].Name != "accept" {
		t.Errorf("ManualFrom(review, accepted) = %+v, want only the manual transition \"accept\"", cands)
	}
}

func TestManualFromIsEmptyWhenOnlyATriggeredTransitionExists(t *testing.T) {
	p, err := Load("../../examples/personal/profile.yaml")
	if err != nil {
		t.Fatal(err)
	}
	w := p.Workflows["delivery"]
	cands := w.ManualFrom("review", "done")
	if len(cands) != 0 {
		t.Errorf("ManualFrom(review, done) = %+v, want none: the only transition there fires on a trigger", cands)
	}
}

func TestTriggeredFromOrdersByOrderThenName(t *testing.T) {
	const src = `
profile: t
task_types: {feature: w}
triggers:
  a: {probe: a.sh}
  b: {probe: b.sh}
workflows:
  w:
    statuses:
      review: {category: active, owner: human}
      x:      {category: done, final: true}
      y:      {category: done, final: true}
    transitions:
      to-y: {from: review, to: y, on: b}
      to-x: {from: review, to: x, on: a, order: 1}
`
	dir := t.TempDir()
	for _, name := range []string{"a.sh", "b.sh"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\nexit 1\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	path := filepath.Join(dir, "profile.yaml")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	p, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	w := p.Workflows["w"]
	got := w.TriggeredFrom("review")
	if len(got) != 2 || got[0].Name != "to-x" || got[1].Name != "to-y" {
		t.Fatalf("TriggeredFrom(review) = %v, want [to-x (order 1), to-y (default order, name breaks the tie)]", got)
	}

	// Two default-order transitions: the name breaks the tie.
	src2 := strings.Replace(src, "on: a, order: 1", "on: a", 1)
	if err := os.WriteFile(path, []byte(src2), 0o644); err != nil {
		t.Fatal(err)
	}
	p, err = Load(path)
	if err != nil {
		t.Fatal(err)
	}
	got = p.Workflows["w"].TriggeredFrom("review")
	if len(got) != 2 || got[0].Name != "to-x" || got[1].Name != "to-y" {
		t.Fatalf("TriggeredFrom(review), same order = %v, want [to-x, to-y] (alphabetical)", got)
	}
}

const base = `
profile: t
agents: {dev: {model: sonnet}}
task_types: {feature: w}
workflows:
  w:
    statuses:
      new:  {category: todo, owner: dev}
      done: {category: done, final: true}
    transitions:
      - {from: new, to: done, restrict: dev}
`

// baseMap is [base], with transitions: in the current map form: a name
// pattern violation can only be tested this way, since a transition from
// the deprecated list form always gets a generated, already-valid name.
const baseMap = `
profile: t
agents: {dev: {model: sonnet}}
task_types: {feature: w}
workflows:
  w:
    statuses:
      new:  {category: todo, owner: dev}
      done: {category: done, final: true}
    transitions:
      finish: {from: new, to: done, restrict: dev}
`

// baseFor returns [baseMap] for a test case that targets a transition name,
// [base] (the deprecated list form) otherwise, so most cases keep exercising
// the form most profiles still use.
func baseFor(from string) string {
	if strings.Contains(from, "finish:") {
		return baseMap
	}
	return base
}

func TestInvalidProfiles(t *testing.T) {
	cases := []struct {
		name, from, to, want string
	}{
		{"typo in a field", "restrict: dev}", "restrict: dev, validat: []}", "field validat not found"},
		{"unknown status", "to: done,", "to: finished,", `status "finished" does not exist`},
		{"unknown category", "category: todo", "category: waiting", `category "waiting" is not known`},
		{"final without done", "{category: done, final: true}", "{category: done}", "final if and only if"},
		{"unknown actor", "restrict: dev}", "restrict: tester}", `restrict "tester"`},
		{"unknown owner", "owner: dev}", "owner: tester}", `owner "tester"`},
		{"two validator keys", "restrict: dev}", "restrict: dev, validate: [{blockers: done, check: x}]}", "exactly one"},
		{"unknown repo-check", "restrict: dev}", "restrict: dev, validate: [repo-check: yes-please]}", `repo-check "yes-please"`},
		{"unknown approval", "restrict: dev}", "restrict: dev, validate: [approval: robot]}", `approval "robot"`},
		{"missing workflow", "feature: w}", "feature: nope}", `workflow "nope" does not exist`},
		{"unknown resource", "owner: dev}", "owner: dev, holds: [env]}", `resource "env"`},
		{"unknown action", "restrict: dev}", "restrict: dev, actions: [nope.action]}", `action "nope.action" is not known`},
		{"agent.spawn not last", "restrict: dev}", "restrict: dev, actions: [agent.spawn, worktree.create]}", "agent.spawn must be the last action"},
		{"interrupt not frozen", "category: todo, owner: dev}", "category: todo, owner: dev, interrupt: decision}", "category frozen"},
		{"no restrict and no on", "restrict: dev}", "}", "no restrict and no on"},
		{"reserved agent name", "agents: {dev:", "agents: {system: {model: x}, dev:", "reserved"},
		{"unknown harness", "profile: t", "profile: t\nharness: not-a-harness", `harness: "not-a-harness" is not known`},
		{"unknown agent harness", "model: sonnet}}", "model: sonnet, harness: not-a-harness}}", `harness "not-a-harness" is not known`},
		{"unknown excerpt", "owner: dev}", "owner: dev, excerpt: comment}", `excerpt "comment"`},
		{"limit below 1", "model: sonnet}}", "model: sonnet, limit: 0}}", "limit must be 1 or more"},
		{"compact_at below 1", "model: sonnet}}", "model: sonnet, compact_at: 0}}", "compact_at must be a whole number from 1 to 100"},
		{"compact_at above 100", "model: sonnet}}", "model: sonnet, compact_at: 101}}", "compact_at must be a whole number from 1 to 100"},
		{"stale_after not a duration", "model: sonnet}}", "model: sonnet, stale_after: soon}}", "into time.Duration"},
		{"stale_after zero", "model: sonnet}}", "model: sonnet, stale_after: 0s}}", "stale_after must be a duration above zero"},
		{"unknown scope", "model: sonnet}}", "model: sonnet, scope: whenever}}", `scope "whenever" is not known`},
		{"unknown cwd", "model: sonnet}}", "model: sonnet, cwd: everywhere}}", `cwd "everywhere" is not known`},
		{"unknown questions", "model: sonnet}}", "model: sonnet, questions: shout}}", `agents.dev: questions "shout" is not known`},
		{"undeclared trigger", "restrict: dev}", "restrict: dev, on: ghost}", `on "ghost" is not a declared trigger`},
		{"bad transition name", "finish:", "Finish:", "a transition name must be lower case, digits or hyphens"},
		{"declared action shadows a built-in", "profile: t", "profile: t\nactions: {branch.create: {run: x.sh}}", "already a built-in action name"},
		{"declared action with empty run", "profile: t", "profile: t\nactions: {notify: {}}", "actions.notify: run is empty"},
		{"unknown adopt restrict actor", "profile: t", "profile: t\nproject: {adopt: {restrict: [ghost]}}", `project.adopt.restrict: "ghost"`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			src := baseFor(c.from)
			replaced := strings.Replace(src, c.from, c.to, 1)
			if replaced == src {
				t.Fatalf("the replacement %q did not match", c.from)
			}
			_, err := Parse([]byte(replaced))
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("error = %v, want it to contain %q", err, c.want)
			}
		})
	}
}

// TestKeepsWindowQuestionsDefaultsToBoard proves that an agent type with no
// questions: field, or with questions: board, loses its in-window question
// tool like every type did before ACS-95, and that only questions: window
// keeps it.
func TestKeepsWindowQuestionsDefaultsToBoard(t *testing.T) {
	src := strings.Replace(base, "agents: {dev: {model: sonnet}}", "agents: {dev: {model: sonnet}, partner: {model: sonnet, questions: window}, boarded: {model: sonnet, questions: board}}", 1)
	p, err := Parse([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	if p.Agents["dev"].KeepsWindowQuestions() {
		t.Error("an agent type with no questions: field must not keep the in-window question tool")
	}
	if p.Agents["boarded"].KeepsWindowQuestions() {
		t.Error("questions: board must not keep the in-window question tool")
	}
	if !p.Agents["partner"].KeepsWindowQuestions() {
		t.Error("questions: window must keep the in-window question tool")
	}
}

// TestAdoptRestrictDefaultsToHuman proves that a profile with no
// project.adopt.restrict field restricts `acs adopt` to a human alone.
func TestAdoptRestrictDefaultsToHuman(t *testing.T) {
	p, err := Parse([]byte(base))
	if err != nil {
		t.Fatal(err)
	}
	if got := p.AdoptRestrict(); !slices.Equal(got, Actors{ActorHuman}) {
		t.Errorf("AdoptRestrict() = %v, want [%s]", got, ActorHuman)
	}
}

// TestAdoptRestrictReadsTheProfilesOwnList proves that a declared
// project.adopt.restrict list overrides the default.
func TestAdoptRestrictReadsTheProfilesOwnList(t *testing.T) {
	src := strings.Replace(base, "profile: t", "profile: t\nproject: {adopt: {restrict: [dev, human]}}", 1)
	p, err := Parse([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	if got := p.AdoptRestrict(); !slices.Equal(got, Actors{"dev", ActorHuman}) {
		t.Errorf("AdoptRestrict() = %v, want [dev, %s]", got, ActorHuman)
	}
}

func TestHarnessNameDefaultsToTheRegistryDefault(t *testing.T) {
	p, err := Parse([]byte(base))
	if err != nil {
		t.Fatal(err)
	}
	if p.HarnessName() != claudecode.Name {
		t.Errorf("HarnessName() = %q, want %q", p.HarnessName(), claudecode.Name)
	}
	if p.AgentHarnessName("dev") != claudecode.Name {
		t.Errorf("AgentHarnessName(dev) = %q, want %q", p.AgentHarnessName("dev"), claudecode.Name)
	}
}

func TestProfileLevelHarnessAppliesToEveryAgent(t *testing.T) {
	src := strings.Replace(base, "profile: t", "profile: t\nharness: stub-harness", 1)
	p, err := Parse([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	if p.HarnessName() != "stub-harness" {
		t.Errorf("HarnessName() = %q, want %q", p.HarnessName(), "stub-harness")
	}
	if p.AgentHarnessName("dev") != "stub-harness" {
		t.Errorf("AgentHarnessName(dev) = %q, want the profile's harness", p.AgentHarnessName("dev"))
	}
}

func TestAgentLevelHarnessOverridesTheProfile(t *testing.T) {
	src := strings.Replace(base, "agents: {dev: {model: sonnet}}", "agents: {dev: {model: sonnet, harness: stub-harness}}", 1)
	p, err := Parse([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	if p.HarnessName() != claudecode.Name {
		t.Errorf("HarnessName() = %q, want the registry default, unaffected by the agent's own harness", p.HarnessName())
	}
	if p.AgentHarnessName("dev") != "stub-harness" {
		t.Errorf("AgentHarnessName(dev) = %q, want %q", p.AgentHarnessName("dev"), "stub-harness")
	}
}

func TestAgentScopeDefaultsToTask(t *testing.T) {
	p, err := Parse([]byte(base))
	if err != nil {
		t.Fatal(err)
	}
	if p.Agents["dev"].IsProjectScope() {
		t.Error("an agent type with no scope field must not be project-scope")
	}
	if want := []string{"dev"}; !slices.Equal(p.TaskScopeAgentNames(), want) {
		t.Errorf("TaskScopeAgentNames() = %v, want %v", p.TaskScopeAgentNames(), want)
	}
}

func TestAgentScopeProjectExcludesItFromTaskScopeAgentNames(t *testing.T) {
	src := strings.Replace(base, "agents: {dev: {model: sonnet}}",
		"agents: {dev: {model: sonnet}, coord: {model: opus, scope: project}}", 1)
	p, err := Parse([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	if !p.Agents["coord"].IsProjectScope() {
		t.Error("scope: project must make IsProjectScope true")
	}
	if want := []string{"dev"}; !slices.Equal(p.TaskScopeAgentNames(), want) {
		t.Errorf("TaskScopeAgentNames() = %v, want %v (coord is project-scope)", p.TaskScopeAgentNames(), want)
	}
}

// TestProjectScopeAgentOrderPutsCoordinatorFirst proves ACS-124's ordering:
// architect sorts before coordinator alphabetically, but the dashboard's
// header must always show the coordinator's own button first.
func TestProjectScopeAgentOrderPutsCoordinatorFirst(t *testing.T) {
	src := strings.Replace(base, "agents: {dev: {model: sonnet}}",
		"agents: {dev: {model: sonnet}, architect: {model: opus, scope: project}, coordinator: {model: opus, scope: project}}", 1)
	p, err := Parse([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"coordinator", "architect"}
	if got := p.ProjectScopeAgentOrder(); !slices.Equal(got, want) {
		t.Errorf("ProjectScopeAgentOrder() = %v, want %v", got, want)
	}
}

func TestAgentCwdModeDefaultsToTask(t *testing.T) {
	p, err := Parse([]byte(base))
	if err != nil {
		t.Fatal(err)
	}
	if got := p.Agents["dev"].CwdMode(); got != CwdTask {
		t.Errorf("CwdMode() = %q, want %q for an agent type with no cwd field", got, CwdTask)
	}
}

func TestAgentCwdRootParses(t *testing.T) {
	src := strings.Replace(base, "agents: {dev: {model: sonnet}}",
		"agents: {dev: {model: sonnet, cwd: root}}", 1)
	p, err := Parse([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	if got := p.Agents["dev"].CwdMode(); got != CwdRoot {
		t.Errorf("CwdMode() = %q, want %q", got, CwdRoot)
	}
}

func TestAgentWatchDefaultsToFalse(t *testing.T) {
	p, err := Parse([]byte(base))
	if err != nil {
		t.Fatal(err)
	}
	if p.Agents["dev"].Watch {
		t.Error("an agent type with no watch field must not watch")
	}
}

func TestAgentWatchParses(t *testing.T) {
	src := strings.Replace(base, "agents: {dev: {model: sonnet}}",
		"agents: {dev: {model: sonnet, watch: true}}", 1)
	p, err := Parse([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	if !p.Agents["dev"].Watch {
		t.Error("watch: true must set Agent.Watch")
	}
}

func TestDuplicateInterruptKind(t *testing.T) {
	src := strings.Replace(base, "done: {category: done, final: true}",
		"done: {category: done, final: true}\n      a: {category: frozen, interrupt: decision}\n      b: {category: frozen, interrupt: decision}", 1)
	_, err := Parse([]byte(src))
	if err == nil || !strings.Contains(err.Error(), "already used") {
		t.Errorf("error = %v, want a duplicate interrupt error", err)
	}
}

func TestMermaid(t *testing.T) {
	p, err := Load("testdata/full.yaml")
	if err != nil {
		t.Fatal(err)
	}
	m := p.Workflows["delivery"].Mermaid()
	for _, want := range []string{
		"stateDiagram-v2",
		"[*] --> new",
		"new --> in_planning : propose: coordinator [approval]",
		"human_review --> ready : approve-on-review: on approved",
		"done --> [*]",
	} {
		if !strings.Contains(m, want) {
			t.Errorf("the diagram has no %q:\n%s", want, m)
		}
	}
}

func TestAgentPromptPath(t *testing.T) {
	p, err := Load("testdata/full.yaml")
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Dir(p.Path)
	if got, err := p.AgentPromptPath("developer"); err != nil || got != filepath.Join(dir, "agents/developer.md") {
		t.Errorf("default path: got %q, %v", got, err)
	}
	if got, err := p.AgentPromptPath("planner"); err != nil || got != filepath.Join(dir, "agents/planner.md") {
		t.Errorf("agent.prompt override: got %q, %v", got, err)
	}
	if _, err := p.AgentPromptPath("tester2"); err == nil || !strings.Contains(err.Error(), "not an agent type") {
		t.Errorf("unknown agent type: err = %v", err)
	}
	if _, err := p.AgentPromptPath(""); err == nil || !strings.Contains(err.Error(), "no owner") {
		t.Errorf("no owner: err = %v", err)
	}
}

func TestActivityPath(t *testing.T) {
	p, err := Load("testdata/full.yaml")
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Dir(p.Path)
	w := p.Workflows["delivery"]

	path, explicit := p.ActivityPath("in-review", w.Statuses["in-review"])
	if !explicit || path != filepath.Join(dir, "activities/review/SKILL.md") {
		t.Errorf("status.activity override: got %q, %v", path, explicit)
	}
	path, explicit = p.ActivityPath("in-development", w.Statuses["in-development"])
	if explicit || path != filepath.Join(dir, "activities/in-development/SKILL.md") {
		t.Errorf("default path: got %q, %v", path, explicit)
	}
}

func TestTriggerProbePath(t *testing.T) {
	p, err := Load("testdata/full.yaml")
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Dir(p.Path)
	if got, err := p.TriggerProbePath("approved"); err != nil || got != filepath.Join(dir, "triggers/approved.sh") {
		t.Errorf("TriggerProbePath(approved) = %q, %v", got, err)
	}
	if _, err := p.TriggerProbePath("ghost"); err == nil || !strings.Contains(err.Error(), "not a declared trigger") {
		t.Errorf("unknown trigger: err = %v", err)
	}
	if got := p.TriggerNames(); !slices.Equal(got, []string{"approved", "changes-requested"}) {
		t.Errorf("TriggerNames() = %v", got)
	}
}

func TestActionScriptPath(t *testing.T) {
	p, err := Load("testdata/full.yaml")
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Dir(p.Path)
	if got, err := p.ActionScriptPath("notify-tracker"); err != nil || got != filepath.Join(dir, "actions/notify-tracker.sh") {
		t.Errorf("ActionScriptPath(notify-tracker) = %q, %v", got, err)
	}
	if _, err := p.ActionScriptPath("ghost"); err == nil || !strings.Contains(err.Error(), "not a declared action") {
		t.Errorf("unknown action: err = %v", err)
	}
	want := append(slices.Clone(KnownActions), "notify-tracker")
	slices.Sort(want)
	if got := p.ActionNames(); !slices.Equal(got, want) {
		t.Errorf("ActionNames() = %v, want %v", got, want)
	}
}

func TestCheckCommand(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "check.sh"), []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	p := &Profile{Path: filepath.Join(dir, "profile.yaml")}

	if got, want := p.CheckCommand(dir, "check.sh"), filepath.Join(dir, "check.sh"); got != want {
		t.Errorf("a script beside the profile: got %q, want %q", got, want)
	}
	if got, want := p.CheckCommand(dir, "check.sh --flag"), filepath.Join(dir, "check.sh")+" --flag"; got != want {
		t.Errorf("a script with arguments: got %q, want %q", got, want)
	}
	if got, want := p.CheckCommand(dir, "make check"), "make check"; got != want {
		t.Errorf("a plain shell command whose first word is not a file: got %q, want %q", got, want)
	}
	if got, want := p.CheckCommand(dir, ""), ""; got != want {
		t.Errorf("an empty command: got %q, want %q", got, want)
	}
}

func TestOnRefusesATriggerWithAMissingProbe(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "profile.yaml")
	src := strings.Replace(base, "profile: t", "profile: t\ntriggers: {ghost: {probe: no-such-probe.sh}}", 1)
	src = strings.Replace(src, "restrict: dev}", "restrict: dev, on: ghost}", 1)
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := Load(path)
	if err == nil || !strings.Contains(err.Error(), "does not exist") || !strings.Contains(err.Error(), "no-such-probe.sh") {
		t.Errorf("err = %v, want it to name the missing probe file", err)
	}

	// The same trigger, with its probe file present, must load.
	if err := os.WriteFile(filepath.Join(dir, "no-such-probe.sh"), []byte("#!/bin/sh\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err != nil {
		t.Errorf("err = %v, want the profile to load once the probe file exists", err)
	}
}

// TestDeclaredActionScriptMustExist mirrors
// [TestOnRefusesATriggerWithAMissingProbe] for a declared action: a
// transition's actions: list naming a declared action whose script does not
// exist is a profile error, resolved the same way a trigger's probe is.
func TestDeclaredActionScriptMustExist(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "profile.yaml")
	src := strings.Replace(base, "profile: t", "profile: t\nactions: {notify: {run: no-such-script.sh}}", 1)
	src = strings.Replace(src, "restrict: dev}", "restrict: dev, actions: [notify]}", 1)
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := Load(path)
	if err == nil || !strings.Contains(err.Error(), "does not exist") || !strings.Contains(err.Error(), "no-such-script.sh") {
		t.Errorf("err = %v, want it to name the missing script file", err)
	}

	// The same declared action, with its script present, must load.
	if err := os.WriteFile(filepath.Join(dir, "no-such-script.sh"), []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err != nil {
		t.Errorf("err = %v, want the profile to load once the script file exists", err)
	}
}

func TestResolve(t *testing.T) {
	home, _ := os.UserHomeDir()
	cases := map[string]string{
		"profile.yaml":      "/root/profile.yaml",
		"profiles/p/x.yaml": "/root/profiles/p/x.yaml",
		"/abs/profile.yaml": "/abs/profile.yaml",
		"~/p/profile.yaml":  home + "/p/profile.yaml",
		"personal":          home + "/.config/acs/profiles/personal/profile.yaml",
	}
	for ref, want := range cases {
		got, err := Resolve("/root", ref)
		if err != nil || got != want {
			t.Errorf("Resolve(%q) = %q, %v; want %q", ref, got, err, want)
		}
	}
}

func TestNullWorkflowAndDuplicateTransitions(t *testing.T) {
	if _, err := Parse([]byte("profile: t\ntask_types: {f: w}\nworkflows: {w: }\n")); err == nil || !strings.Contains(err.Error(), "empty") {
		t.Errorf("null workflow: err = %v", err)
	}
	dup := strings.Replace(base, "      - {from: new, to: done, restrict: dev}",
		"      - {from: new, to: done, restrict: dev}\n      - {from: new, to: done, restrict: human}", 1)
	if _, err := Parse([]byte(dup)); err == nil || !strings.Contains(err.Error(), "has the same from, to and trigger") {
		t.Errorf("duplicate transition: err = %v", err)
	}
}

func TestStaleAfterParsesAndDefaults(t *testing.T) {
	src := strings.Replace(base, "agents: {dev: {model: sonnet}}", "agents: {dev: {model: sonnet}, slow: {model: sonnet, stale_after: 90m}}", 1)
	p, err := Parse([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	if got := p.Agents["dev"].StaleAfterOrDefault(); got != DefaultStaleAfter {
		t.Errorf("no stale_after: got %s, want %s", got, DefaultStaleAfter)
	}
	if got := p.Agents["slow"].StaleAfterOrDefault(); got != 90*time.Minute {
		t.Errorf("stale_after: 90m: got %s", got)
	}
}

func (stubHarness) RefuseToolCall(string) ([]byte, error) {
	return nil, harness.ErrToolRefusalNotSupported
}
