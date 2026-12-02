package board

import (
	"path/filepath"
	"strings"
	"testing"
)

// TestConfigGroupName proves [Config.GroupName]'s three cases: no
// backends section at all defaults to the project's own name, an explicit
// group option wins, and an explicit empty string turns grouping off. A
// different backend's own options never apply.
func TestConfigGroupName(t *testing.T) {
	t.Parallel()
	c := Config{Name: "acs"}
	if got := c.GroupName("cmux"); got != "acs" {
		t.Errorf("GroupName with no backends section = %q, want the project name", got)
	}

	c.Backends = map[string]map[string]string{"cmux": {"group": "ACS"}}
	if got := c.GroupName("cmux"); got != "ACS" {
		t.Errorf("GroupName = %q, want the configured group", got)
	}
	if got := c.GroupName("terminal"); got != "acs" {
		t.Errorf("GroupName(\"terminal\") = %q, want the project name: cmux's own option must not apply to it", got)
	}

	c.Backends["cmux"]["group"] = ""
	if got := c.GroupName("cmux"); got != "" {
		t.Errorf(`GroupName with group: "" = %q, want "": grouping is off`, got)
	}
}

func TestExpandHome(t *testing.T) {
	// Not parallel: it sets an environment variable of the process.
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
	t.Parallel()
	if _, err := expandHome("~user/x"); err == nil {
		t.Error("expandHome(\"~user/x\") must be refused")
	}
}

// TestLoadExpandsHomeInWorktreesToo checks that Config.Worktrees, like
// Config.Workdir, is expanded when the configuration loads (ACS-20 adds the
// field; ACS-30 adds the function that every path field must use).
func TestLoadExpandsHomeInWorktreesToo(t *testing.T) {
	// Not parallel: it sets an environment variable of the process.
	home := t.TempDir()
	t.Setenv("HOME", home)
	profilePath, _ := filepath.Abs("../../examples/personal/profile.yaml")
	root := t.TempDir()
	if _, err := Init(root, Config{Name: "test", Prefix: "T", Profile: profilePath, Checkpoint: CheckpointOff, Worktrees: "~/worktrees", Fixture: true}, noEnv); err != nil {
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

// TestLoadExpandsHomeInRepoPaths checks that a repos: entry's own Workdir
// and Worktrees, like the project's own, are expanded when the
// configuration loads (ACS-103).
func TestLoadExpandsHomeInRepoPaths(t *testing.T) {
	// Not parallel: it sets an environment variable of the process.
	home := t.TempDir()
	t.Setenv("HOME", home)
	profilePath, _ := filepath.Abs("../../examples/personal/profile.yaml")
	root := t.TempDir()
	cfg := Config{
		Name: "test", Prefix: "T", Profile: profilePath, Checkpoint: CheckpointOff, Fixture: true,
		Repos: map[string]RepoConfig{"other": {Workdir: "~/other", Worktrees: "~/other-worktrees"}},
	}
	if _, err := Init(root, cfg, noEnv); err != nil {
		t.Fatal(err)
	}

	q, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	r := q.Config.Repos["other"]
	if want := filepath.Join(home, "other"); r.Workdir != want {
		t.Errorf("Repos[other].Workdir = %q, want %q", r.Workdir, want)
	}
	if want := filepath.Join(home, "other-worktrees"); r.Worktrees != want {
		t.Errorf("Repos[other].Worktrees = %q, want %q", r.Worktrees, want)
	}
}

// TestConfigValidateRefusesARepoWithNoWorkdir checks that a repos: entry
// with an empty workdir is a validation error naming the repository, since
// [RepoConfig.Workdir] has no fallback the way the project's own does
// (ACS-103).
func TestConfigValidateRefusesARepoWithNoWorkdir(t *testing.T) {
	t.Parallel()
	c := Config{Name: "test", Prefix: "T", Profile: "profile.yaml", Repos: map[string]RepoConfig{"other": {}}}
	err := c.Validate()
	if err == nil {
		t.Fatal("Validate must refuse a repos: entry with an empty workdir")
	}
	if got := err.Error(); !strings.Contains(got, "other") || !strings.Contains(got, "workdir") {
		t.Errorf("err = %q, want it to name the repository %q and the empty field", got, "other")
	}
}

// TestConfigValidateChecksEmoji checks [Config.Validate]'s own rule for
// Emoji (ACS-126): empty is valid (a project that declares none), exactly
// one emoji is valid, and anything else — plain text, more than one
// emoji — is refused.
func TestConfigValidateChecksEmoji(t *testing.T) {
	t.Parallel()
	base := Config{Name: "test", Prefix: "T", Profile: "profile.yaml"}

	base.Emoji = ""
	if err := base.Validate(); err != nil {
		t.Errorf("Validate() with no emoji = %v, want nil", err)
	}

	base.Emoji = "🦊"
	if err := base.Validate(); err != nil {
		t.Errorf("Validate() with a valid emoji = %v, want nil", err)
	}

	for _, bad := range []string{"fox", "🦊🦊", "f"} {
		base.Emoji = bad
		if err := base.Validate(); err == nil {
			t.Errorf("Validate() with emoji %q = nil, want a refusal", bad)
		}
	}
}
