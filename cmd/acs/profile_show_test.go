package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ditrytus/acs/internal/board"
)

// TestProfileShowMergedIsUnchangedForAProfileWithNoExtends proves the
// rollout claim: on a project whose profile names no extends:,
// `acs profile show --merged` prints the profile back with nothing lost.
func TestProfileShowMergedIsUnchangedForAProfileWithNoExtends(t *testing.T) {
	abs, err := filepath.Abs("../../examples/personal/profile.yaml")
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	if _, err := board.Init(root, board.Config{Name: "t", Prefix: "T", Profile: abs, Checkpoint: board.CheckpointOff, Fixture: true}, func(string) string { return "" }); err != nil {
		t.Fatal(err)
	}
	out, err := captureStdout(t, func() error { return runProfile(root, []string{"show", "--merged"}) })
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"profile: personal", "developer:", "coordinator:", "accept-on-merge:"} {
		if !strings.Contains(out, want) {
			t.Errorf("output must still contain %q:\n%s", want, out)
		}
	}
}

// TestProfileShowOriginMarksATwoLevelChain proves `acs profile show
// --origin` on a project whose own profile extends a shared one: an entry
// the child never touches carries the parent's path, and an entry the
// child adds carries the child's own.
func TestProfileShowOriginMarksATwoLevelChain(t *testing.T) {
	root := t.TempDir()
	libPath := filepath.Join(root, "shared", "profile.yaml")
	if err := os.MkdirAll(filepath.Dir(libPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(libPath, []byte(sharedLibraryBProfile), 0o644); err != nil {
		t.Fatal(err)
	}
	ownPath := filepath.Join(root, "profile.yaml")
	if err := os.WriteFile(ownPath, []byte(`extends: `+libPath+`
profile: b
workflows:
  w:
    statuses:
      triaged: {category: todo, owner: human}
`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := board.Init(root, board.Config{Name: "b", Prefix: "B", Profile: "profile.yaml", Checkpoint: board.CheckpointOff, Fixture: true}, func(string) string { return "" }); err != nil {
		t.Fatal(err)
	}

	out, err := captureStdout(t, func() error { return runProfile(root, []string{"show", "--origin"}) })
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "from "+libPath) {
		t.Errorf("an entry inherited unchanged from the library must be marked with its path:\n%s", out)
	}
	if !strings.Contains(out, "from "+ownPath) {
		t.Errorf("the project's own new status must be marked with its own path:\n%s", out)
	}
}
