package profile

import (
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"
)

const limitsBase = `
profile: base
agents:
  developer: {model: sonnet, limit: 2}
task_types: {feature: delivery, ops: operations}
workflows:
  delivery:
    statuses:
      new:               {category: todo,   owner: coordinator}
      building:          {category: active, owner: developer}
      checking:          {category: active, owner: human}
      awaiting-decision: {category: frozen, interrupt: decision}
      done:              {category: done,   final: true}
    transitions:
      start: {from: new, to: building, restrict: coordinator}
  operations:
    statuses:
      new:     {category: todo,   owner: coordinator}
      rollout: {category: active, owner: developer}
      done:    {category: done,   final: true}
    transitions:
      start: {from: new, to: rollout, restrict: coordinator}
`

func TestLimitsAreRefused(t *testing.T) {
	cases := []struct {
		name  string
		limit string
		want  string
	}{
		{"unknown workflow", "{max: 1, statuses: {nowhere: [building]}}", `limits.l: workflow "nowhere" does not exist`},
		{"unknown status", "{max: 1, statuses: {delivery: [nowhere]}}", `limits.l: status "nowhere" does not exist in workflow delivery`},
		{"interrupt", "{max: 1, statuses: {delivery: [awaiting-decision]}}", `limits.l: status "awaiting-decision" of workflow delivery is an interrupt`},
		{"final", "{max: 1, statuses: {delivery: [done]}}", `limits.l: status "done" of workflow delivery is final`},
		{"max under 1", "{max: 0, statuses: {delivery: [building]}}", "limits.l: max must be a whole number, 1 or more"},
		{"no max", "{statuses: {delivery: [building]}}", "limits.l: max must be a whole number, 1 or more"},
		{"max not a whole number", "{max: 1.5, statuses: {delivery: [building]}}", "limits.l: max must be a whole number, 1 or more"},
		{"max in quotes", `{max: "2", statuses: {delivery: [building]}}`, "limits.l: max must be a whole number, 1 or more"},
		{"no status", "{max: 1}", "limits.l: names no status"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := Parse([]byte(limitsBase + "limits:\n  l: " + c.limit + "\n"))
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("err = %v, want it to contain %q", err, c.want)
			}
		})
	}
}

func TestLimitMaxCanComeFromAYAMLAlias(t *testing.T) {
	for name, limits := range map[string]string{
		"the max":         "  a: {max: &n 2, statuses: {delivery: [building]}}\n  b: {max: *n, statuses: {delivery: [checking]}}\n",
		"the whole entry": "  a: &a {max: 2, statuses: {delivery: [building]}}\n  b: *a\n",
		"a merge key":     "  a: &a {max: 2, statuses: {delivery: [building]}}\n  b: {<<: *a}\n",
	} {
		t.Run(name, func(t *testing.T) {
			p, err := Parse([]byte(limitsBase + "limits:\n" + limits))
			if err != nil {
				t.Fatal(err)
			}
			if got := p.Limits["b"].Max; got != 2 {
				t.Errorf("max of b = %d, want 2", got)
			}
		})
	}
}

func TestLimitsMergeByNameOverTwoLevels(t *testing.T) {
	sandboxHome(t)
	dir := t.TempDir()
	parentPath := filepath.Join(dir, "base.yaml")
	writeProfile(t, parentPath, limitsBase+`
limits:
  in-flight: {max: 8, statuses: {delivery: [building, checking]}}
  rollouts:  {max: 1, statuses: {operations: [rollout]}}
`)
	childPath := filepath.Join(dir, "child.yaml")
	writeProfile(t, childPath, `
extends: base
profile: child
limits:
  in-flight: {max: 3, statuses: {operations: [rollout]}}
`)

	p, err := Load(childPath)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]Limit{
		"in-flight": {Max: 3, Statuses: map[string][]string{"delivery": {"building", "checking"}, "operations": {"rollout"}}},
		"rollouts":  {Max: 1, Statuses: map[string][]string{"operations": {"rollout"}}},
	}
	if !reflect.DeepEqual(p.Limits, want) {
		t.Errorf("Limits = %+v, want %+v", p.Limits, want)
	}
	out, err := p.MergedYAML(true)
	if err != nil {
		t.Fatal(err)
	}
	for name, from := range map[string]string{"in-flight": childPath, "rollouts": parentPath} {
		line := regexp.MustCompile(`(?m)^ +` + name + `: .*# from ` + regexp.QuoteMeta(from) + `$`)
		if !line.Match(out) {
			t.Errorf("MergedYAML(true) does not mark %s with %s:\n%s", name, from, out)
		}
	}
}

func TestStatusEntryNamesTheLimitsOfItsStatus(t *testing.T) {
	p, err := Parse([]byte(limitsBase + `
limits:
  in-flight: {max: 8, statuses: {delivery: [building, checking]}}
  shared:    {max: 2, statuses: {delivery: [building], operations: [rollout]}}
`))
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct{ status, want string }{
		{"building", "Owner: developer. developer's limit: 2 at a time." +
			" limit in-flight: 8 at a time, over building, checking." +
			" limit shared: 2 at a time, over delivery: building; operations: rollout.\n"},
		{"checking", "Owner: human. limit in-flight: 8 at a time, over building, checking.\n"},
		{"new", "Owner: coordinator.\n"},
	}
	for _, c := range cases {
		got, err := p.StatusEntry("delivery", c.status)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(got, c.want) {
			t.Errorf("StatusEntry(%s) = %q, want it to contain %q", c.status, got, c.want)
		}
	}
}
