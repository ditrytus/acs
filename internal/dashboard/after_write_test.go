package dashboard

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ditrytus/acs/internal/board"
)

func gitIn(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// TestAfterWriteChecksPointLocallyAndStartsThePush proves that a write from
// the page returns with a local checkpoint and a started push, and does not
// push the ref itself.
func TestAfterWriteChecksPointLocallyAndStartsThePush(t *testing.T) {
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_AUTHOR_NAME", "acs test")
	t.Setenv("GIT_COMMITTER_NAME", "acs test")
	t.Setenv("GIT_AUTHOR_EMAIL", "acs@test")
	t.Setenv("GIT_COMMITTER_EMAIL", "acs@test")
	base := t.TempDir()
	remote := filepath.Join(base, "remote.git")
	repo := filepath.Join(base, "repo")
	gitIn(t, base, "init", "-q", "--bare", "-b", "main", remote)
	gitIn(t, base, "init", "-q", "-b", "main", repo)
	gitIn(t, repo, "remote", "add", "origin", remote)
	abs, err := filepath.Abs("../../examples/personal/profile.yaml")
	if err != nil {
		t.Fatal(err)
	}
	p, err := board.Init(repo, board.Config{Name: "proj", Prefix: "P", Profile: abs, Fixture: true}, func(string) string { return "" })
	if err != nil {
		t.Fatal(err)
	}
	s := newTestServer(t, p)

	started := 0
	old := board.PushStarter
	board.PushStarter = func(*board.Project) error { started++; return nil }
	t.Cleanup(func() { board.PushStarter = old })

	s.afterWrite(true)

	if started != 1 {
		t.Errorf("pushes started = %d, want 1", started)
	}
	if local := gitIn(t, repo, "rev-parse", "--verify", p.CheckpointRef()); local == "" {
		t.Error("no local checkpoint after afterWrite")
	}
	if out, err := exec.Command("git", "-C", remote, "rev-parse", "--verify", "-q", p.CheckpointRef()).Output(); err == nil {
		t.Errorf("the remote has the ref %s: afterWrite pushed it and waited", out)
	}
}
