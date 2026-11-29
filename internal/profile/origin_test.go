package profile

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestOriginOfABlockStyleEntryIsOnThatEntry(t *testing.T) {
	sandboxHome(t)
	dir := t.TempDir()
	parentPath := filepath.Join(dir, "base.yaml")
	writeProfile(t, parentPath, limitsBase+`
limits:
  in-flight:
    max: 8
    statuses:
      delivery: [building]
  reviews:
    max: 1
    statuses:
      delivery: [checking]
`)
	childPath := filepath.Join(dir, "child.yaml")
	writeProfile(t, childPath, `
extends: base
profile: child
description: |
  Two lines
  of text.
agents:
  developer:
    limit: 3
  qa:
    model: sonnet
workflows:
  delivery:
    was:
      - build
    statuses:
      checking:
        category: active
        owner: qa
limits:
  in-flight:
    max: 3
`)

	p, err := Load(childPath)
	if err != nil {
		t.Fatal(err)
	}
	out, err := p.MergedYAML(true)
	if err != nil {
		t.Fatal(err)
	}
	marked := map[string]string{}
	for _, line := range strings.Split(string(out), "\n") {
		if entry, from, ok := strings.Cut(line, " # from "); ok {
			name, _, _ := strings.Cut(strings.TrimSpace(entry), ":")
			marked[name] = from
		}
	}
	for name, want := range map[string]string{
		"description": childPath,
		"developer":   childPath,
		"qa":          childPath,
		"was":         childPath,
		"checking":    childPath,
		"in-flight":   childPath,
		"reviews":     parentPath,
	} {
		if marked[name] != want {
			t.Errorf("origin of %s = %q, want %q", name, marked[name], want)
		}
	}
	if t.Failed() {
		t.Log(string(out))
	}
}
