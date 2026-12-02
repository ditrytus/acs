package board

import (
	"strings"
	"testing"
)

func TestPrompt(t *testing.T) {
	t.Parallel()
	p := newProject(t, "testdata/prompt/profile.yaml")

	got, err := p.Prompt(&Task{ID: "T-1", Workflow: "w", Status: "has-activity"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got.Text, "developer prose") {
		t.Errorf("Text = %q, want the developer's own agent prose", got.Text)
	}
	if !strings.Contains(got.Text, "has-activity prose") {
		t.Errorf("Text = %q, want has-activity's own activity prose, standing in as the note", got.Text)
	}

	if _, err := p.Prompt(&Task{ID: "T-2", Workflow: "w", Status: "no-activity"}); err != nil {
		t.Errorf("a status with no activity and no default file must still compose: %v", err)
	}

	if _, err := p.Prompt(&Task{ID: "T-3", Workflow: "w", Status: "bad-activity"}); err == nil {
		t.Error("an explicit activity file that does not exist must be an error")
	}

	got, err = p.Prompt(&Task{ID: "T-4", Workflow: "w", Status: "via-planner"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got.Text, "planner prose") {
		t.Errorf("agent.prompt override: Text = %q, want the planner's own custom prose", got.Text)
	}

	if _, err := p.Prompt(&Task{ID: "T-5", Workflow: "w", Status: "via-ghost"}); err == nil {
		t.Error("an agent prose file that does not exist must be an error")
	}

	if _, err := p.Prompt(&Task{ID: "T-6", Workflow: "w", Status: "no-owner"}); err == nil {
		t.Error("a status without an owner must be an error")
	}
}
