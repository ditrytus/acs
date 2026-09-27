package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ditrytus/acs/internal/board"
)

// sharedLibraryBProfile is the library that project B's own, small profile
// extends: two active statuses and a final one, task type "feature".
const sharedLibraryBProfile = `
profile: shared-b
task_types: {feature: w}
workflows:
  w:
    statuses:
      new:   {category: todo,   owner: human}
      doing: {category: active, owner: human}
      done:  {category: done,   final: true}
    transitions:
      start:  {from: new, to: doing, restrict: human}
      finish: {from: doing, to: done, restrict: human}
`

// TestCheckAcrossProjectsReportsAProjectWhoseLogDisagreesWithItsProfile
// proves `acs check A B`: A is healthy; B's own profile extends a shared
// library, and a change to it (removing the status "new" and the
// transition that starts from it) leaves B's log — a task still in
// "new" — disagreeing with the merged profile. acs check must still check
// A, report B as failing by name, and return an error.
func TestCheckAcrossProjectsReportsAProjectWhoseLogDisagreesWithItsProfile(t *testing.T) {
	rootA := t.TempDir()
	profA, err := filepath.Abs("../../examples/personal/profile.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := board.Init(rootA, board.Config{Name: "a", Prefix: "A", Profile: profA, Checkpoint: board.CheckpointOff, Fixture: true}, func(string) string { return "" }); err != nil {
		t.Fatal(err)
	}

	rootB := t.TempDir()
	libPath := filepath.Join(rootB, "shared", "profile.yaml")
	if err := os.MkdirAll(filepath.Dir(libPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(libPath, []byte(sharedLibraryBProfile), 0o644); err != nil {
		t.Fatal(err)
	}
	ownPath := filepath.Join(rootB, "profile.yaml")
	if err := os.WriteFile(ownPath, []byte("extends: "+libPath+"\nprofile: b\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	pB, err := board.Init(rootB, board.Config{Name: "b", Prefix: "B", Profile: "profile.yaml", Checkpoint: board.CheckpointOff, Fixture: true}, func(string) string { return "" })
	if err != nil {
		t.Fatal(err)
	}
	task, err := pB.CreateTask(board.Actor{Name: "human"}, board.NewTask{Title: "work", Type: "feature"})
	if err != nil {
		t.Fatal(err)
	}
	if task.Status != "new" {
		t.Fatalf("task starts in %q, want new", task.Status)
	}

	// A library change: remove "new" and the transition that leaves it.
	// The rest of the merged profile stays valid; only B's log, which
	// still has a task in "new", now disagrees with it.
	if err := os.WriteFile(ownPath, []byte(`extends: `+libPath+`
profile: b
workflows:
  w:
    statuses: {new: ~}
    transitions: {start: ~}
`), 0o644); err != nil {
		t.Fatal(err)
	}

	out, runErr := captureStdout(t, func() error { return runCheck("", []string{rootA, rootB}) })
	if runErr == nil {
		t.Fatal("runCheck(A, B) = nil error, want an error naming the failing project")
	}
	if !strings.Contains(out, "project a, profile personal") {
		t.Errorf("output must still report A as valid:\n%s", out)
	}
	if !strings.Contains(out, "project "+rootB+": FAILS") {
		t.Errorf("output must report B as failing, by its directory:\n%s", out)
	}
	if !strings.Contains(runErr.Error(), rootB) {
		t.Errorf("runErr = %v, want it to name %s", runErr, rootB)
	}
}
