package main

import (
	"path/filepath"
	"strings"
	"testing"
)

// TestRunPromptGoldenFiles proves acceptance criterion 2 of ACS-65: `acs
// prompt --role ROLE` over examples/personal, the profile these CLI tests
// otherwise use, carries the real root prose — not the earlier skeleton —
// for the coordinator (a project-scope role) and for the developer (a
// task-scope role, examples/personal's only agent type besides the
// coordinator). examples/personal declares no agent prose of its own, so
// each composed prompt here is, past the harness section and the generated
// status entries, the root prose alone.
func TestRunPromptGoldenFiles(t *testing.T) {
	_, root := newWaitProject(t)

	for _, role := range []string{"coordinator", "developer"} {
		t.Run(role, func(t *testing.T) {
			out, err := captureStdout(t, func() error { return runPrompt(root, []string{"--role", role}) })
			if err != nil {
				t.Fatalf("runPrompt err = %v", err)
			}
			goldenCompare(t, filepath.Join("testdata", "prompt."+role+".golden"), out)
		})
	}
}

// TestRunPromptCarriesNoFrontmatter proves ACS-83's acceptance criterion 2:
// examples/personal/agents/coordinator.md and agents/developer.md each
// carry their own leading YAML frontmatter block — the header that also
// makes the file a wiki page — and none of it reaches the composed
// prompt. A line that is exactly "---" would only ever come from such a
// block: no other part of a composed prompt writes one.
func TestRunPromptCarriesNoFrontmatter(t *testing.T) {
	_, root := newWaitProject(t)

	for _, role := range []string{"coordinator", "developer"} {
		t.Run(role, func(t *testing.T) {
			out, err := captureStdout(t, func() error { return runPrompt(root, []string{"--role", role}) })
			if err != nil {
				t.Fatalf("runPrompt err = %v", err)
			}
			for line := range strings.SplitSeq(out, "\n") {
				if line == "---" {
					t.Errorf("composed prompt for %s carries a bare %q line, frontmatter leaked through:\n%s", role, "---", out)
				}
			}
		})
	}
}
