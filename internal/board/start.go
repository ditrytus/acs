package board

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/ditrytus/acs/internal/harness"
)

// startMessage is the first message every session that [Project.Start]
// begins gets, regardless of its agent type: the root's own prose already
// says what the start of a session is (agents/coordinator.md's "At the
// start of a session"), so this is a pointer, never the content, the same
// rule the root gives waking a session.
const startMessage = "Start: read the board."

// PlanStart resolves the session for the project-scope agent type named
// name: the coordinator, always available, or a different project-scope
// type the profile declares, such as an architect. Unlike
// [Project.PlanSpawn], there is no task: the session always starts in the
// project root, and its first message is the fixed [startMessage].
func (p *Project) PlanStart(name, permissionMode string) (SpawnPlan, error) {
	agent, ok := p.Profile.Agents[name]
	if !ok || !agent.IsProjectScope() {
		return SpawnPlan{}, fmt.Errorf("%q is not a project-scope agent type (known: %s)", name, strings.Join(p.Profile.ProjectScopeAgentNames(), ", "))
	}

	h, err := harness.Get(p.Profile.AgentHarnessName(name))
	if err != nil {
		return SpawnPlan{}, err
	}
	if err := h.ValidateModel(agent.Model); err != nil {
		return SpawnPlan{}, err
	}
	if permissionMode == "" {
		permissionMode = h.DefaultPermissionMode()
	}
	if err := h.ValidatePermissionMode(permissionMode); err != nil {
		return SpawnPlan{}, err
	}

	parts, err := p.ComposePromptParts(name, "")
	if err != nil {
		return SpawnPlan{}, err
	}
	text := joinParts(parts)
	hash := hashText(text)

	session := fmt.Sprintf("acs-%s-%s", p.Config.Name, name)
	promptFile := filepath.Join(p.Root, PromptDir, session+".md")
	return SpawnPlan{
		Place:          p.projectPlace(name),
		SessionName:    session,
		Agent:          name,
		Cwd:            p.Root,
		Model:          agent.Model,
		PermissionMode: permissionMode,
		Harness:        h.Name(),
		PromptFile:     promptFile,
		ScriptFile:     filepath.Join(p.Root, PromptDir, session+".sh"),
		PromptText:     text,
		PromptParts:    parts,
		PromptHash:     hash,
		Message:        startMessage,
		Env: map[string]string{
			"ACS_AGENT":                name,
			"ACS_BOARD":                p.Root,
			"ACS_PROMPT_HASH":          hash,
			"ACS_PROMPT_FILE":          promptFile,
			"OTEL_RESOURCE_ATTRIBUTES": p.resourceAttributes("", name),
		},
		CompactAt:        compactAt(agent),
		KeepQuestionTool: agent.KeepsWindowQuestions(),
	}, nil
}

// Start starts the session for the project-scope agent type named name,
// by the one decision that [Project.Spawn] shares ([decideSession]):
//
//   - The log holds no session of name, or acs closed the last one: Start
//     starts a fresh one.
//   - The harness process of the last session runs: Start refuses. Unlike
//     [Project.Spawn], which finds and wakes a task's own session, Start
//     treats a live session as a mistake to report — a human runs it to
//     begin a project-wide agent, and a second one running unnoticed is
//     exactly the risk d19 closed for a task's own session. A window that
//     the backend finds by title does not change this; the process decides.
//   - The last session is not closed, and its process is gone or its hook
//     session ended: Start closes its windows and resumes it in a new window
//     at the same place ([Project.startOrRevive]), or starts a fresh one,
//     with res.Note saying why, when the log has no harness session ID.
//
// Start is for a human only, always: an agent's own shell must never start
// a second project-scope session behind the one already coordinating it.
//
// forceNew skips the live and workspace checks and starts a session
// regardless, for a session that hangs; Start still refuses it for anyone
// but a human, the same restriction [Project.Spawn] places on its own
// --force-new.
func (p *Project) Start(ctx context.Context, a Actor, b Backend, name, permissionMode string, forceNew bool) (SpawnResult, error) {
	if !a.IsHuman() {
		return SpawnResult{}, errors.New("acs start is for a human only; an agent's own shell must not start a project session")
	}
	plan, err := p.PlanStart(name, permissionMode)
	if err != nil {
		return SpawnResult{}, err
	}

	var res SpawnResult
	err = withSpawnLock(p.Root, "", plan.Agent, func() error {
		var err error
		res, err = p.decideAndStart(ctx, a, b, plan, forceNew)
		return err
	})
	if err != nil {
		return SpawnResult{}, err
	}
	res.Confirmed, res.ConfirmError = b.Confirm(ctx, res.Ref)
	return res, nil
}

// decideAndStart makes the refuse-or-start-or-resume decision and, if it
// starts a session, records it: the work [withSpawnLock] serializes,
// [Project.Spawn]'s own analogue for a task. It reads the state fresh and
// decides with [decideSession] over the project's own events, unless
// forceNew is set.
func (p *Project) decideAndStart(ctx context.Context, a Actor, b Backend, plan SpawnPlan, forceNew bool) (SpawnResult, error) {
	res := SpawnResult{Plan: plan, Backend: b.Name()}

	s, err := p.State()
	if err != nil {
		return SpawnResult{}, err
	}

	var d sessionDecision
	if !forceNew {
		events, err := s.Events()
		if err != nil {
			return SpawnResult{}, err
		}
		d = p.decide(projectEvents(events), plan.Agent)
		if d.Kind == sessionAlive {
			return SpawnResult{}, fmt.Errorf("%s already has a live session (%s); pass --force-new to start another", plan.Agent, d.Ref)
		}
	}
	return p.startOrRevive(ctx, a, b, "", plan, s, d, projectRestoreMessage, res)
}
