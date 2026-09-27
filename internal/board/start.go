package board

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/ditrytus/acs/internal/eventlog"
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
		Title:          p.projectSessionTitle(name),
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
			"ACS_AGENT":       name,
			"ACS_BOARD":       p.Root,
			"ACS_PROMPT_HASH": hash,
			"ACS_PROMPT_FILE": promptFile,
		},
		CompactAt:        compactAt(agent),
		KeepQuestionTool: agent.KeepsWindowQuestions(),
	}, nil
}

// Start starts the session for the project-scope agent type named name, or
// refuses if the log already has one recorded live (see [liveSession]):
// unlike [Project.Spawn], which finds and reuses a task's own session
// silently, Start treats an existing live session as a mistake to report,
// not a state to continue past — a human runs it to begin a project-wide
// agent, and a second one running unnoticed is exactly the risk d19 closed
// for a task's own session.
//
// Start is for a human only, always: an agent's own shell must never start
// a second project-scope session behind the one already coordinating it.
//
// forceNew skips the live check and starts a session regardless, for a
// session that hangs; Start still refuses it for anyone but a human, the
// same restriction [Project.Spawn] places on its own --force-new.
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

// decideAndStart makes the refuse-or-start decision and, if it starts a
// session, records it: the work [withSpawnLock] serializes, [Project.Spawn]'s
// own analogue for a task. It folds the log fresh, refuses over
// [liveSession] unless forceNew is set, and otherwise starts a new session
// and records it.
func (p *Project) decideAndStart(ctx context.Context, a Actor, b Backend, plan SpawnPlan, forceNew bool) (SpawnResult, error) {
	res := SpawnResult{Plan: plan, Backend: b.Name()}

	s, err := p.State()
	if err != nil {
		return SpawnResult{}, err
	}

	if !forceNew {
		if ref, live := liveSession(projectEvents(s.Events), plan.Agent, p.Log.Now()); live {
			return SpawnResult{}, fmt.Errorf("%s already has a live session (%s); pass --force-new to start another", plan.Agent, ref)
		}
	}

	plan.Group, plan.Anchor, plan.GroupMembers = p.groupPlan(b, s)

	if err := writeSpawnFiles(p.Root, plan); err != nil {
		return SpawnResult{}, err
	}
	started, startErr := b.Start(ctx, plan)
	if startErr != nil {
		if err := p.recordProjectSpawnFailed(a, res.Backend); err != nil {
			return SpawnResult{}, errors.Join(startErr, err)
		}
		return SpawnResult{}, startErr
	}
	res.Ref, res.Group, res.Warning = started.Ref, started.Group, started.Warning
	if err := p.recordProjectSpawned(a, plan, res); err != nil {
		return SpawnResult{}, err
	}
	return res, nil
}

// recordProjectSpawned appends the session.spawned event for the project
// session that [Project.decideAndStart] just started: [Project.recordSpawned]'s
// own analogue, with no task subject.
func (p *Project) recordProjectSpawned(a Actor, plan SpawnPlan, res SpawnResult) error {
	_, err := p.transact(func(s *State) ([]eventlog.Event, error) {
		e, err := p.event(a, TypeSessionSpawned, "", SessionSpawned{
			Agent: plan.Agent, Name: plan.SessionName, Backend: res.Backend, Ref: res.Ref, Cwd: plan.Cwd, Group: res.Group,
			PromptHash: plan.PromptHash, CompactAt: plan.CompactAt,
		})
		if err != nil {
			return nil, err
		}
		return []eventlog.Event{e}, nil
	})
	return p.explain(err)
}

// recordProjectSpawnFailed appends a session.closed event with the result
// [CloseFailed] after b.Start returned an error for a project session:
// [Project.recordSpawnFailed]'s own analogue, with no task subject.
func (p *Project) recordProjectSpawnFailed(a Actor, backend string) error {
	_, err := p.transact(func(s *State) ([]eventlog.Event, error) {
		e, err := p.event(a, TypeSessionClosed, "", SessionClosed{Backend: backend, Result: CloseFailed})
		if err != nil {
			return nil, err
		}
		return []eventlog.Event{e}, nil
	})
	return p.explain(err)
}
