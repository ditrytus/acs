package main

import (
	"os"
	"slices"
	"testing"

	"github.com/ditrytus/acs/internal/board"
	"github.com/ditrytus/acs/internal/harness/claudecode"
	"github.com/ditrytus/acs/internal/testenv"
)

// noSuchBoard is a directory that never exists, given to ACS_BOARD in the
// -C tests below: if run mistakenly fell back to it instead of refusing,
// the resulting error would name this path, not "-C needs a directory".
const noSuchBoard = "/no/such/acs-board-for-the-dash-c-tests"

func TestRunDashCWithEmptyValueRefusesBeforeOpeningABoard(t *testing.T) {
	t.Setenv("ACS_BOARD", noSuchBoard)
	var code int
	stderr, _ := captureStderr(t, func() error {
		code = run([]string{"-C", "", "list"})
		return nil
	})
	if code != 2 {
		t.Errorf("code = %d, want 2", code)
	}
	if stderr != "acs: -C needs a directory\n" {
		t.Errorf("stderr = %q", stderr)
	}
}

func TestRunDashCAsLastArgumentRefusesBeforeOpeningABoard(t *testing.T) {
	t.Setenv("ACS_BOARD", noSuchBoard)
	var code int
	stderr, _ := captureStderr(t, func() error {
		code = run([]string{"-C"})
		return nil
	})
	if code != 2 {
		t.Errorf("code = %d, want 2", code)
	}
	if stderr != "acs: -C needs a directory\n" {
		t.Errorf("stderr = %q", stderr)
	}
}

func TestRunDashCWithARealDirectoryWorksAsBefore(t *testing.T) {
	_, root := newWaitProject(t)
	var code int
	stdout, err := captureStdout(t, func() error {
		code = run([]string{"-C", root, "list"})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if code != 0 {
		t.Errorf("code = %d, want 0; stdout = %q", code, stdout)
	}
}

// TestMain acts as a plain `acs wait` process instead of running this
// package's own test suite when [acsWaitHelperDirEnv] is set in its own
// environment — TestWaitRemovesItsRecordOnSIGTERM's own real OS process for
// a real SIGTERM, checked first, before either of ClearACS's or Clear's own
// unsetting reaches it, since it is itself named ACS_*.
//
// Otherwise, it clears every ACS_* variable but ACS_UPDATE_GOLDEN, and
// every variable that identifies a harness session ([testenv.ClearACS],
// [testenv.Clear]), before any test in this package runs. This package's own commands detect
// the actor and the harness session from the real environment (os.Getenv).
// Without this clear, a test run inside one of this repository's own agent
// sessions would inherit that session's own ACS_AGENT, CLAUDECODE and the
// rest, not the environment the test itself sets up. A test that needs a
// specific actor or session sets it itself with [testing.T.Setenv], as
// TestRunShowSectionsGoldenFiles does.
func TestMain(m *testing.M) {
	if dir := os.Getenv(acsWaitHelperDirEnv); dir != "" {
		os.Exit(runCommand(dir, []string{"wait"}))
	}
	testenv.ClearACS()
	testenv.Clear(claudecode.SessionEnvVars)
	board.PushStarter = func(*board.Project) error { return nil }
	os.Exit(testenv.RunWithStateHome(m.Run))
}

// TestDetectActorSeesAPlainHumanRegardlessOfTheRealShell locks in
// TestMain's own guarantee. This test sets neither an actor nor a harness
// session itself, so [board.DetectActor], reading the real environment
// (os.Getenv), must find a plain human. It must never find whatever
// ACS_AGENT or CLAUDECODE this test binary's own process inherited from
// the shell that ran "go test" — this repository's own agent sessions
// always set both.
func TestDetectActorSeesAPlainHumanRegardlessOfTheRealShell(t *testing.T) {
	p, _ := newWaitProject(t)
	a, err := board.DetectActor(p.Profile, os.Getenv)
	if err != nil {
		t.Fatal(err)
	}
	if !a.IsHuman() {
		t.Errorf("actor = %+v, want a plain human", a)
	}
}

func TestParse(t *testing.T) {
	fs := newFlags("t")
	title := fs.String("title", "", "")
	pos, err := parse(fs, []string{"ID", "--title", "x", "--", "Remove", "the", "--body", "flag"})
	if err != nil {
		t.Fatal(err)
	}
	if *title != "x" || !slices.Equal(pos, []string{"ID", "Remove", "the", "--body", "flag"}) {
		t.Errorf("title %q, pos %q", *title, pos)
	}
}

func TestParseNoneRefusesArguments(t *testing.T) {
	fs := newFlags("t")
	fs.Bool("push", true, "")
	if err := parseNone(fs, []string{"--push", "false"}); err == nil {
		t.Error("an unexpected argument must be an error")
	}
}
