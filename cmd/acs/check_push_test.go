package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ditrytus/acs/internal/board"
)

// pushProject is a fixture project in a git repository, with a remote, whose
// checkpoint mode is push.
func pushProject(t *testing.T) (*board.Project, string) {
	t.Helper()
	_, root := gitFixtureProject(t)
	path := filepath.Join(root, "acs.yaml")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(strings.Replace(string(data), "checkpoint: local", "checkpoint: push", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	p, err := board.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	return p, root
}

func checkPush(t *testing.T, p *board.Project) (string, error) {
	t.Helper()
	var err error
	out, cerr := captureStdout(t, func() error { err = checkCheckpointPush(p); return nil })
	if cerr != nil {
		t.Fatal(cerr)
	}
	return out, err
}

func TestCheckCheckpointPushPassesWhenTheRemoteHasTheLastCheckpoint(t *testing.T) {
	p, _ := pushProject(t)
	if _, err := p.Checkpoint(context.Background(), true); err != nil {
		t.Fatal(err)
	}
	if out, err := checkPush(t, p); err != nil || out != "" {
		t.Errorf("checkCheckpointPush = %q, %v; want no line and no error", out, err)
	}
}

func TestCheckCheckpointPushReportsAFailedLastPush(t *testing.T) {
	p, _ := pushProject(t)
	if _, err := p.Checkpoint(context.Background(), false); err != nil {
		t.Fatal(err)
	}
	if _, err := p.PushCheckpoint(context.Background()); err != nil {
		t.Fatal(err)
	}
	p.Config.Remote = "nowhere"
	if _, err := p.PushCheckpoint(context.Background()); err == nil {
		t.Fatal("a push to a remote that is not there succeeded")
	}
	out, err := checkPush(t, p)
	if err == nil || !strings.Contains(out, "the last push of a checkpoint failed") || !strings.Contains(out, "acs checkpoint") {
		t.Errorf("checkCheckpointPush = %q, %v; want a line on the failed push that names acs checkpoint", out, err)
	}
}

func TestCheckCheckpointPushReportsARemoteThatIsBehind(t *testing.T) {
	p, _ := pushProject(t)
	if _, err := p.Checkpoint(context.Background(), false); err != nil {
		t.Fatal(err)
	}
	out, err := checkPush(t, p)
	if err == nil || !strings.Contains(out, "the remote is behind") || !strings.Contains(out, "acs checkpoint") {
		t.Errorf("checkCheckpointPush = %q, %v; want a line on the remote that names acs checkpoint", out, err)
	}
}

func TestCheckCheckpointPushIgnoresTheRemoteWhileAPushRuns(t *testing.T) {
	p, root := pushProject(t)
	res, err := p.Checkpoint(context.Background(), false)
	if err != nil {
		t.Fatal(err)
	}
	rec := `{"commit":"` + res.Commit + `","started":"` + time.Now().UTC().Format(time.RFC3339Nano) + `","ended":"0001-01-01T00:00:00Z"}` + "\n"
	if err := os.WriteFile(filepath.Join(root, board.PushFile), []byte(rec), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := checkPush(t, p); err != nil || out != "" {
		t.Errorf("checkCheckpointPush = %q, %v; want no failure while a push runs", out, err)
	}
}

func TestCheckpointRefusesPushOnlyWithNoPush(t *testing.T) {
	_, root := pushProject(t)
	err := runCheckpoint(root, []string{"--push=false", "--push-only"})
	if err == nil || !strings.Contains(err.Error(), "--push-only") {
		t.Errorf("runCheckpoint = %v, want a refusal that names --push-only", err)
	}
}
