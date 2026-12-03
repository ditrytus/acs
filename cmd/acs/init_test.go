package main

import (
	"os"
	"path/filepath"
	"reflect"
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

// TestRunInitThatIsRefusedLeavesTheDirectoryAsItWas calls runInit with
// refusals that need no written file.
func TestRunInitThatIsRefusedLeavesTheDirectoryAsItWas(t *testing.T) {
	abs, err := filepath.Abs("../../examples/personal/profile.yaml")
	if err != nil {
		t.Fatal(err)
	}
	args := func(extra ...string) []string {
		return append([]string{"--name", "t", "--prefix", "T", "--profile", abs, "--checkpoint", "off"}, extra...)
	}
	existing := func(config string) map[string]string {
		return map[string]string{board.ConfigFile: config}
	}
	tests := []struct {
		name  string
		files map[string]string
		args  []string
		agent string
		want  string
	}{
		{name: "an actor the profile does not know", args: args(), agent: "nobody", want: "is not known"},
		{name: "a name that is not usable", args: args("--name", "Not A Name"), want: "must match"},
		{name: "the workdir of another user", args: args("--workdir", "~someone/code"), want: "not supported"},
		{name: "a development build and --live", args: args("--live"), want: "fixture: true"},
		{
			name:  "an existing project and an actor the profile does not know",
			files: existing("name: t\nprefix: T\nprofile: " + abs + "\nfixture: true\n"),
			args:  args(), agent: "nobody", want: "is not known",
		},
		{
			name:  "an existing acs.yaml that is not usable",
			files: existing("name: t\nprefix: T\nprofile: profile.yaml\nunknown: 1\n"),
			args:  args(), want: "unknown",
		},
		{
			name:  "an existing project that is not a fixture",
			files: existing("name: t\nprefix: T\nprofile: profile.yaml\n"),
			args:  args(), want: "fixture: true",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			withBuild(t, version.Dev)
			t.Setenv("ACS_AGENT", tt.agent)
			root := t.TempDir()
			for name, content := range tt.files {
				if err := os.WriteFile(filepath.Join(root, name), []byte(content), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			before := dirNames(t, root)

			_, err := captureStdout(t, func() error { return runInit(root, tt.args) })

			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("runInit error = %v, want one that holds %q", err, tt.want)
			}
			if after := dirNames(t, root); !reflect.DeepEqual(after, before) {
				t.Errorf("directory holds %v after the refusal, want %v", after, before)
			}
		})
	}
}

// dirNames returns the names of the entries of dir.
func dirNames(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	names := []string{}
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}

// TestRunInitWritesTheProfileThatAnExistingProjectReaches calls runInit on a
// project whose acs.yaml reaches the profile.yaml that is not written yet, by
// each way to name it.
func TestRunInitWritesTheProfileThatAnExistingProjectReaches(t *testing.T) {
	abs, err := filepath.Abs("../../examples/personal/profile.yaml")
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name    string
		profile func(root, link string) string
		child   string
	}{
		{name: "a path that is not clean", profile: func(root, _ string) string { return root + "/./profile.yaml" }},
		{name: "a path through a symlink", profile: func(_, link string) string { return filepath.Join(link, "profile.yaml") }},
		{name: "a child that extends the path", child: "extends: ./profile.yaml\n"},
		{name: "a child that extends the name", child: "extends: profile\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			withBuild(t, version.Dev)
			root := t.TempDir()
			link := filepath.Join(t.TempDir(), "link")
			if err := os.Symlink(root, link); err != nil {
				t.Fatal(err)
			}
			ref := "child.yaml"
			if tt.child != "" {
				if err := os.WriteFile(filepath.Join(root, ref), []byte(tt.child), 0o644); err != nil {
					t.Fatal(err)
				}
			} else {
				ref = tt.profile(root, link)
			}
			config := "name: t\nprefix: T\ncheckpoint: \"off\"\nfixture: true\nprofile: " + ref + "\n"
			if err := os.WriteFile(filepath.Join(root, board.ConfigFile), []byte(config), 0o644); err != nil {
				t.Fatal(err)
			}

			if _, err := captureStdout(t, func() error {
				return runInit(root, []string{"--profile", abs})
			}); err != nil {
				t.Fatal(err)
			}
			if _, err := os.Stat(filepath.Join(root, "profile.yaml")); err != nil {
				t.Error(err)
			}
		})
	}
}
