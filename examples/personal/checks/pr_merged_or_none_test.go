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
// arguments, prints output to stdout, and exits with code.
func fakeGH(t *testing.T, dir, output string, code int) {
	t.Helper()
	script := "#!/bin/sh\nprintf '%s' " + shQuote(output) + "\nexit " + strconv.Itoa(code) + "\n"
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
	cmd := exec.Command("sh", "pr-merged-or-none.sh")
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
	fakeGH(t, dir, `{"state":"MERGED"}`, 0)

	code, _ := runPRMergedOrNone(t, dir, "https://example.com/pr/1")
	if code != 0 {
		t.Errorf("exit code = %d, want 0 (merged)", code)
	}
}

func TestPRMergedOrNoneRefusesWhenOpen(t *testing.T) {
	dir := t.TempDir()
	fakeGH(t, dir, `{"state":"OPEN"}`, 0)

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
	fakeGH(t, dir, "rate limited", 1)

	code, out := runPRMergedOrNone(t, dir, "https://example.com/pr/1")
	if code != 2 {
		t.Errorf("exit code = %d, want 2 (gh failed)", code)
	}
	if !strings.Contains(out, "rate limited") {
		t.Errorf("output = %q, want it to contain the gh error", out)
	}
}

func TestPRMergedOrNoneReadsThePRWhenGHPrintsAHint(t *testing.T) {
	dir := t.TempDir()
	gh := "#!/bin/sh\necho 'hint: a message for an agent' >&2\nprintf '%s' '{\"state\":\"OPEN\"}'\n"
	if err := os.WriteFile(filepath.Join(dir, "gh"), []byte(gh), 0o755); err != nil {
		t.Fatal(err)
	}

	code, out := runPRMergedOrNone(t, dir, "https://example.com/pr/1")

	if code != 1 {
		t.Errorf("exit code = %d, want 1 (open); output %q", code, out)
	}
}
