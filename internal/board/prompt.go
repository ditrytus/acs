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
	role, ref, err := p.taskPromptRef(t)
	if err != nil {
		return Composed{}, err
	}
	c, err := p.compose(role, []profile.StatusRef{ref}, t)
	if err != nil {
		return Composed{}, fmt.Errorf("task %s, status %s: %w", t.ID, t.Status, err)
	}
	return c, nil
}

// PromptParts returns the same composed prompt as [Project.Prompt], as its
// own named [ComposedPart]s: a spawn hands a session their joined text and
// keeps the parts as the session's stale-prompt reference.
func (p *Project) PromptParts(t *Task) ([]ComposedPart, error) {
	role, ref, err := p.taskPromptRef(t)
	if err != nil {
		return nil, err
	}
	parts, err := p.composeParts(role, []profile.StatusRef{ref}, t)
	if err != nil {
		return nil, fmt.Errorf("task %s, status %s: %w", t.ID, t.Status, err)
	}
	return parts, nil
}

// taskPromptParts is [Project.PromptParts] for a session of the agent type
// agent: the parts of the status that t is in when agent owns it, and
// otherwise the parts of spawnStatus, the session's own
// [Session.SpawnStatus]. With no such status in the workflow, the parts hold
// no status entry. [Project.PlanSpawn] hands a session these parts. The
// stale notice, the prompt state of a session, `acs prompt --diff` and `acs
// prompt --ack` compare the session's reference with them.
func (p *Project) taskPromptParts(t *Task, agent, spawnStatus string) ([]ComposedPart, error) {
	if role, _, err := p.taskPromptRef(t); err == nil && role == agent {
		return p.PromptParts(t)
	}
	return p.composeParts(agent, p.taskPromptRefs(t, agent, spawnStatus), t)
}

// taskPromptRefs returns the status entries of [Project.taskPromptParts].
func (p *Project) taskPromptRefs(t *Task, agent, spawnStatus string) []profile.StatusRef {
	if role, ref, err := p.taskPromptRef(t); err == nil && role == agent {
		return []profile.StatusRef{ref}
	}
	if w, ok := p.Profile.Workflows[t.Workflow]; ok {
		if _, ok := w.Statuses[spawnStatus]; ok {
			return []profile.StatusRef{{Workflow: t.Workflow, Status: spawnStatus}}
		}
	}
	return nil
}

// taskPromptRef resolves task t's current status to the role that owns it
// and the one [profile.StatusRef] that names it, the shared first step of
// [Project.Prompt] and [Project.PromptParts].
func (p *Project) taskPromptRef(t *Task) (role string, ref profile.StatusRef, err error) {
	w, ok := p.Profile.Workflows[t.Workflow]
	if !ok {
		return "", profile.StatusRef{}, fmt.Errorf("task %s: workflow %q does not exist", t.ID, t.Workflow)
	}
	st, ok := w.Statuses[t.Status]
	if !ok {
		return "", profile.StatusRef{}, fmt.Errorf("task %s: status %q does not exist", t.ID, t.Status)
	}
	if st.Owner == "" {
		return "", profile.StatusRef{}, fmt.Errorf("task %s, status %s: the status has no owner", t.ID, t.Status)
	}
	return st.Owner, profile.StatusRef{Workflow: t.Workflow, Status: t.Status}, nil
}
