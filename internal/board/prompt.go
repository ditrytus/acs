package board

import (
	"fmt"

	"github.com/ditrytus/acs/internal/profile"
)

// Prompt returns the composed prompt for the owner of task t's current
// status, for that one status: the same text [Project.ComposePrompt]
// builds for that owner with status as the filter. This is the prompt
// `acs prompt ID` prints, and the one `acs spawn` and the agent.spawn
// action hand a new session.
func (p *Project) Prompt(t *Task) (Composed, error) {
	w, ok := p.Profile.Workflows[t.Workflow]
	if !ok {
		return Composed{}, fmt.Errorf("task %s: workflow %q does not exist", t.ID, t.Workflow)
	}
	st, ok := w.Statuses[t.Status]
	if !ok {
		return Composed{}, fmt.Errorf("task %s: status %q does not exist", t.ID, t.Status)
	}
	if st.Owner == "" {
		return Composed{}, fmt.Errorf("task %s, status %s: the status has no owner", t.ID, t.Status)
	}
	c, err := p.compose(st.Owner, []profile.StatusRef{{Workflow: t.Workflow, Status: t.Status}})
	if err != nil {
		return Composed{}, fmt.Errorf("task %s, status %s: %w", t.ID, t.Status, err)
	}
	return c, nil
}
