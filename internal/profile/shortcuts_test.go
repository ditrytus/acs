package profile

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const shortcutsBase = `
profile: base
agents:
  developer: {model: sonnet}
task_types: {feature: delivery}
workflows:
  delivery:
    statuses:
      new:    {category: todo,   owner: coordinator, shortcuts: [start, drop]}
      review: {category: active, owner: human}
      done:   {category: done,   final: true}
    transitions:
      start:  {from: new, to: review, restrict: human}
      drop:   {from: new, to: done, restrict: human}
      accept: {from: review, to: done, restrict: human}
`

func TestShortcutMustLeaveItsStatus(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"accept", "gone"} {
		_, err := Parse([]byte(strings.Replace(shortcutsBase, "[start, drop]", "[start, "+name+"]", 1)))
		want := `workflows.delivery: statuses.new: shortcuts: "` + name + `" is not a transition from new`
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("shortcut %s: error = %v, want %q", name, err, want)
		}
	}
}

func TestChildSetsTheShortcutsOfAStatus(t *testing.T) {
	sandboxHome(t)
	dir := t.TempDir()
	parent := filepath.Join(dir, "base.yaml")
	writeProfile(t, parent, shortcutsBase)
	cases := []struct {
		name   string
		status string
		want   []string
		from   string
	}{
		{"replaced", "new: {shortcuts: [drop]}", []string{"drop"}, "child"},
		{"emptied", "new: {shortcuts: []}", []string{}, "child"},
		{"removed", "new: {shortcuts: null}", nil, ""},
		{"inherited past another key", "new: {owner: human}", []string{"start", "drop"}, "base"},
		{"added", "review: {shortcuts: [accept]}", []string{"accept"}, "child"},
	}
	for _, c := range cases {
		child := filepath.Join(dir, "child.yaml")
		writeProfile(t, child, "extends: base\nworkflows:\n  delivery:\n    statuses:\n      "+c.status+"\n")
		p, err := Load(child)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		status, _, _ := strings.Cut(c.status, ":")
		got := p.Workflows["delivery"].Statuses[status].Shortcuts
		if !slices.Equal(got, c.want) || (got == nil) != (c.want == nil) {
			t.Errorf("%s: shortcuts = %#v, want %#v", c.name, got, c.want)
		}
		out, err := p.MergedYAML(true)
		if err != nil {
			t.Fatal(err)
		}
		var lines []string
		for _, line := range strings.Split(string(out), "\n") {
			if !strings.HasPrefix(line, "extends:") {
				lines = append(lines, line)
			}
		}
		merged, err := Parse([]byte(strings.Join(lines, "\n")))
		if err != nil {
			t.Fatalf("%s: the merged profile does not parse: %v\n%s", c.name, err, out)
		}
		if again := merged.Workflows["delivery"].Statuses[status].Shortcuts; !slices.Equal(again, c.want) || (again == nil) != (c.want == nil) {
			t.Errorf("%s: shortcuts of the printed profile = %#v, want %#v\n%s", c.name, again, c.want, out)
		}
		var marked []string
		for _, line := range lines {
			if entry, from, ok := strings.Cut(line, " # from "); ok && strings.HasPrefix(strings.TrimSpace(entry), "shortcuts:") {
				marked = append(marked, filepath.Base(from))
			}
		}
		if c.from != "" && !slices.Contains(marked, c.from+".yaml") {
			t.Errorf("%s: the shortcuts are marked %v, want %s.yaml\n%s", c.name, marked, c.from, out)
		}
	}
}

func TestRemovedStatusKeepsNoOriginOfItsShortcuts(t *testing.T) {
	sandboxHome(t)
	dir := t.TempDir()
	writeProfile(t, filepath.Join(dir, "base.yaml"), shortcutsBase)
	writeProfile(t, filepath.Join(dir, "gone.yaml"), `
extends: base
workflows:
  delivery:
    statuses:
      new: null
    transitions:
      start: null
      drop: null
`)
	child := filepath.Join(dir, "child.yaml")
	writeProfile(t, child, "extends: gone\nworkflows:\n  delivery:\n    statuses:\n      new: {category: todo, owner: human}\n")
	p, err := Load(child)
	if err != nil {
		t.Fatal(err)
	}
	if from, ok := p.Origin("workflows.delivery.statuses.new.shortcuts"); ok {
		t.Errorf("origin of the shortcuts = %s, want none", from)
	}
}
