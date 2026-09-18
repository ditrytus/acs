package board

import (
	"errors"
	"fmt"
	"os"
	"strings"
)

// A Prompt is the agent and activity prose for a task's current status,
// loaded from the paths that [Project.Prompt] resolved.
type Prompt struct {
	AgentPath    string
	Agent        string
	ActivityPath string
	Activity     string
}

// Prompt returns the prose for the current status of task t: the prose of
// the agent type that owns the status, and the activity prose of the status,
// if any.
//
// The agent prose must exist. The activity prose is empty if the status
// names no activity and the default activities/status/SKILL.md file does
// not exist either; an activity that the status names explicitly must
// exist.
func (p *Project) Prompt(t *Task) (Prompt, error) {
	w := p.Profile.Workflows[t.Workflow]
	st := w.Statuses[t.Status]

	agentPath, err := p.Profile.AgentPromptPath(st.Owner)
	if err != nil {
		return Prompt{}, fmt.Errorf("task %s, status %s: %w", t.ID, t.Status, err)
	}
	agent, err := os.ReadFile(agentPath)
	if err != nil {
		return Prompt{}, fmt.Errorf("agent prose for %s: %w", st.Owner, err)
	}
	out := Prompt{AgentPath: agentPath, Agent: string(agent)}

	activityPath, explicit := p.Profile.ActivityPath(t.Status, st)
	activity, err := os.ReadFile(activityPath)
	switch {
	case err == nil:
		out.ActivityPath, out.Activity = activityPath, string(activity)
	case explicit, !errors.Is(err, os.ErrNotExist):
		return Prompt{}, fmt.Errorf("activity prose for %s: %w", t.Status, err)
	}
	return out, nil
}

// Text returns the agent prose, and, if there is one, a blank line and the
// activity prose after it. It is the raw content that acs prompt prints, fit
// to pipe straight into claude's --append-system-prompt-file.
func (pr Prompt) Text() string {
	if pr.Activity == "" {
		return pr.Agent
	}
	var b strings.Builder
	b.WriteString(pr.Agent)
	if !strings.HasSuffix(pr.Agent, "\n") {
		b.WriteByte('\n')
	}
	b.WriteByte('\n')
	b.WriteString(pr.Activity)
	return b.String()
}
