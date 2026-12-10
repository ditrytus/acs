package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ditrytus/acs/internal/board"
	"github.com/ditrytus/acs/internal/eventlog"
	"github.com/ditrytus/acs/internal/version"
)

// savedReadsProject makes the project of [logReadsProject] with a saved state
// and, after it, one assumption and one note that the file does not cover.
func savedReadsProject(t *testing.T) string {
	t.Helper()
	if version.Build == version.Release {
		t.Skip("a release build does not read the fixture variables")
	}
	t.Setenv("ACS_FIXTURE_NOW", "2026-01-02T03:04:05Z")
	t.Setenv("ACS_FIXTURE_SAVED_STATE", "")
	root := logReadsProject(t)
	t.Setenv("ACS_FIXTURE_SAVED_STATE", "1")
	asHuman(t)
	acs(t, "list")
	asSession(t, "developer")
	acs(t, "assume", "T-1", "an assumption. Default taken: yes.")
	acs(t, "note", "T-1", "a note after the saved state")
	return root
}

// acs runs the command args and fails the test when it does not succeed.
func acs(t *testing.T, args ...string) {
	t.Helper()
	var code int
	stderr := captureStdoutAndStderrOf(t, func() { code = run(args) })
	if code != 0 {
		t.Fatalf("acs %v: exit %d: %s", args, code, stderr)
	}
}

func captureStdoutAndStderrOf(t *testing.T, fn func()) string {
	t.Helper()
	stderr, _ := captureStdoutAndStderr(t, func() error { fn(); return nil })
	return stderr
}

func TestACommandAppendsTheSameEventAndRendersTheSameBoardWithTheSavedStatePresentAbsentAndBehind(t *testing.T) {
	commands := []struct {
		name  string
		human bool
		args  func(assumption string) []string
	}{
		{name: "note", args: func(string) []string { return []string{"note", "T-1", "the note"} }},
		{name: "assume", args: func(string) []string { return []string{"assume", "T-1", "another. Default taken: no."} }},
		{name: "link", args: func(string) []string { return []string{"link", "T-1", "pr", "https://example.com/pr/1"} }},
		{name: "approve", human: true, args: func(string) []string { return []string{"approve", "T-1"} }},
		{name: "ack", human: true, args: func(string) []string { return []string{"ack", "T-1"} }},
		{name: "reject", human: true, args: func(seq string) []string { return []string{"reject", "T-1", seq, "no"} }},
		{name: "adopt", human: true, args: func(string) []string { return []string{"adopt", "v9.9.9"} }},
		{name: "prompt --ack", args: func(string) []string { return []string{"prompt", "--ack"} }},
		{name: "list", args: func(string) []string { return []string{"list"} }},
	}
	for _, c := range commands {
		t.Run(c.name, func(t *testing.T) {
			base := savedReadsProject(t)
			assumption := fmt.Sprint(stateOf(t, base).Tasks["T-1"].OpenAssumptions()[0].Seq)
			prompt := os.Getenv("ACS_PROMPT_FILE")
			var wrote, boards []string
			for _, mode := range []string{"present", "absent", "behind"} {
				root := t.TempDir()
				if err := os.CopyFS(root, os.DirFS(base)); err != nil {
					t.Fatal(err)
				}
				t.Setenv("ACS_BOARD", root)
				saved := filepath.Join(root, board.SavedStateFile)
				if mode != "behind" {
					if err := os.Remove(saved); err != nil {
						t.Fatal(err)
					}
				}
				if mode == "present" {
					asHuman(t)
					acs(t, "list")
				}
				if c.human {
					asHuman(t)
				} else {
					asSession(t, "developer")
					// A command can write beside the session's prompt file, so
					// each run gets a copy of that folder.
					dir := t.TempDir()
					if err := os.CopyFS(dir, os.DirFS(filepath.Dir(prompt))); err != nil {
						t.Fatal(err)
					}
					t.Setenv("ACS_PROMPT_FILE", filepath.Join(dir, filepath.Base(prompt)))
				}
				asks, decodes := board.EventAsks(), eventlog.Decodes()

				acs(t, c.args(assumption)...)

				if got := board.EventAsks() - asks; got != 0 {
					t.Errorf("%s: acs %s asked for raw events %d times, want 0", mode, c.name, got)
				}
				if got := eventlog.Decodes() - decodes; mode != "absent" && got != 0 {
					t.Errorf("%s: acs %s read the whole log %d times, want 0", mode, c.name, got)
				}
				wrote = append(wrote, lastEventOf(t, root))
				data, err := os.ReadFile(filepath.Join(root, board.BoardFile))
				if err != nil {
					t.Fatal(err)
				}
				boards = append(boards, strings.ReplaceAll(string(data), root, "ROOT"))
			}
			if wrote[0] != wrote[1] || wrote[1] != wrote[2] {
				t.Errorf("different events:\n present: %s\n absent:  %s\n behind:  %s", wrote[0], wrote[1], wrote[2])
			}
			if boards[0] != boards[1] || boards[1] != boards[2] {
				t.Errorf("different board files:\n present:\n%s\n absent:\n%s\n behind:\n%s", boards[0], boards[1], boards[2])
			}
		})
	}
}

// lastEventOf returns the last event of the log of root without its ID.
func lastEventOf(t *testing.T, root string) string {
	t.Helper()
	events, err := eventlog.Open(filepath.Join(root, board.LogFile)).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	e := events[len(events)-1]
	data, err := json.Marshal(e.Data)
	if err != nil {
		t.Fatal(err)
	}
	return fmt.Sprintf("%s %s %s %s %s", e.Sequence, e.Type, e.Subject, e.Actor, data)
}
