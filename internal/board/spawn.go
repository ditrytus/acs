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
)

// lookPath is [exec.LookPath], as a variable so that [chooseBackend] can
// take a fake in tests.
var lookPath = exec.LookPath

// PromptDir is the directory, relative to the project root, where Spawn
// writes the prompt and launcher files it hands to a new session. It is
// added to .gitignore next to [LogFile] and [BoardFile].
const PromptDir = "prompts"

// DefaultPermissionMode is the permission mode that [Project.Spawn] uses
// when the caller does not choose one. A spawned session is not fully
// unattended: it can still escalate to the coordinator, or ask directly as a
// last resort, the same as any Claude Code session. bypassPermissions skips
// every check regardless, which is too permissive for a session nobody is
// watching by default; auto keeps the checks, and only biases the session
// toward continuing instead of stopping to ask.
const DefaultPermissionMode = "auto"

// PermissionModes lists the permission modes that claude accepts.
var PermissionModes = []string{"acceptEdits", "auto", "bypassPermissions", "dontAsk", "manual", "plan"}

// A SpawnPlan is everything a [Backend] needs to start one Claude Code
// session. [Project.PlanSpawn] resolves it from a task and its profile;
// nothing in it is derived later.
type SpawnPlan struct {
	Title          string // the session's human title, for example "ACS-6 developer"
	SessionName    string // the session's --name, for example "acs-acs-ACS-6-developer"
	Cwd            string
	Model          string
	PermissionMode string
	PromptFile     string // where the agent and activity prose is written
	ScriptFile     string // where the launcher script is written
	PromptText     string
	Message        string
	Env            map[string]string
}

// PlanSpawn resolves the session that owns task t's current status: its
// name, its model, its prompt, and the environment it must start with. cwd
// is the task's worktree, and it must already exist; PlanSpawn does not
// create it. permissionMode defaults to [DefaultPermissionMode] if it is
// empty, and it must otherwise be one of [PermissionModes].
func (p *Project) PlanSpawn(t *Task, cwd, permissionMode string) (SpawnPlan, error) {
	if cwd == "" {
		return SpawnPlan{}, errors.New("spawn needs a working directory: the task's worktree")
	}
	if info, err := os.Stat(cwd); err != nil || !info.IsDir() {
		return SpawnPlan{}, fmt.Errorf("the directory %q does not exist; create the task's worktree first", cwd)
	}
	if permissionMode == "" {
		permissionMode = DefaultPermissionMode
	}
	if !slices.Contains(PermissionModes, permissionMode) {
		return SpawnPlan{}, fmt.Errorf("permission mode %q is not known (known: %s)", permissionMode, strings.Join(PermissionModes, ", "))
	}

	w := p.Profile.Workflows[t.Workflow]
	st := w.Statuses[t.Status]
	agent, ok := p.Profile.Agents[st.Owner]
	if !ok {
		owner := st.Owner
		if owner == "" {
			owner = "none"
		}
		return SpawnPlan{}, fmt.Errorf("status %s is owned by %q, which is not an agent type; there is nothing to spawn", t.Status, owner)
	}
	pr, err := p.Prompt(t)
	if err != nil {
		return SpawnPlan{}, err
	}

	session := fmt.Sprintf("acs-%s-%s-%s", p.Config.Name, t.ID, st.Owner)
	return SpawnPlan{
		Title:          t.ID + " " + st.Owner,
		SessionName:    session,
		Cwd:            cwd,
		Model:          agent.Model,
		PermissionMode: permissionMode,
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

// A Backend starts and locates Claude Code sessions on this machine. cmux
// backs it on a machine that has cmux; a plain terminal backs it elsewhere.
// See [DefaultBackend].
type Backend interface {
	// Name identifies the backend, for messages.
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
}

// A SpawnResult tells what [Project.Spawn] did.
type SpawnResult struct {
	Plan         SpawnPlan
	Backend      string
	Reused       bool
	Ref          string
	Confirmed    bool
	ConfirmError error
}

// Spawn starts the Claude Code session that owns task t's current status.
//
// If the status has instance: reuse, Spawn first asks b to find a session
// already titled with the plan's title; if it finds one, Spawn reports it as
// reused and starts nothing. Otherwise Spawn writes the plan's prompt and
// launcher files under [PromptDir] and asks b to start the session, then
// asks b to confirm it, best-effort: a confirmation failure is recorded on
// the result, not returned as an error, because the session can still be
// starting up.
func (p *Project) Spawn(ctx context.Context, b Backend, t *Task, cwd, permissionMode string) (SpawnResult, error) {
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
	res.Confirmed, res.ConfirmError = b.Confirm(ctx, res.Ref)
	return res, nil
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
	if err := os.WriteFile(plan.ScriptFile, []byte(launcherScript(plan)), 0o644); err != nil {
		return err
	}
	return ensureIgnored(root, PromptDir)
}

// launcherScript returns the shell script that starts the session that plan
// describes: it exports plan's environment, then runs claude with plan's
// flags and initial message.
func launcherScript(plan SpawnPlan) string {
	var b strings.Builder
	b.WriteString("#!/bin/sh\n")
	for _, k := range sortedKeys(plan.Env) {
		fmt.Fprintf(&b, "export %s=%s\n", k, shQuote(plan.Env[k]))
	}
	b.WriteString("exec claude")
	fmt.Fprintf(&b, " --name %s", shQuote(plan.SessionName))
	if plan.Model != "" {
		fmt.Fprintf(&b, " --model %s", shQuote(plan.Model))
	}
	fmt.Fprintf(&b, " --permission-mode %s", shQuote(plan.PermissionMode))
	fmt.Fprintf(&b, " --append-system-prompt-file %s", shQuote(plan.PromptFile))
	fmt.Fprintf(&b, " %s\n", shQuote(plan.Message))
	return b.String()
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

func chooseBackend(lookPath func(string) (string, error)) Backend {
	if _, err := lookPath("cmux"); err == nil {
		return NewCmuxBackend()
	}
	return NewTerminalBackend()
}
