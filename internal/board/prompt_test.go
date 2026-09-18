package board

import (
	"path/filepath"
	"testing"
)

func TestPrompt(t *testing.T) {
	p := newProject(t, "testdata/prompt/profile.yaml")
	dir := filepath.Dir(p.Profile.Path)

	got, err := p.Prompt(&Task{ID: "T-1", Workflow: "w", Status: "has-activity"})
	if err != nil {
		t.Fatal(err)
	}
	if got.AgentPath != filepath.Join(dir, "agents/developer.md") || got.Agent != "developer prose\n" {
		t.Errorf("agent = %+v", got)
	}
	if got.ActivityPath != filepath.Join(dir, "activities/has-activity/SKILL.md") || got.Activity != "has-activity prose\n" {
		t.Errorf("activity = %+v", got)
	}

	got, err = p.Prompt(&Task{ID: "T-2", Workflow: "w", Status: "no-activity"})
	if err != nil || got.Activity != "" {
		t.Errorf("a status with no activity and no default file must load with no activity: %+v, %v", got, err)
	}

	if _, err := p.Prompt(&Task{ID: "T-3", Workflow: "w", Status: "bad-activity"}); err == nil {
		t.Error("an explicit activity file that does not exist must be an error")
	}

	got, err = p.Prompt(&Task{ID: "T-4", Workflow: "w", Status: "via-planner"})
	if err != nil || got.Agent != "planner prose\n" {
		t.Errorf("agent.prompt override: got = %+v, %v", got, err)
	}

	if _, err := p.Prompt(&Task{ID: "T-5", Workflow: "w", Status: "via-ghost"}); err == nil {
		t.Error("an agent prose file that does not exist must be an error")
	}

	if _, err := p.Prompt(&Task{ID: "T-6", Workflow: "w", Status: "no-owner"}); err == nil {
		t.Error("a status without an owner must be an error")
	}
}

func TestPromptText(t *testing.T) {
	cases := []struct {
		name string
		pr   Prompt
		want string
	}{
		{"agent only", Prompt{Agent: "agent prose\n"}, "agent prose\n"},
		{"agent and activity", Prompt{Agent: "agent prose\n", Activity: "activity prose\n"}, "agent prose\n\nactivity prose\n"},
		{"agent with no trailing newline", Prompt{Agent: "agent prose", Activity: "activity prose\n"}, "agent prose\n\nactivity prose\n"},
	}
	for _, c := range cases {
		if got := c.pr.Text(); got != c.want {
			t.Errorf("%s: Text() = %q, want %q", c.name, got, c.want)
		}
	}
}
