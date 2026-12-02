package board

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ditrytus/acs/internal/version"
)

// TestCheckLiveBoardRefusesADevBuildWithoutFixture proves that a write on a
// development build refuses a project whose acs.yaml does not carry
// `fixture: true`.
func TestCheckLiveBoardRefusesADevBuildWithoutFixture(t *testing.T) {
	t.Parallel()
	p := personal(t)
	p.Config.Fixture = false
	if _, err := p.CreateTask(human, NewTask{Title: "work", Type: "feature"}); !errors.Is(err, ErrLiveBoard) {
		t.Fatalf("CreateTask on a non-fixture project = %v, want %v", err, ErrLiveBoard)
	}
}

// TestCheckLiveBoardAllowsAReadWithoutFixture proves that the guard never
// stops a read, even on the same project a write refuses.
func TestCheckLiveBoardAllowsAReadWithoutFixture(t *testing.T) {
	t.Parallel()
	p := personal(t)
	p.Config.Fixture = false
	if _, err := p.State(); err != nil {
		t.Fatalf("State() on a non-fixture project = %v, want no error: a read is unaffected", err)
	}
}

// TestCheckLiveBoardAllowsAFixture proves that `fixture: true` lets a
// development build write.
func TestCheckLiveBoardAllowsAFixture(t *testing.T) {
	t.Parallel()
	p := personal(t) // personal -> newProject sets Fixture: true.
	if _, err := p.CreateTask(human, NewTask{Title: "work", Type: "feature"}); err != nil {
		t.Fatalf("CreateTask on a fixture project = %v, want no error", err)
	}
}

// TestCheckLiveBoardAllowsACS_ALLOW_LIVE_BOARD proves that
// ACS_ALLOW_LIVE_BOARD=1 lets a development build write to a project that
// is not a fixture, for a proof the developer chooses to run once.
func TestCheckLiveBoardAllowsACS_ALLOW_LIVE_BOARD(t *testing.T) {
	// Not parallel: it sets an environment variable of the process.
	p := personal(t)
	p.Config.Fixture = false
	t.Setenv(allowLiveBoardEnv, "1")
	if _, err := p.CreateTask(human, NewTask{Title: "work", Type: "feature"}); err != nil {
		t.Fatalf("CreateTask with %s=1 = %v, want no error", allowLiveBoardEnv, err)
	}
}

// TestCheckLiveBoardIgnoredByAReleaseBuild proves that a release build
// writes to a project that is not a fixture: the guard is a development
// build's own, not the engine's.
func TestCheckLiveBoardIgnoredByAReleaseBuild(t *testing.T) {
	// Not parallel: it changes version.Version or version.Build.
	withBuild(t, version.Release)
	p := personal(t)
	p.Config.Fixture = false
	if _, err := p.CreateTask(human, NewTask{Title: "work", Type: "feature"}); err != nil {
		t.Fatalf("CreateTask on a release build = %v, want no error", err)
	}
}

// TestInitWritesFixtureTrueToDisk proves that [Config.Fixture] round-trips
// through acs.yaml: `fixture: true` when set, and no `fixture:` line at
// all when it is not, so a real project's acs.yaml stays exactly as it
// was before this field existed.
func TestInitWritesFixtureTrueToDisk(t *testing.T) {
	// Not parallel: it changes version.Version or version.Build.
	abs, err := filepath.Abs("../../examples/personal/profile.yaml")
	if err != nil {
		t.Fatal(err)
	}
	fixture, err := Init(t.TempDir(), Config{Name: "test", Prefix: "T", Profile: abs, Checkpoint: CheckpointOff, Fixture: true}, noEnv)
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(fixture.Root, ConfigFile))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "fixture: true") {
		t.Errorf("acs.yaml = %q, want a \"fixture: true\" line", data)
	}

	withBuild(t, version.Release) // a project with no Fixture is a release build's own to write.
	live, err := Init(t.TempDir(), Config{Name: "test", Prefix: "T", Profile: abs, Checkpoint: CheckpointOff}, noEnv)
	if err != nil {
		t.Fatal(err)
	}
	data, err = os.ReadFile(filepath.Join(live.Root, ConfigFile))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "fixture") {
		t.Errorf("acs.yaml = %q, want no \"fixture\" line at all", data)
	}
}

// TestHasRemoteCheckpointFalseBeforeAPush proves that a fixture never
// pushed reports no remote checkpoint.
func TestHasRemoteCheckpointFalseBeforeAPush(t *testing.T) {
	t.Parallel()
	p, _ := gitProject(t)
	if p.HasRemoteCheckpoint(context.Background()) {
		t.Error("HasRemoteCheckpoint() = true before any checkpoint was pushed, want false")
	}
}

// TestHasRemoteCheckpointTrueAfterAPush proves that a checkpoint pushed
// once is a fact HasRemoteCheckpoint keeps reporting: the signal `acs
// check` uses to tell a fixture that lingers on a project that is now
// genuinely shared.
func TestHasRemoteCheckpointTrueAfterAPush(t *testing.T) {
	t.Parallel()
	p, _ := gitProject(t)
	if _, err := p.Checkpoint(context.Background(), true); err != nil {
		t.Fatal(err)
	}
	if !p.HasRemoteCheckpoint(context.Background()) {
		t.Error("HasRemoteCheckpoint() = false after a checkpoint was pushed, want true")
	}
}

// TestFixtureClock proves that ACS_FIXTURE_NOW sets the clock of a fixture
// project in a development build, and nothing else.
func TestFixtureClock(t *testing.T) {
	// Not parallel: it sets an environment variable of the process.
	t.Setenv(fixtureNowEnv, "2026-11-16T12:00:00Z")
	if now := fixtureClock(Config{Fixture: true}); now == nil || now().Format(time.RFC3339) != "2026-11-16T12:00:00Z" {
		t.Fatal("a fixture project did not take the time of the variable")
	}
	if fixtureClock(Config{}) != nil {
		t.Fatal("a project that is not a fixture took the time of the variable")
	}
	t.Setenv(fixtureNowEnv, "yesterday")
	if fixtureClock(Config{Fixture: true}) != nil {
		t.Fatal("a time that is not RFC 3339 set the clock")
	}
}
