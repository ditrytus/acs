package main

import (
	"path/filepath"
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
