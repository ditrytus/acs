package main

import (
	"strings"
	"testing"

	"github.com/ditrytus/acs/internal/board"
)

// TestRunCheckWarnsOnVersionAdoptionEveryTime proves acceptance criterion
// 5: `acs check` warns, on stderr, when the running binary's version
// differs from the version this project adopted, and does so again on a
// second, unrelated run — unlike [Project.CheckVersion]'s own one-shot
// notice, `acs check` has no session to throttle it against.
func TestRunCheckWarnsOnVersionAdoptionEveryTime(t *testing.T) {
	withVersion(t, "v2.0.0")
	p, root := newWaitProject(t)
	if _, err := p.Adopt(board.Actor{Name: "human"}, "v1.0.0"); err != nil {
		t.Fatal(err)
	}

	for i := range 2 {
		_, stderr := runCheckCapturingBoth(t, root)
		if !strings.Contains(stderr, "acs is v2.0.0") || !strings.Contains(stderr, "adopted v1.0.0") {
			t.Errorf("round %d: acs check stderr = %q, want the version warning every time", i, stderr)
		}
	}
}

// TestRunCheckSaysNothingOnceVersionsMatch proves the warning goes away
// once the project's adopted version matches the running binary's own.
func TestRunCheckSaysNothingOnceVersionsMatch(t *testing.T) {
	withVersion(t, "v2.0.0")
	p, root := newWaitProject(t)
	if _, err := p.Adopt(board.Actor{Name: "human"}, "v2.0.0"); err != nil {
		t.Fatal(err)
	}

	_, stderr := runCheckCapturingBoth(t, root)
	if strings.Contains(stderr, "acs is") {
		t.Errorf("acs check stderr = %q, want no version warning: the versions already match", stderr)
	}
}

// runCheckCapturingBoth runs `acs check` against root and returns its
// stdout and stderr.
func runCheckCapturingBoth(t *testing.T, root string) (stdout, stderr string) {
	t.Helper()
	stdout, err := captureStdout(t, func() error {
		var innerErr error
		stderr, innerErr = captureStderr(t, func() error { return runCheck(root, nil) })
		return innerErr
	})
	if err != nil {
		t.Fatalf("runCheck = %v", err)
	}
	return stdout, stderr
}
