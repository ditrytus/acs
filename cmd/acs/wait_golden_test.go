package main

import (
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/ditrytus/acs/internal/board"
	"github.com/ditrytus/acs/internal/harness"
)

// waitGoldenFixture makes a project for acs wait's golden-file tests, with
// every event from the human, so a developer caller's plain acs wait
// matches all of them: a task created with a long body (the body must
// never print, only the title), a body edit (only the field name must
// print, never the value), a note longer than the default 200-character
// cut, a decision question longer than the extended 500-character cut, and
// a stopped session whose message tail clears the default cut but stays
// under the extended one, so it must print whole. It returns the root and
// the sequence to wait after, right before the first of these events.
func waitGoldenFixture(t *testing.T) (root string, after int) {
	t.Helper()
	p, root := newWaitProject(t)

	at := func(s string) {
		ts, err := time.Parse(time.RFC3339, s)
		if err != nil {
			t.Fatal(err)
		}
		p.Log.Now = func() time.Time { return ts }
	}

	human := board.Actor{Name: "human"}

	at("2026-01-01T09:00:00Z")
	work, err := p.CreateTask(human, board.NewTask{Title: "work", Type: "feature"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.MoveTask(human, board.Move{ID: work.ID, To: "in-progress"}); err != nil {
		t.Fatal(err)
	}
	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	after = mustEvents(t, s)[len(mustEvents(t, s))-1].Seq()

	at("2026-01-01T09:05:00Z")
	longBody := strings.Repeat("B", 1000)
	edited, err := p.CreateTask(human, board.NewTask{Title: "a task with a long body", Type: "feature", Body: longBody})
	if err != nil {
		t.Fatal(err)
	}

	at("2026-01-01T09:10:00Z")
	if _, err := p.EditTask(human, board.Edit{ID: edited.ID, Body: strings.Repeat("C", 1000), SetBody: true}); err != nil {
		t.Fatal(err)
	}

	at("2026-01-01T09:15:00Z")
	if err := p.NoteTask(human, work.ID, strings.Repeat("A", 250)); err != nil {
		t.Fatal(err)
	}

	at("2026-01-01T09:20:00Z")
	if _, err := p.AskTask(human, board.Ask{ID: work.ID, Text: strings.Repeat("Q", 600)}); err != nil {
		t.Fatal(err)
	}

	at("2026-01-01T09:25:00Z")
	if err := p.RecordHook(human, work.ID, harness.HookStop, harness.HookData{SessionID: "s-1", MessageTail: strings.Repeat("M", 300)}); err != nil {
		t.Fatal(err)
	}

	return root, after
}

// TestRunWaitGoldenFiles locks in acs wait's short output (each event's
// free text cut, per ACS-81) against --full (today's output, in full, per
// [board.Describe]).
func TestRunWaitGoldenFiles(t *testing.T) {
	root, after := waitGoldenFixture(t)
	t.Setenv("ACS_AGENT", "developer")

	for _, tc := range []struct {
		name string
		args []string
	}{
		{"short", []string{"--after", strconv.Itoa(after), "--settle", "0"}},
		{"full", []string{"--after", strconv.Itoa(after), "--full", "--settle", "0"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out, err := captureStdout(t, func() error { return runWait(root, tc.args) })
			if err != nil {
				t.Fatalf("runWait err = %v", err)
			}
			goldenCompare(t, filepath.Join("testdata", "wait."+tc.name+".golden"), out)
		})
	}
}
