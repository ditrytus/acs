package main

import (
	"strings"
	"testing"

	"github.com/ditrytus/acs/internal/board"
)

func TestRunCreateWithLabelSetsLabel(t *testing.T) {
	p, root := newWaitProject(t)
	t.Setenv("ACS_AGENT", "developer")

	out, err := captureStdout(t, func() error {
		return runCreate(root, []string{"--title", "work", "--type", "feature", "--label", "initiative=acs-96"})
	})
	if err != nil {
		t.Fatalf("runCreate err = %v", err)
	}
	id := strings.Fields(out)[0]

	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	if got := s.Tasks[id].Labels["initiative"]; got != "acs-96" {
		t.Errorf("Labels[initiative] = %q, want acs-96", got)
	}
}

func TestRunCreateWithLabelMissingEqualsIsAnError(t *testing.T) {
	_, root := newWaitProject(t)
	t.Setenv("ACS_AGENT", "developer")
	if err := runCreate(root, []string{"--title", "work", "--type", "feature", "--label", "initiative"}); err == nil {
		t.Error("a --label with no = must be an error")
	}
}

func TestRunEditLabelSetsReplacesAndUnlabels(t *testing.T) {
	p, root := newWaitProject(t)
	task, err := p.CreateTask(board.Actor{Name: "human"}, board.NewTask{Title: "work", Type: "feature"})
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("ACS_AGENT", "coordinator") // owner of "new", the task's initial status

	if _, err := captureStdout(t, func() error {
		return runEdit(root, []string{task.ID, "--label", "initiative=acs-96", "--label", "repo=acs"})
	}); err != nil {
		t.Fatalf("runEdit err = %v", err)
	}
	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	if got := s.Tasks[task.ID].Labels; got["initiative"] != "acs-96" || got["repo"] != "acs" {
		t.Fatalf("Labels = %v", got)
	}

	// A second set of the same name replaces it.
	if _, err := captureStdout(t, func() error {
		return runEdit(root, []string{task.ID, "--label", "initiative=acs-97"})
	}); err != nil {
		t.Fatalf("runEdit err = %v", err)
	}
	s, err = p.State()
	if err != nil {
		t.Fatal(err)
	}
	if got := s.Tasks[task.ID].Labels["initiative"]; got != "acs-97" {
		t.Errorf("Labels[initiative] = %q, want acs-97", got)
	}

	// --unlabel removes it.
	if _, err := captureStdout(t, func() error {
		return runEdit(root, []string{task.ID, "--unlabel", "repo"})
	}); err != nil {
		t.Fatalf("runEdit err = %v", err)
	}
	s, err = p.State()
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := s.Tasks[task.ID].Labels["repo"]; ok {
		t.Error("--unlabel must remove the label")
	}
}

// TestRunListLabelFiltersRequireAll proves acceptance criterion 1: a filter
// with two labels lists only tasks that carry both.
func TestRunListLabelFiltersRequireAll(t *testing.T) {
	p, root := newWaitProject(t)
	human := board.Actor{Name: "human"}
	both, err := p.CreateTask(human, board.NewTask{Title: "both", Type: "feature",
		Labels: map[string]string{"initiative": "acs-96", "repo": "acs"}})
	if err != nil {
		t.Fatal(err)
	}
	oneOnly, err := p.CreateTask(human, board.NewTask{Title: "one only", Type: "feature",
		Labels: map[string]string{"initiative": "acs-96"}})
	if err != nil {
		t.Fatal(err)
	}

	out, err := captureStdout(t, func() error {
		return runList(root, []string{"--label", "initiative=acs-96", "--label", "repo=acs"})
	})
	if err != nil {
		t.Fatalf("runList err = %v", err)
	}
	if !strings.Contains(out, both.ID) {
		t.Errorf("output = %q, want %s (carries both labels)", out, both.ID)
	}
	if strings.Contains(out, oneOnly.ID) {
		t.Errorf("output = %q, must not contain %s (carries only one label)", out, oneOnly.ID)
	}
}
