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
	c, err := p.compose(role, []profile.StatusRef{ref})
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
	parts, err := p.composeParts(role, []profile.StatusRef{ref})
	if err != nil {
		return nil, fmt.Errorf("task %s, status %s: %w", t.ID, t.Status, err)
	}
	return parts, nil
}

// taskPromptParts is [Project.PromptParts] for the agent type agent: the
// parts of the status that t is in when agent owns it, and otherwise the
// parts of the status that the session of agent on t was spawned into.
// [Project.PlanSpawn] hands a session these parts. The stale notice, the
// prompt state of a session, `acs prompt --diff` and `acs prompt --ack`
// compare the session's reference with them.
func (p *Project) taskPromptParts(t *Task, agent string) ([]ComposedPart, error) {
	if role, _, err := p.taskPromptRef(t); err == nil && role == agent {
		return p.PromptParts(t)
	}
	var refs []profile.StatusRef
	if status := p.spawnStatus(t, agent); status != "" {
		refs = append(refs, profile.StatusRef{Workflow: t.Workflow, Status: status})
	}
	return p.composeParts(agent, refs)
}

// spawnStatus returns the status that the latest session of agent on t was
// spawned into, "" when the log records none. [Project.Up] resumes a session
// while another role has the task, so the search goes back to the latest
// status that agent owns. When the profile gives agent none of them, the
// latest one that the workflow still has applies.
func (p *Project) spawnStatus(t *Task, agent string) string {
	w, ok := p.Profile.Workflows[t.Workflow]
	if !ok {
		return ""
	}
	latest := ""
	for i := len(t.Sessions) - 1; i >= 0; i-- {
		s := t.Sessions[i]
		st, ok := w.Statuses[s.SpawnStatus]
		if s.Agent != agent || !ok {
			continue
		}
		if st.Owner == agent {
			return s.SpawnStatus
		}
		if latest == "" {
			latest = s.SpawnStatus
		}
	}
	return latest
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
