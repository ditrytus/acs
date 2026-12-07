package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ditrytus/acs/internal/board"
	"github.com/ditrytus/acs/internal/version"
)

// gitFixtureEnv sets the git environment a commit needs, with no config
// file on the machine that runs the test involved.
func gitFixtureEnv(t *testing.T) {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_AUTHOR_NAME", "acs test")
	t.Setenv("GIT_COMMITTER_NAME", "acs test")
	t.Setenv("GIT_AUTHOR_EMAIL", "acs@test")
	t.Setenv("GIT_COMMITTER_EMAIL", "acs@test")
}

func gitFixtureRun(t *testing.T, dir string, args ...string) {
	t.Helper()
	out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

// gitFixtureProject makes a git repository with a bare remote, and a
// fixture project in a subdirectory of it, so [warnFixtureOnRealProject]
// has a real remote to check.
func gitFixtureProject(t *testing.T) (p *board.Project, root string) {
	t.Helper()
	gitFixtureEnv(t)
	abs, err := filepath.Abs("../../examples/personal/profile.yaml")
	if err != nil {
		t.Fatal(err)
	}
	base := t.TempDir()
	remote := filepath.Join(base, "remote.git")
	repo := filepath.Join(base, "repo")
	gitFixtureRun(t, base, "init", "-q", "--bare", "-b", "main", remote)
	gitFixtureRun(t, base, "init", "-q", "-b", "main", repo)
	gitFixtureRun(t, repo, "remote", "add", "origin", remote)
	root = filepath.Join(repo, "proj")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	cfg := board.Config{Name: "proj", Prefix: "P", Profile: abs, Fixture: true, Checkpoint: board.CheckpointLocal}
	p, err = board.Init(root, cfg, func(string) string { return "" })
	if err != nil {
		t.Fatal(err)
	}
	gitFixtureRun(t, repo, "add", "proj")
	gitFixtureRun(t, repo, "commit", "-q", "-m", "init")
	gitFixtureRun(t, repo, "push", "-q", "origin", "main")
	return p, root
}

// TestRunCheckWarnsWhenAFixtureHasAPushedCheckpoint proves that `acs
// check` warns when acs.yaml carries fixture: true but the project's own
// checkpoint ref already exists on the remote: the flag is lingering on a
// project a development build no longer needs protecting from itself.
func TestRunCheckWarnsWhenAFixtureHasAPushedCheckpoint(t *testing.T) {
	p, root := gitFixtureProject(t)
	if _, err := p.Checkpoint(context.Background(), true); err != nil {
		t.Fatal(err)
	}

	_, stderr := runCheckCapturingBoth(t, root)
	if !strings.Contains(stderr, "fixture: true") || !strings.Contains(stderr, "checkpoint") {
		t.Errorf("acs check stderr = %q, want a warning naming the fixture flag and the checkpoint", stderr)
	}
}

// TestRunCheckSaysNothingForAFixtureNeverPushed proves the warning stays
// quiet for a fixture that has never been checkpointed to the remote:
// the ordinary case for a scratch board.
func TestRunCheckSaysNothingForAFixtureNeverPushed(t *testing.T) {
	p, root := gitFixtureProject(t)
	// A local, unpushed checkpoint must not trip the warning either: only
	// the remote ref counts.
	if _, err := p.Checkpoint(context.Background(), false); err != nil {
		t.Fatal(err)
	}

	_, stderr := runCheckCapturingBoth(t, root)
	if strings.Contains(stderr, "fixture: true") {
		t.Errorf("acs check stderr = %q, want no fixture warning: nothing was pushed", stderr)
	}
}

// TestRunCheckSaysNothingForALiveProject proves that a project with no
// fixture: true never gets this warning, whatever its remote holds:
// warnFixtureOnRealProject only ever looks at a fixture.
func TestRunCheckSaysNothingForALiveProject(t *testing.T) {
	withBuild(t, version.Release) // Init must succeed although Fixture is false.
	abs, err := filepath.Abs("../../examples/personal/profile.yaml")
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	if _, err := board.Init(root, board.Config{Name: "test", Prefix: "T", Profile: abs, Checkpoint: board.CheckpointOff}, func(string) string { return "" }); err != nil {
		t.Fatal(err)
	}

	_, stderr := runCheckCapturingBoth(t, root)
	if strings.Contains(stderr, "fixture") {
		t.Errorf("acs check stderr = %q, want no fixture warning for a project that never had the flag", stderr)
	}
}
