package board

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/ditrytus/acs/internal/eventlog"
	"github.com/ditrytus/acs/internal/harness"
)

// lookPath is [exec.LookPath], as a variable so that [chooseBackend] can
// take a fake in tests.
var lookPath = exec.LookPath

// PromptDir is the directory, relative to the project root, where Spawn
// writes the prompt and launcher files it hands to a new session. It is
// added to .gitignore next to [LogFile] and [BoardFile].
const PromptDir = "prompts"

// DefaultPermissionMode returns the permission mode that [Project.Spawn]
// uses when the caller does not choose one, for the harness that a profile
// uses when it names none.
func DefaultPermissionMode() string {
	h, err := harness.Get("")
	if err != nil {
		return ""
	}
	return h.DefaultPermissionMode()
}

// PermissionModes lists the permission modes that the harness a profile uses
// when it names none accepts.
func PermissionModes() []string {
	h, err := harness.Get("")
	if err != nil {
		return nil
	}
	return h.PermissionModes()
}

// A SpawnPlan is everything a [Backend] needs to start one agent session.
// [Project.PlanSpawn] resolves it from a task and its profile; nothing in it
// is derived later.
type SpawnPlan struct {
	Title          string // the session's human title, for example "ACS-6 developer"
	SessionName    string // the session's --name, for example "acs-acs-ACS-6-developer"
	Agent          string // the agent type that owns the session
	Cwd            string
	Model          string
	PermissionMode string
	Harness        string // the name of the harness that runs this session
	PromptFile     string // where the agent and activity prose is written
	ScriptFile     string // where the launcher script is written
	PromptText     string
	Message        string
	Env            map[string]string
}

// PlanSpawn resolves the session that owns task t's current status: its
// name, its model, its prompt, and the environment it must start with. cwd
// is the task's worktree, and it must already exist; PlanSpawn does not
// create it. permissionMode defaults to the harness's own default if it is
// empty, and it must otherwise be one the harness accepts.
func (p *Project) PlanSpawn(t *Task, cwd, permissionMode string) (SpawnPlan, error) {
	if cwd == "" {
		return SpawnPlan{}, errors.New("spawn needs a working directory: the task's worktree")
	}
	if info, err := os.Stat(cwd); err != nil || !info.IsDir() {
		return SpawnPlan{}, fmt.Errorf("the directory %q does not exist; create the task's worktree first", cwd)
	}

	w := p.Profile.Workflows[t.Workflow]
	st := w.Statuses[t.Status]
	agent, ok := p.Profile.Agents[st.Owner]
	if !ok || agent.IsProjectScope() {
		return SpawnPlan{}, p.spawnRefusal(t.ID, t.Status, st.Owner)
	}

	h, err := harness.Get(p.Profile.AgentHarnessName(st.Owner))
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

	pr, err := p.Prompt(t)
	if err != nil {
		return SpawnPlan{}, err
	}

	session := fmt.Sprintf("acs-%s-%s-%s", p.Config.Name, t.ID, st.Owner)
	return SpawnPlan{
		Title:          t.ID + " " + st.Owner,
		SessionName:    session,
		Agent:          st.Owner,
		Cwd:            cwd,
		Model:          agent.Model,
		PermissionMode: permissionMode,
		Harness:        h.Name(),
		PromptFile:     filepath.Join(p.Root, PromptDir, session+".md"),
		ScriptFile:     filepath.Join(p.Root, PromptDir, session+".sh"),
		PromptText:     pr.Text(),
		Message:        fmt.Sprintf("You are the %s of %s. Start with: acs show %s", st.Owner, t.ID, t.ID),
		Env: map[string]string{
			"ACS_AGENT": st.Owner,
			"ACS_TASK":  t.ID,
			"ACS_BOARD": p.Root,
		},
	}, nil
}

// spawnRefusal returns the error [Project.PlanSpawn] gives for a status
// whose owner is not a task-scope agent type: a human, the coordinator, the
// system, a project-scope agent type, or no owner at all. acs spawn starts
// only a task-scope agent's own session; starting the coordinator or the
// architect this way would give a project a second one.
func (p *Project) spawnRefusal(id, status, owner string) error {
	who := "nobody"
	if owner != "" {
		who = "the " + owner
	}
	return fmt.Errorf("%s is in '%s', which %s owns; acs spawn starts only task agents (%s)",
		id, status, who, strings.Join(p.Profile.TaskScopeAgentNames(), ", "))
}

// A Backend starts and locates agent sessions on this machine. cmux backs it
// on a machine that has cmux; a plain terminal backs it elsewhere. See
// [DefaultBackend].
type Backend interface {
	// Name identifies the backend, for messages, and for the events that
	// [Project.Spawn] and [Project.agentsClose] record.
	Name() string
	// Find looks for a running session titled title. found is false if the
	// backend found no match, or if it cannot search at all.
	Find(ctx context.Context, title string) (ref string, found bool, err error)
	// Start launches the session that plan describes and returns a
	// reference to it. The reference's form is backend-specific.
	Start(ctx context.Context, plan SpawnPlan) (ref string, err error)
	// Confirm checks, best-effort, that ref is running. confirmed is false
	// if the backend could not tell, which is not by itself an error that
	// [Project.Spawn] returns: the session may still be starting, or the
	// backend may simply have no way to check.
	Confirm(ctx context.Context, ref string) (confirmed bool, err error)
	// Close closes ref's session, for agents.close. result is one of
	// [CloseClosed], [CloseGone] or [CloseCannotClose]; none of the three is
	// itself an error, only a genuine failure to ask the backend is.
	Close(ctx context.Context, ref string) (result string, err error)
}

// CloseResult values that [Backend.Close] reports, and that a session.closed
// event records: none of the three is a failure.
const (
	CloseClosed      = "closed"       // the backend closed the session now
	CloseGone        = "gone"         // the session was already gone
	CloseCannotClose = "cannot-close" // this backend has no way to close a session by reference
)

// A SpawnResult tells what [Project.Spawn] did.
type SpawnResult struct {
	Plan         SpawnPlan
	Backend      string
	Reused       bool
	Ref          string
	Confirmed    bool
	ConfirmError error
}

// Spawn starts the session that owns task t's current status.
//
// If the status has instance: reuse, Spawn first asks b to find a session
// already titled with the plan's title; if it finds one, Spawn reports it as
// reused and starts nothing, and records no event: nothing changed. Otherwise
// Spawn writes the plan's prompt and launcher files under [PromptDir] and
// asks b to start the session, records a session.spawned event, and asks b
// to confirm it, best-effort: a confirmation failure is recorded on the
// result, not returned as an error, because the session can still be
// starting up.
func (p *Project) Spawn(ctx context.Context, a Actor, b Backend, t *Task, cwd, permissionMode string) (SpawnResult, error) {
	res, err := p.doSpawn(ctx, b, t, cwd, permissionMode)
	if err != nil {
		return SpawnResult{}, err
	}
	if res.Reused {
		return res, nil
	}
	if err := p.recordSpawned(a, t.ID, res.Plan, res); err != nil {
		return SpawnResult{}, err
	}
	res.Confirmed, res.ConfirmError = b.Confirm(ctx, res.Ref)
	return res, nil
}

// doSpawn does the work that starting or finding a session needs, without
// recording the session.spawned event or confirming it. [Project.Spawn]
// records the event itself, right after doSpawn returns, because it makes
// its own log entry. [Project.agentSpawnAction] instead turns the result
// into an actionExtra, so that the event commits atomically with the
// action.ran event and the move, the same as agents.close's session.closed
// events.
func (p *Project) doSpawn(ctx context.Context, b Backend, t *Task, cwd, permissionMode string) (SpawnResult, error) {
	plan, err := p.PlanSpawn(t, cwd, permissionMode)
	if err != nil {
		return SpawnResult{}, err
	}
	res := SpawnResult{Plan: plan, Backend: b.Name()}

	w := p.Profile.Workflows[t.Workflow]
	if w.Statuses[t.Status].Instance == "reuse" {
		ref, found, err := b.Find(ctx, plan.Title)
		if err != nil {
			return SpawnResult{}, fmt.Errorf("looking for an existing session: %w", err)
		}
		if found {
			res.Reused, res.Ref = true, ref
			return res, nil
		}
	}

	if err := writeSpawnFiles(p.Root, plan); err != nil {
		return SpawnResult{}, err
	}
	if res.Ref, err = b.Start(ctx, plan); err != nil {
		return SpawnResult{}, err
	}
	return res, nil
}

// recordSpawned appends the session.spawned event for the session that
// [Project.Spawn] just started.
func (p *Project) recordSpawned(a Actor, taskID string, plan SpawnPlan, res SpawnResult) error {
	_, err := p.Log.Transact(func(events []eventlog.Event) ([]eventlog.Event, error) {
		s, err := p.fold(events)
		if err != nil {
			return nil, err
		}
		if _, err := s.Task(taskID); err != nil {
			return nil, err
		}
		e, err := p.event(a, TypeSessionSpawned, taskID, SessionSpawned{
			Agent: plan.Agent, Name: plan.SessionName, Backend: res.Backend, Ref: res.Ref,
		})
		if err != nil {
			return nil, err
		}
		return []eventlog.Event{e}, nil
	})
	return p.explain(err)
}

// writeSpawnFiles writes plan's prompt and launcher script under root, and
// makes sure [PromptDir] is ignored by git.
func writeSpawnFiles(root string, plan SpawnPlan) error {
	dir := filepath.Join(root, PromptDir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(plan.PromptFile, []byte(plan.PromptText), 0o644); err != nil {
		return err
	}
	script, err := launcherScript(plan)
	if err != nil {
		return err
	}
	if err := os.WriteFile(plan.ScriptFile, []byte(script), 0o644); err != nil {
		return err
	}
	return ensureIgnored(root, PromptDir)
}

// launcherScript returns the shell script that starts the session that plan
// describes: it exports plan's environment, then runs the argv that plan's
// harness returns for it. A flag or a program name (a [harness.Arg] with
// Literal set) is written as-is; a value is quoted.
func launcherScript(plan SpawnPlan) (string, error) {
	h, err := harness.Get(plan.Harness)
	if err != nil {
		return "", err
	}
	argv, err := h.Launch(harness.LaunchPlan{
		SessionName:    plan.SessionName,
		Title:          plan.Title,
		Cwd:            plan.Cwd,
		Model:          plan.Model,
		PermissionMode: plan.PermissionMode,
		PromptFile:     plan.PromptFile,
		Message:        plan.Message,
	})
	if err != nil {
		return "", err
	}

	var b strings.Builder
	b.WriteString("#!/bin/sh\n")
	for _, k := range sortedKeys(plan.Env) {
		fmt.Fprintf(&b, "export %s=%s\n", k, shQuote(plan.Env[k]))
	}
	b.WriteString("exec")
	for _, a := range argv {
		if a.Literal {
			fmt.Fprintf(&b, " %s", a.Value)
		} else {
			fmt.Fprintf(&b, " %s", shQuote(a.Value))
		}
	}
	b.WriteString("\n")
	return b.String(), nil
}

// shQuote returns s as one POSIX shell word: single-quoted, with each
// embedded single quote closed, escaped, and reopened.
func shQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// sortedKeys returns the keys of m in sorted order, so that generated
// scripts do not change from one run to the next only because a map
// iterated in a different order.
func sortedKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

// DefaultBackend returns the [Backend] for this machine: cmux if it has cmux
// on its PATH, a plain terminal otherwise.
func DefaultBackend() Backend {
	return chooseBackend(lookPath)
}

// chooseSpawnBackend returns [Project.spawnBackend] if a test set it,
// [DefaultBackend] otherwise, for the agent.spawn action.
func (p *Project) chooseSpawnBackend() Backend {
	if p.spawnBackend != nil {
		return p.spawnBackend
	}
	return DefaultBackend()
}

func chooseBackend(lookPath func(string) (string, error)) Backend {
	if _, err := lookPath("cmux"); err == nil {
		return NewCmuxBackend()
	}
	return NewTerminalBackend()
}
