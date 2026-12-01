package triggers

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const prView = `{"state":"MERGED","mergeCommit":{"oid":"abc123"},"baseRefName":"acs-205-base","url":"https://github.com/o/r/pull/7"}`

// fakeGH writes a `gh` that answers the three calls of the probe: pr view,
// repo view and api compare. A non-empty compareStatus makes compare print
// it; the default branch is "main".
func fakeGH(t *testing.T, view, compareStatus string) string {
	t.Helper()
	return writeGH(t, `#!/bin/sh
case "$1 $2" in
"pr view") printf '%s' '`+view+`' ;;
"repo view") printf 'main' ;;
"api repos/o/r/compare/main...abc123") printf '`+compareStatus+`' ;;
*) echo "unexpected gh call: $*" >&2; exit 1 ;;
esac
`)
}

// writeGH writes script as a `gh` executable and returns its directory.
func writeGH(t *testing.T, script string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "gh"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return dir
}

// runProbe runs the probe at script for the PR of prView, with env added to
// its environment.
func runProbe(t *testing.T, script, ghDir string, env ...string) (int, string, string) {
	t.Helper()
	cmd := exec.Command("sh", script)
	cmd.Env = append(os.Environ(), "PATH="+ghDir+string(os.PathListSeparator)+os.Getenv("PATH"), "ACS_LINK_PR=https://github.com/o/r/pull/7")
	cmd.Env = append(cmd.Env, env...)
	var stdout, stderr strings.Builder
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	code := 0
	if err := cmd.Run(); err != nil {
		ee, ok := err.(*exec.ExitError)
		if !ok {
			t.Fatal(err)
		}
		code = ee.ExitCode()
	}
	return code, stdout.String(), stderr.String()
}

func TestProbePassesAMergeThatTheDefaultBranchContains(t *testing.T) {
	for _, status := range []string{"identical", "behind"} {
		code, out, _ := runProbe(t, "github-pr-merged.sh", fakeGH(t, prView, status))
		if code != 0 || out != "abc123\n" {
			t.Errorf("status %s: exit %d, stdout %q; want 0 and the merge commit", status, code, out)
		}
	}
}

func TestProbeRefusesAMergeThatTheDefaultBranchDoesNotContain(t *testing.T) {
	for _, status := range []string{"ahead", "diverged"} {
		code, out, errOut := runProbe(t, "github-pr-merged.sh", fakeGH(t, prView, status))
		if code != 2 || out != "" {
			t.Errorf("status %s: exit %d, stdout %q; want 2 and nothing", status, code, out)
		}
		for _, want := range []string{"https://github.com/o/r/pull/7", "acs-205-base", "main"} {
			if !strings.Contains(errOut, want) {
				t.Errorf("status %s: stderr %q lacks %q", status, errOut, want)
			}
		}
	}
}

func TestProbeWaitsForAPRThatIsNotMerged(t *testing.T) {
	code, out, _ := runProbe(t, "github-pr-merged.sh", fakeGH(t, `{"state":"OPEN"}`, ""))
	if code != 1 || out != "" {
		t.Errorf("exit %d, stdout %q; want 1 and nothing", code, out)
	}
}
