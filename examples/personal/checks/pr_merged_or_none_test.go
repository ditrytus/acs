// Package checks tests the example check scripts in this directory.
package checks

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// fakeGH writes a fake `gh` executable at dir/gh: it ignores its
// arguments, prints errOutput to stderr and then output to stdout, and
// exits with code. The order is that of gh, which prints a hint before its
// answer.
func fakeGH(t *testing.T, dir, output, errOutput string, code int) {
	t.Helper()
	script := "#!/bin/sh\nprintf '%s' " + shQuote(errOutput) + " >&2\nprintf '%s' " + shQuote(output) + "\nexit " + strconv.Itoa(code) + "\n"
	if err := os.WriteFile(filepath.Join(dir, "gh"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
}

// shQuote wraps s in single quotes for a POSIX shell command line.
func shQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// runPRMergedOrNone runs pr-merged-or-none.sh with ghDir prepended to PATH,
// so the script's `gh` calls reach the fake gh in ghDir instead of any real
// gh on the machine. With link == "", ACS_LINK_PR is left unset.
func runPRMergedOrNone(t *testing.T, ghDir, link string) (exitCode int, output string) {
	t.Helper()
	return runCheck(t, "pr-merged-or-none.sh", ghDir, link)
}

// runCheck is runPRMergedOrNone for the copy of the check at script.
func runCheck(t *testing.T, script, ghDir, link string) (exitCode int, output string) {
	t.Helper()
	cmd := exec.Command("sh", script)
	env := append(os.Environ(), "PATH="+ghDir+string(os.PathListSeparator)+os.Getenv("PATH"))
	if link != "" {
		env = append(env, "ACS_LINK_PR="+link)
	}
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	if err == nil {
		return 0, string(out)
	}
	exitErr, ok := err.(*exec.ExitError)
	if !ok {
		t.Fatal(err)
	}
	return exitErr.ExitCode(), string(out)
}

func TestPRMergedOrNoneExitsZeroWithNoLink(t *testing.T) {
	code, _ := runPRMergedOrNone(t, t.TempDir(), "")
	if code != 0 {
		t.Errorf("exit code = %d, want 0 (no pr link)", code)
	}
}

func TestPRMergedOrNoneExitsZeroWhenMerged(t *testing.T) {
	dir := t.TempDir()
	fakeGH(t, dir, `{"state":"MERGED"}`, "", 0)

	code, _ := runPRMergedOrNone(t, dir, "https://example.com/pr/1")
	if code != 0 {
		t.Errorf("exit code = %d, want 0 (merged)", code)
	}
}

func TestPRMergedOrNoneRefusesWhenOpen(t *testing.T) {
	dir := t.TempDir()
	fakeGH(t, dir, `{"state":"OPEN"}`, "", 0)

	code, out := runPRMergedOrNone(t, dir, "https://example.com/pr/1")
	if code != 1 {
		t.Errorf("exit code = %d, want 1 (open)", code)
	}
	want := "PR https://example.com/pr/1 is open. Merge it on GitHub; the board follows within a minute. To send the task back, submit a review with comments."
	if !strings.Contains(out, want) {
		t.Errorf("output = %q, want it to contain %q", out, want)
	}
}

func TestPRMergedOrNoneErrorsWhenGHFails(t *testing.T) {
	dir := t.TempDir()
	fakeGH(t, dir, "", "rate limited\n", 1)

	code, out := runPRMergedOrNone(t, dir, "https://example.com/pr/1")
	if code != 2 {
		t.Errorf("exit code = %d, want 2 (gh failed)", code)
	}
	if out != "rate limited\n" {
		t.Errorf("output = %q, want the gh error alone", out)
	}
}

func TestPRMergedOrNoneReadsThePRWhenGHPrintsAHint(t *testing.T) {
	dir := t.TempDir()
	fakeGH(t, dir, `{"state":"OPEN"}`, "hint: a message for an agent\n", 0)

	code, out := runPRMergedOrNone(t, dir, "https://example.com/pr/1")

	if code != 1 {
		t.Errorf("exit code = %d, want 1 (open); output %q", code, out)
	}
}

func TestPRMergedOrNoneErrorsWhenItsLibraryIsMissing(t *testing.T) {
	script := filepath.Join(t.TempDir(), "pr-merged-or-none.sh")
	data, err := os.ReadFile("pr-merged-or-none.sh")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(script, data, 0o755); err != nil {
		t.Fatal(err)
	}

	code, out := runCheck(t, script, t.TempDir(), "https://example.com/pr/1")

	if code != 2 || !strings.Contains(out, "gh-out.sh") {
		t.Errorf("exit code = %d, output %q; want 2 and the missing file", code, out)
	}
}
