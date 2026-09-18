package profile

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestLoadValidProfiles(t *testing.T) {
	for _, path := range []string{"../../examples/personal/profile.yaml", "testdata/full.yaml"} {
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
	tr, ok := p.Workflows["delivery"].Find("new", "in-planning")
	if !ok || !slices.Equal(tr.Restrict, []string{"coordinator"}) {
		t.Errorf("scalar restrict = %v", tr.Restrict)
	}
	p, err = Load("../../examples/personal/profile.yaml")
	if err != nil {
		t.Fatal(err)
	}
	tr, ok = p.Workflows["delivery"].Find("new", "in-progress")
	if !ok || !slices.Equal(tr.Restrict, []string{"coordinator", "human"}) {
		t.Errorf("list restrict = %v", tr.Restrict)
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
		{"unknown approval", "restrict: dev}", "restrict: dev, validate: [approval: robot]}", `approval "robot"`},
		{"missing workflow", "feature: w}", "feature: nope}", `workflow "nope" does not exist`},
		{"unknown resource", "owner: dev}", "owner: dev, holds: [env]}", `resource "env"`},
		{"interrupt not frozen", "category: todo, owner: dev}", "category: todo, owner: dev, interrupt: decision}", "category frozen"},
		{"no restrict and no on", "restrict: dev}", "}", "no restrict and no on"},
		{"reserved agent name", "agents: {dev:", "agents: {system: {model: x}, dev:", "reserved"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			src := strings.Replace(base, c.from, c.to, 1)
			if src == base {
				t.Fatalf("the replacement %q did not match", c.from)
			}
			_, err := Parse([]byte(src))
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("error = %v, want it to contain %q", err, c.want)
			}
		})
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
		"new --> in_planning : coordinator [approval]",
		"human_review --> ready : on github.review.approved",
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
	if _, err := Parse([]byte(dup)); err == nil || !strings.Contains(err.Error(), "same statuses") {
		t.Errorf("duplicate transition: err = %v", err)
	}
}
