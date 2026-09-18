package board

import (
	"path/filepath"
	"testing"
)

func TestExpandHome(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	cases := map[string]string{
		"~/x":   filepath.Join(home, "x"),
		"~":     home,
		"a/~/b": "a/~/b",
	}
	for in, want := range cases {
		got, err := expandHome(in)
		if err != nil || got != want {
			t.Errorf("expandHome(%q) = %q, %v; want %q, nil", in, got, err, want)
		}
	}
}

func TestExpandHomeRefusesAnotherUsersHome(t *testing.T) {
	if _, err := expandHome("~user/x"); err == nil {
		t.Error("expandHome(\"~user/x\") must be refused")
	}
}

// TestLoadExpandsHomeInWorktreesToo checks that Config.Worktrees, like
// Config.Workdir, is expanded when the configuration loads (ACS-20 adds the
// field; ACS-30 adds the function that every path field must use).
func TestLoadExpandsHomeInWorktreesToo(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	profilePath, _ := filepath.Abs("../../examples/personal/profile.yaml")
	root := t.TempDir()
	if _, err := Init(root, Config{Name: "test", Prefix: "T", Profile: profilePath, Checkpoint: CheckpointOff, Worktrees: "~/worktrees"}, noEnv); err != nil {
		t.Fatal(err)
	}

	q, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(home, "worktrees")
	if q.Config.Worktrees != want {
		t.Errorf("Config.Worktrees = %q, want %q", q.Config.Worktrees, want)
	}
	if q.WorktreesDir() != want {
		t.Errorf("WorktreesDir() = %q, want %q", q.WorktreesDir(), want)
	}
}
