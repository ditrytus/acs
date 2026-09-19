package main

import (
	"strings"
	"testing"

	"github.com/ditrytus/acs/internal/board"
)

func TestRunLinkRecordsAndShowsInState(t *testing.T) {
	p, root := newWaitProject(t)
	task, err := p.CreateTask(board.Actor{Name: "human"}, board.NewTask{Title: "work", Type: "feature"})
	if err != nil {
		t.Fatal(err)
	}

	t.Setenv("ACS_AGENT", "developer")
	out, runErr := captureStdout(t, func() error {
		return runLink(root, []string{task.ID, "pr", "https://example.com/pr/1"})
	})
	if runErr != nil {
		t.Fatalf("runLink err = %v", runErr)
	}
	if !strings.Contains(out, task.ID) || !strings.Contains(out, "pr") || !strings.Contains(out, "https://example.com/pr/1") {
		t.Errorf("output = %q", out)
	}

	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	if got := s.Tasks[task.ID].Links["pr"]; got != "https://example.com/pr/1" {
		t.Errorf("Links[pr] = %q, want the linked URL", got)
	}
}

func TestRunLinkRefusesTheWrongArgumentCount(t *testing.T) {
	_, root := newWaitProject(t)
	t.Setenv("ACS_AGENT", "developer")
	if err := runLink(root, []string{"T-1", "pr"}); err == nil {
		t.Error("a missing URL must be an error")
	}
}
