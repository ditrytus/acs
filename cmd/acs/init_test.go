package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ditrytus/acs/internal/board"
	"github.com/ditrytus/acs/internal/version"
)

// TestRunInitFromADevelopmentBuildSetsFixture proves acceptance criterion
// 1's last part: `acs init` from a development build writes `fixture:
// true` into a fresh acs.yaml, so a scratch project a developer makes is
// a fixture by default, and says so.
func TestRunInitFromADevelopmentBuildSetsFixture(t *testing.T) {
	withBuild(t, version.Dev)
	abs, err := filepath.Abs("../../examples/personal/profile.yaml")
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	out, err := captureStdout(t, func() error {
		return runInit(root, []string{"--name", "t", "--prefix", "T", "--profile", abs, "--checkpoint", "off"})
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "fixture: true") {
		t.Errorf("acs init output = %q, want it to mention fixture: true", out)
	}
	p, err := board.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if !p.Config.Fixture {
		t.Error("Config.Fixture = false, want true from a development build with no --live")
	}
	data, err := os.ReadFile(filepath.Join(root, board.ConfigFile))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "fixture: true") {
		t.Errorf("acs.yaml = %q, want a fixture: true line", data)
	}
}

// TestRunInitLiveSkipsFixture proves that `--live` keeps a development
// build's own `acs init` from marking the project a fixture.
func TestRunInitLiveSkipsFixture(t *testing.T) {
	withBuild(t, version.Dev)
	abs, err := filepath.Abs("../../examples/personal/profile.yaml")
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	t.Setenv("ACS_ALLOW_LIVE_BOARD", "1") // the write itself must still go through: --live means live, not blocked.
	out, err := captureStdout(t, func() error {
		return runInit(root, []string{"--name", "t", "--prefix", "T", "--profile", abs, "--checkpoint", "off", "--live"})
	})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, "fixture: true") {
		t.Errorf("acs init --live output = %q, want no mention of fixture: true", out)
	}
	p, err := board.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if p.Config.Fixture {
		t.Error("Config.Fixture = true, want false: --live was given")
	}
}

// TestRunInitFromAReleaseBuildNeverSetsFixture proves that a release
// build's `acs init` never writes `fixture: true`, whether or not --live
// is given: the flag means nothing to a build the guard never reads it
// for.
func TestRunInitFromAReleaseBuildNeverSetsFixture(t *testing.T) {
	withBuild(t, version.Release)
	abs, err := filepath.Abs("../../examples/personal/profile.yaml")
	if err != nil {
		t.Fatal(err)
	}

	root := t.TempDir()
	if _, err := captureStdout(t, func() error {
		return runInit(root, []string{"--name", "t", "--prefix", "T", "--profile", abs, "--checkpoint", "off"})
	}); err != nil {
		t.Fatal(err)
	}
	p, err := board.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if p.Config.Fixture {
		t.Error("Config.Fixture = true, want false: a release build never defaults it")
	}
}
