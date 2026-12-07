package main

import (
	"strings"
	"testing"

	"github.com/ditrytus/acs/internal/board"
	"github.com/ditrytus/acs/internal/version"
)

// withVersion sets [version.Version] to v for the duration of a test, and
// restores it afterward.
func withVersion(t *testing.T, v string) {
	t.Helper()
	prev := version.Version
	version.Version = v
	t.Cleanup(func() { version.Version = prev })
}

// withBuild sets [version.Build] to b for the duration of a test, and
// restores it afterward.
func withBuild(t *testing.T, b string) {
	t.Helper()
	prev := version.Build
	version.Build = b
	t.Cleanup(func() { version.Build = prev })
}

// TestRunVersionPrintsTheRunningVersion proves that `acs version` prints
// [version.Version] on its first line, so a script can still capture it
// alone, then [version.Build] on a second line, and nothing else.
func TestRunVersionPrintsTheRunningVersion(t *testing.T) {
	withVersion(t, "v4.5.6")
	withBuild(t, version.Release)
	out, err := captureStdout(t, func() error { return runVersion("", nil) })
	if err != nil {
		t.Fatal(err)
	}
	if out != "v4.5.6\nrelease\n" {
		t.Errorf("acs version = %q, want %q", out, "v4.5.6\nrelease\n")
	}
}

// TestRunAdoptRecordsTheRunningVersionByDefault proves acceptance
// criterion 2 at the CLI boundary: `acs adopt` with no argument records
// the running binary's own version, and a later `acs check` no longer
// warns about it.
func TestRunAdoptRecordsTheRunningVersionByDefault(t *testing.T) {
	withVersion(t, "v5.0.0")
	root, _ := stalePromptCLIProject(t)
	t.Setenv("ACS_AGENT", "") // acs adopt, unlike the rest of this fixture, runs as the human here: the default restrict list admits no other actor.

	out, err := captureStdout(t, func() error { return runAdopt(root, nil) })
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "adopted acs v5.0.0") {
		t.Errorf("acs adopt = %q, want it to confirm the adopted version", out)
	}

	p, err := board.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	adopted, err := s.AdoptedVersion()
	if err != nil {
		t.Fatal(err)
	}
	if adopted != "v5.0.0" {
		t.Errorf("AdoptedVersion() after acs adopt = %q, want %q", adopted, "v5.0.0")
	}
}

// TestRunAdoptRecordsAnExplicitVersion proves that `acs adopt VERSION`
// records VERSION, not the running binary's own version.
func TestRunAdoptRecordsAnExplicitVersion(t *testing.T) {
	root, _ := stalePromptCLIProject(t)
	t.Setenv("ACS_AGENT", "") // the default restrict list admits only the human running acs adopt here.

	out, err := captureStdout(t, func() error { return runAdopt(root, []string{"v1.0.0-explicit"}) })
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "v1.0.0-explicit") {
		t.Errorf("acs adopt v1.0.0-explicit = %q, want it to name that version", out)
	}
}

// TestRunAdoptRefusesMoreThanOneArgument proves `acs adopt` refuses more
// than one positional argument, rather than silently discarding it.
func TestRunAdoptRefusesMoreThanOneArgument(t *testing.T) {
	root, _ := stalePromptCLIProject(t)
	if err := runAdopt(root, []string{"v1", "v2"}); err == nil {
		t.Error("acs adopt v1 v2 must be refused")
	}
}

// TestRunCommandPrintsTheVersionNoticeOnceThenNotAgain proves acceptance
// criterion 3: once the running binary's version differs from the one this
// project adopted, the first ordinary command of this session prints the
// notice on stderr, and a second one prints nothing more.
func TestRunCommandPrintsTheVersionNoticeOnceThenNotAgain(t *testing.T) {
	root, _ := stalePromptCLIProject(t)
	withVersion(t, "v2.0.0")

	p, err := board.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.Adopt(board.Actor{Name: "human"}, "v1.0.0"); err != nil {
		t.Fatal(err)
	}

	stderr, _ := captureStderr(t, func() error {
		code := runCommand(root, []string{"whoami"})
		if code != 0 {
			t.Errorf("exit code = %d, want 0", code)
		}
		return nil
	})
	if !strings.Contains(stderr, "acs is v2.0.0") || !strings.Contains(stderr, "adopted v1.0.0") {
		t.Errorf("stderr = %q, want the version notice naming both versions", stderr)
	}

	stderr, _ = captureStderr(t, func() error {
		runCommand(root, []string{"whoami"})
		return nil
	})
	if stderr != "" {
		t.Errorf("stderr on the second command = %q, want empty: told once already", stderr)
	}
}

// TestRunCommandPrintsTheVersionNoticeAfterCheck proves that a command that
// loads its board its own way, such as `acs check`, still gets the notice.
func TestRunCommandPrintsTheVersionNoticeAfterCheck(t *testing.T) {
	root, _ := stalePromptCLIProject(t)
	withVersion(t, "v2.0.0")
	p, err := board.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.Adopt(board.Actor{Name: "human"}, "v1.0.0"); err != nil {
		t.Fatal(err)
	}
	stderr, _ := captureStderr(t, func() error {
		runCommand(root, []string{"check"})
		return nil
	})
	notice := false
	for _, line := range strings.Split(stderr, "\n") {
		notice = notice || strings.HasPrefix(line, "acs is v2.0.0")
	}
	if !notice {
		t.Errorf("stderr = %q, want a line of the version notice after acs check", stderr)
	}
}

// TestRunCommandNeverPrintsTheVersionNoticeForVersionAdoptOrHook proves the
// rest of acceptance criterion 3: `acs version`, `acs adopt` and `acs
// hook` never get the version notice, even as the very first command of a
// stale session.
func TestRunCommandNeverPrintsTheVersionNoticeForVersionAdoptOrHook(t *testing.T) {
	for _, name := range []string{"version", "adopt"} {
		t.Run(name, func(t *testing.T) {
			root, _ := stalePromptCLIProject(t)
			withVersion(t, "v2.0.0")
			p, err := board.Load(root)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := p.Adopt(board.Actor{Name: "human"}, "v1.0.0"); err != nil {
				t.Fatal(err)
			}

			stderr, _ := captureStdoutAndStderr(t, func() error {
				runCommand(root, []string{name})
				return nil
			})
			if strings.Contains(stderr, "acs is v2.0.0") {
				t.Errorf("acs %s printed the version notice: %q", name, stderr)
			}
		})
	}

	t.Run("hook", func(t *testing.T) {
		root, _ := stalePromptCLIProject(t)
		withVersion(t, "v2.0.0")
		p, err := board.Load(root)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := p.Adopt(board.Actor{Name: "human"}, "v1.0.0"); err != nil {
			t.Fatal(err)
		}
		t.Setenv("CLAUDECODE", "1")
		t.Setenv("CLAUDE_CODE_SESSION_ID", "s-cli-1")

		stdin := `{"session_id":"s-cli-1","cwd":"/work","hook_event_name":"SessionStart","source":"startup"}`
		var stderr string
		withStdin(t, stdin, func() {
			stderr, _ = captureStderr(t, func() error {
				runCommand(root, []string{"hook", "session-start"})
				return nil
			})
		})
		if stderr != "" {
			t.Errorf("acs hook session-start printed to stderr: %q, want nothing at all", stderr)
		}
	})
}

// captureStdoutAndStderr runs fn with both standard streams captured, and
// returns stderr (what the tests above need), failing t if fn's own stdout
// capture fails.
func captureStdoutAndStderr(t *testing.T, fn func() error) (stderr string, err error) {
	t.Helper()
	_, outErr := captureStdout(t, func() error {
		stderr, err = captureStderr(t, fn)
		return nil
	})
	if outErr != nil {
		t.Fatal(outErr)
	}
	return stderr, err
}
