package board

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ditrytus/acs/internal/eventlog"
	"github.com/ditrytus/acs/internal/harness"
	"github.com/ditrytus/acs/internal/profile"
)

// An actionExtra is one more event that a built action appends alongside its
// own action.ran summary: agents.close appends one session.closed per
// session it processes, in the order it processes them.
type actionExtra struct {
	Type string
	Data any
}

// builtActions are the built-in action names the engine can run. A name
// from [profile.KnownActions] that is not a key here still parses, but
// [Project.runAction] refuses it with [ErrNotImplemented] unless the
// profile itself declares it under `actions:` (see [Project.runScriptAction]).
// Each function takes the transition too, because an action runs before the
// move it belongs to is written: agent.spawn needs the status the task is
// entering ([profile.Transition.To]), not the one it still has, and whether
// the move opens a stay.
var builtActions = map[string]func(*Project, Actor, *Task, profile.Transition) (ActionRan, []actionExtra, error){
	"branch.create": func(p *Project, _ Actor, t *Task, _ profile.Transition) (ActionRan, []actionExtra, error) {
		r, err := p.branchCreate(t)
		return r, nil, err
	},
	"worktree.create": func(p *Project, _ Actor, t *Task, _ profile.Transition) (ActionRan, []actionExtra, error) {
		r, err := p.worktreeCreate(t)
		return r, nil, err
	},
	"worktree.remove": func(p *Project, a Actor, t *Task, _ profile.Transition) (ActionRan, []actionExtra, error) {
		return p.worktreeRemove(a, t)
	},
	"agents.close": func(p *Project, a Actor, t *Task, _ profile.Transition) (ActionRan, []actionExtra, error) {
		return p.agentsClose(a, t)
	},
	"agent.spawn": (*Project).agentSpawnAction,
}

// actionKnown reports whether name is an action the engine can actually run
// at this time: a [builtActions] entry, or a script action p's own profile
// declares under `actions:`. A name [profile.KnownActions] lists but
// builtActions does not implement (pr.create, pr.merge) is not known here,
// even though profile validation accepts it: [Project.checkTransition]
// uses this to refuse such a transition with [ErrNotImplemented] before it
// runs anything.
func (p *Project) actionKnown(name string) bool {
	if _, ok := builtActions[name]; ok {
		return true
	}
	_, ok := p.Profile.Actions[name]
	return ok
}

// knownActions returns the names that [Project.actionKnown] is true of, in
// their order. A forced move runs only these, so it goes past an action that
// the engine does not do at this time.
func (p *Project) knownActions(names []string) []string {
	return slices.DeleteFunc(slices.Clone(names), func(name string) bool { return !p.actionKnown(name) })
}

// allKnown reports whether [Project.actionKnown] is true of every name in
// names.
func (p *Project) allKnown(names []string) bool {
	for _, name := range names {
		if !p.actionKnown(name) {
			return false
		}
	}
	return true
}

// runActions runs each action of tr, in the order that the profile
// declares, and stops at the first one that fails. It holds no lock on the
// log, so a slow action does not stop other agents from working. Each
// action's result is folded onto a copy of t before the next one runs, because
// t can be part of a state that other reads share. It is folded the same way
// the fold of its action.ran event would, and so are its extras, so that a
// later action in the same list sees the workdir or the branch that an
// earlier one just made, or the session that it closed:
// agent.spawn, last in the list, needs the workdir that worktree.create made
// earlier in it.
// Once cut is stopped, the next action does not start, and it fails with
// [ErrInterrupted].
func (p *Project) runActions(a Actor, t *Task, tr profile.Transition, cut *Cut) (ran []ActionRan, extra []actionExtra, failed *ActionRan, failErr error) {
	t = t.withOwnHistory()
	for _, name := range tr.Actions {
		var r ActionRan
		var ex []actionExtra
		var err error
		if cut.stopped() {
			err = fmt.Errorf("action %q: %w: it did not start", name, ErrInterrupted)
			r = ActionRan{Action: name, Error: err.Error()}
		} else {
			r, ex, err = p.runAction(a, t, name, tr, cut)
		}
		ran = append(ran, r)
		extra = append(extra, ex...)
		applyActionResult(t, r)
		if ferr := p.applyActionExtras(a, t, ex); ferr != nil && err == nil {
			err = ferr
		}
		if err != nil {
			return ran, extra, &ran[len(ran)-1], err
		}
	}
	return ran, extra, nil, nil
}

// withOwnHistory returns a copy of t whose fields, sessions and events can
// change without a change to t.
func (t *Task) withOwnHistory() *Task {
	return t.clone()
}

// applyActionResult folds r onto t exactly as the fold of an action.ran
// event would: see the TypeActionRan case of [State.apply].
func applyActionResult(t *Task, r ActionRan) {
	if r.ClearWorkdir {
		t.Workdir = ""
	} else if r.Workdir != "" {
		t.Workdir = r.Workdir
	}
	if r.ClearBranch {
		t.Branch = ""
		t.BranchFrom = ""
	} else if r.Branch != "" {
		t.Branch = r.Branch
	}
	if r.BranchFrom != "" {
		t.BranchFrom = r.BranchFrom
	}
}

// applyActionExtras folds the extras that an action returned onto t, as the
// fold of the events that the move will write would: see
// [foldSessionClosed]. A later action in the same move then sees a session
// that an earlier one closed as closed.
func (p *Project) applyActionExtras(a Actor, t *Task, extras []actionExtra) error {
	for _, ex := range extras {
		d, ok := ex.Data.(SessionClosed)
		if ex.Type != TypeSessionClosed || !ok {
			continue
		}
		e, err := p.event(a, TypeSessionClosed, t.ID, d)
		if err != nil {
			return err
		}
		e.Time = time.Now().UTC()
		foldSessionClosed(t, e, d)
	}
	return nil
}

// runAction runs the action named name for task t and times it. tr is the
// transition that the action belongs to, and cut stops the script of a declared
// action. An action that [Project.actionKnown] does not
// know fails with [ErrNotImplemented].
func (p *Project) runAction(a Actor, t *Task, name string, tr profile.Transition, cut *Cut) (ActionRan, []actionExtra, error) {
	start := time.Now()
	run, err := p.actionRunner(name, cut)
	if err != nil {
		return ActionRan{Action: name, Duration: elapsed(start), Error: tail([]byte(err.Error()), checkOutputLines, checkOutputBytes)}, nil, err
	}
	if p.actionDelay > 0 {
		time.Sleep(p.actionDelay)
	}
	r, extra, err := run(a, t, tr)
	r.Action = name
	r.Duration = elapsed(start)
	if err != nil {
		outcome := " failed"
		if errors.Is(err, ErrInterrupted) {
			outcome = ""
		}
		err = fmt.Errorf("action %q%s: %w", name, outcome, err)
		r.Error = tail([]byte(err.Error()), checkOutputLines, checkOutputBytes)
		return r, extra, err
	}
	r.Pass = true
	return r, extra, nil
}

// actionRunner returns the function that runs the action named name: a
// built one from [builtActions], or, for a name p's own profile declares
// under `actions:`, [Project.runScriptAction] wrapped to the same shape. An
// unknown name — refused already by [Project.checkTransition] before a
// move ever reaches here — fails with [ErrNotImplemented].
func (p *Project) actionRunner(name string, cut *Cut) (func(Actor, *Task, profile.Transition) (ActionRan, []actionExtra, error), error) {
	if fn, ok := builtActions[name]; ok {
		return func(a Actor, t *Task, tr profile.Transition) (ActionRan, []actionExtra, error) {
			return fn(p, a, t, tr)
		}, nil
	}
	if _, ok := p.Profile.Actions[name]; ok {
		return func(a Actor, t *Task, tr profile.Transition) (ActionRan, []actionExtra, error) {
			r, err := p.runScriptAction(a, t, name, tr.To, cut)
			return r, nil, err
		}, nil
	}
	return nil, fmt.Errorf("action %q: %w", name, ErrNotImplemented)
}

// runScriptAction runs the script of the profile-declared action named
// name — `sh PATH`, PATH resolved by [profile.Profile.ActionScriptPath] —
// for task t moving into status to. It runs in the same directory a check
// validator's command would ([Project.checkDir]), with the same
// environment a check gets ([Project.scriptEnv]) plus ACS_TO, the
// transition's target status, and the same [defaultCheckTimeout] limit,
// overridable the same way ([Project.checkTimeout]). Exit 0 succeeds; any
// other exit code refuses the move, with the exit code and the tail of the
// script's combined output as the error. The script gets ACS_ACTOR set to the
// name of a.
func (p *Project) runScriptAction(a Actor, t *Task, name, to string, cut *Cut) (ActionRan, error) {
	path, err := p.Profile.ActionScriptPath(name)
	if err != nil {
		return ActionRan{}, err
	}
	dir, err := p.checkDir(t)
	if err != nil {
		return ActionRan{}, err
	}

	timeout := p.checkTimeout
	if timeout <= 0 {
		timeout = defaultCheckTimeout
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, "sh", path)
	cmd.Dir = dir
	cmd.Env = append(p.scriptEnv(a, p.probeEnv(t)), "ACS_TO="+to)
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out

	cut.runs(Command{Kind: "script", Name: name})
	defer cut.runs(Command{})
	runErr := commandStopper.runCut(cmd, cut)
	if errors.Is(runErr, ErrInterrupted) {
		return ActionRan{}, fmt.Errorf("%w: the script was stopped, and the move is not made", runErr)
	}
	if ctx.Err() != nil {
		return ActionRan{}, &timeLimitError{fmt.Sprintf("timed out after %s", timeout)}
	}
	var exitErr *exec.ExitError
	switch {
	case runErr == nil:
		return ActionRan{}, nil
	case errors.As(runErr, &exitErr):
		return ActionRan{}, actionScriptError(exitErr.ExitCode(), out.Bytes())
	default:
		return ActionRan{}, runErr
	}
}

// actionScriptError formats the failure of a script action's command: its
// exit code, and the tail of its combined output, if it printed one.
func actionScriptError(code int, output []byte) error {
	if out := tail(output, checkOutputLines, checkOutputBytes); out != "" {
		return fmt.Errorf("exit code %d: %s", code, out)
	}
	return fmt.Errorf("exit code %d", code)
}

// elapsed returns the time since start, for an action.ran event's Duration.
func elapsed(start time.Time) string {
	return time.Since(start).Round(time.Millisecond).String()
}

// branchCreate makes the task's branch in the workdir of t's own resolved
// repository ([Project.ResolveRepo]): the lower case task prefix, the task
// number, and a slug of the title, made from origin/<default branch>. It
// is idempotent: a branch that already matches the task, of any slug, is
// reused.
func (p *Project) branchCreate(t *Task) (ActionRan, error) {
	repo, err := p.ResolveRepo(t)
	if err != nil {
		return ActionRan{}, err
	}
	dir := repo.Workdir
	if _, err := runGit(dir, "fetch", "origin"); err != nil {
		return ActionRan{}, err
	}
	kept, stale, err := p.pruneOrigin(dir)
	if err != nil {
		return ActionRan{}, err
	}
	pattern := branchPattern(t.ID)
	existing, err := existingBranch(dir, pattern)
	if err != nil {
		return ActionRan{}, err
	}
	if existing != "" {
		return ActionRan{Branch: existing, Note: strings.Join(kept, "; ")}, nil
	}
	name := branchName(t.ID, t.Title)
	start, from, note, err := p.branchStart(dir, t, stale)
	if err != nil {
		return ActionRan{}, err
	}
	if _, err := runGit(dir, "branch", name, start); err != nil {
		return ActionRan{}, err
	}
	if note != "" {
		kept = append([]string{note}, kept...)
	}
	note = strings.Join(kept, "; ")
	return ActionRan{Branch: name, BranchFrom: from, Note: note}, nil
}

// pruneOrigin deletes the remote-tracking branches of origin that the remote
// no longer has, as `git fetch --prune` does, except the branch of a task
// that is not in a final status: its ref, with its reflog, is the evidence
// that [branchOnOrigin] reads when worktree.remove runs on that task. It
// returns one note for each ref it kept, for example
// "kept origin/acs-7-x (ACS-7 is in in-review)", and the set of the kept
// branches, which origin no longer has: a start must not use them.
func (p *Project) pruneOrigin(dir string) (kept []string, stale map[string]bool, err error) {
	out, err := runGit(dir, "remote", "prune", "--dry-run", "origin")
	if err != nil {
		return nil, nil, err
	}
	s, err := p.State()
	if err != nil {
		return nil, nil, err
	}
	stale = map[string]bool{}
	for line := range strings.SplitSeq(out, "\n") {
		_, name, ok := strings.Cut(line, "[would prune] origin/")
		if !ok {
			continue
		}
		name = strings.TrimSpace(name)
		if holder := p.openTaskOnBranch(s, name); holder != nil {
			kept = append(kept, fmt.Sprintf("kept origin/%s (%s is in %s)", name, holder.ID, holder.Status))
			stale[name] = true
			continue
		}
		if _, err := runGit(dir, "update-ref", "-d", "refs/remotes/origin/"+name); err != nil {
			return nil, nil, err
		}
	}
	return kept, stale, nil
}

// openTaskOnBranch returns the task of the board whose branch is branch and
// whose status is not final, in ID order, or nil when there is none.
func (p *Project) openTaskOnBranch(s *State, branch string) *Task {
	var found *Task
	for _, t := range s.Tasks {
		if t.Branch != branch || p.Profile.Workflows[t.Workflow].Statuses[t.Status].Final {
			continue
		}
		if found == nil || t.ID < found.ID {
			found = t
		}
	}
	return found
}

// branchStart returns the revision that t's new branch starts from, the name
// of the branch it starts from, and the note that action.ran records. A task
// with no base starts from the origin default branch, with no note and no
// recorded start. A stacked task starts from the first branch that
// [Project.stackBase] finds, and from the default branch when the walk finds
// none; the start is recorded, and the note names it, and each nearer base
// that the walk skipped, with the reason.
func (p *Project) branchStart(dir string, t *Task, stale map[string]bool) (start, from, note string, err error) {
	branch, skipped := p.stackBase(dir, t, stale)
	if branch != "" {
		start = branch
		if hasOriginBranch(dir, branch) && !stale[branch] {
			start = "origin/" + branch
		}
		note = "from " + branch
		if len(skipped) > 0 {
			note += ": " + strings.Join(skipped, ", ")
		}
		return start, branch, note, nil
	}
	def, err := defaultRemoteBranch(dir)
	if err != nil {
		return "", "", "", err
	}
	if len(skipped) > 0 {
		note = "from " + def + ": " + strings.Join(skipped, ", ")
	}
	if t.StackedOn != "" {
		from = def
	}
	return "origin/" + def, from, note, nil
}

// stackBase walks the stack of t: its base, then the base of the base, and
// so on. It returns the first branch that exists on origin or locally, or
// an empty string when none does. skipped holds a reason for each nearer
// base that has no usable branch, for example "the branch of T-1 is gone".
func (p *Project) stackBase(dir string, t *Task, stale map[string]bool) (branch string, skipped []string) {
	s, err := p.State()
	if err != nil {
		return "", nil
	}
	seen := map[string]bool{t.ID: true}
	for id := t.StackedOn; id != "" && !seen[id]; {
		seen[id] = true
		b, ok := s.Tasks[id]
		if !ok {
			break
		}
		if b.Branch != "" && ((hasOriginBranch(dir, b.Branch) && !stale[b.Branch]) || hasLocalBranch(dir, b.Branch)) {
			return b.Branch, skipped
		}
		skipped = append(skipped, "the branch of "+id+" is gone")
		id = b.StackedOn
	}
	return "", skipped
}

// worktreeCreate makes a git worktree for the task's branch at t's own
// resolved repository's own worktrees directory ([Project.ResolveRepo]),
// <worktrees>/<TASK-ID>. The branch is the one that branch.create made
// before it in the same list, or any local branch named <prefix>-<n>-*. A
// task with none of those, and a "branch" link, gets that existing remote
// branch instead: worktreeCreate fetches it and checks it out on a local
// branch of the same name that tracks origin. It is idempotent: a worktree
// that already checks out the branch, at any path, is reused.
func (p *Project) worktreeCreate(t *Task) (ActionRan, error) {
	repo, err := p.ResolveRepo(t)
	if err != nil {
		return ActionRan{}, err
	}
	dir := repo.Workdir
	branch, err := existingBranch(dir, branchPattern(t.ID))
	if err != nil {
		return ActionRan{}, err
	}
	linked := ""
	note := ""
	if linked = t.Links["branch"]; linked != "" {
		if branch != "" {
			note = fmt.Sprintf("branch link %s ignored: the task has the branch %s", linked, branch)
			linked = ""
		} else {
			branch = linked
		}
	}
	if branch == "" {
		return ActionRan{}, fmt.Errorf("no branch for %s; run branch.create first, make one by hand, or set the branch link to an existing remote branch", t.ID)
	}
	if existing, err := worktreeForBranch(dir, branch); err != nil {
		return ActionRan{}, err
	} else if existing != "" {
		return ActionRan{Workdir: existing, Branch: linked, Note: note}, nil
	}
	target := filepath.Join(repo.Worktrees, t.ID)
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return ActionRan{}, err
	}
	if err := addWorktree(dir, target, branch, linked != ""); err != nil {
		return ActionRan{}, err
	}
	// Resolved, so that a later, idempotent run finds the same string:
	// `git worktree list` reports the worktree's real path, which can
	// differ textually from target when a temporary directory is a symlink.
	resolved, err := resolvedAbs(target)
	if err != nil {
		return ActionRan{}, err
	}
	return ActionRan{Workdir: resolved, Branch: linked, Note: note}, nil
}

// addWorktree adds a worktree at target on branch. With remote, branch names
// a branch of origin: addWorktree fetches it, and creates the local branch
// of the same name from it unless that branch already exists.
func addWorktree(dir, target, branch string, remote bool) error {
	if !remote {
		_, err := runGit(dir, "worktree", "add", target, branch)
		return err
	}
	if _, err := runGit(dir, "fetch", "origin", "+refs/heads/"+branch+":refs/remotes/origin/"+branch); err != nil {
		return err
	}
	if local, err := existingBranch(dir, branch); err != nil {
		return err
	} else if local != "" {
		_, err := runGit(dir, "worktree", "add", target, branch)
		return err
	}
	_, err := runGit(dir, "worktree", "add", "--track", "-b", branch, target, "origin/"+branch)
	return err
}

// worktreeRemove removes the task's git worktree and deletes its local
// branch with -D: a squash merge leaves a branch looking unmerged even
// though everything on it reached the remote, so -D is the only form that
// always succeeds once the safety checks below pass. It refuses, and removes
// nothing, if the worktree has uncommitted or untracked files, or if the
// local branch has commits that origin lacks (compared against origin's
// branch of the same name, else origin's default branch, with the two
// further tests of [branchOnOrigin] for a branch that the remote has since
// rewritten or merged): nothing is deleted that is not already safe on the
// remote. A branch never pushed that carries no commits of its own is
// removed. With no Workdir, it passes: there is nothing to remove. It is
// idempotent: a worktree or a branch already gone is treated the same as one
// it just removed.
//
// It finds the repository to run its git commands in from t.Workdir
// itself ([worktreeRepo]), not from [Project.ResolveRepo]: a task's own
// "repo" label can change after worktree.create made this worktree, and
// worktreeRemove still removes the worktree it recorded, by path,
// ignoring the label then.
func (p *Project) worktreeRemove(_ Actor, t *Task) (ActionRan, []actionExtra, error) {
	if t.Workdir == "" {
		return ActionRan{}, nil, nil
	}
	dir, err := p.worktreeRemoveDir(t)
	if err != nil {
		return ActionRan{}, nil, err
	}

	present, err := worktreePresent(dir, t.Workdir)
	if err != nil {
		return ActionRan{}, nil, err
	}
	if present {
		dirty, err := worktreeDirty(t.Workdir)
		if err != nil {
			return ActionRan{}, nil, err
		}
		if dirty {
			return ActionRan{}, nil, fmt.Errorf("worktree %s has uncommitted or untracked files; commit or discard them first", t.Workdir)
		}
	}

	branchExists := false
	note := ""
	if t.Branch != "" {
		existing, err := existingBranch(dir, t.Branch)
		if err != nil {
			return ActionRan{}, nil, err
		}
		branchExists = existing != ""
		if branchExists {
			tip, err := branchOnOrigin(dir, t.Branch)
			if err != nil {
				return ActionRan{}, nil, err
			}
			if tip.Unpushed > 0 {
				return ActionRan{}, nil, fmt.Errorf("branch %s has %d commit(s) that are not on origin (compared against %s); push them first", t.Branch, tip.Unpushed, tip.Ref)
			}
			if tip.Note != "" {
				note = tip.Note
			} else if !hasOriginBranch(dir, t.Branch) {
				note = fmt.Sprintf("branch %s removed (on %s; origin/%s is gone)", t.Branch, tip.Ref, t.Branch)
			}
		}
	}

	if present {
		if _, err := runGit(dir, "worktree", "remove", t.Workdir); err != nil {
			return ActionRan{}, nil, err
		}
	}
	if branchExists {
		if _, err := runGit(dir, "branch", "-D", t.Branch); err != nil {
			return ActionRan{}, nil, err
		}
	}
	return ActionRan{ClearWorkdir: true, ClearBranch: t.Branch != "", Note: note}, nil, nil
}

// worktreeRemoveDir returns the repository directory [Project.worktreeRemove]
// runs its git commands in: [worktreeRepo] of t.Workdir, when that worktree
// still exists on disk, so the result never depends on t's own "repo"
// label. It falls back to [Project.ResolveRepo] only when git cannot find a
// repository from t.Workdir, for example when it is already gone — a human
// removed it by hand, outside acs — since then there is no worktree left to
// derive a repository from.
func (p *Project) worktreeRemoveDir(t *Task) (string, error) {
	if dir, err := worktreeRepo(t.Workdir); err == nil {
		return dir, nil
	}
	repo, err := p.ResolveRepo(t)
	if err != nil {
		return "", err
	}
	return repo.Workdir, nil
}

// worktreeRepo returns the directory that owns the git worktree at path.
// It is the parent of the git common directory when that parent is the
// working tree of the same repository (a normal repository, whose common
// directory is <main worktree>/.git). Otherwise it is the common directory
// itself: a bare repository, or one that keeps its git directory apart from
// its working tree, as yadm does. git commands work from a git directory.
func worktreeRepo(path string) (string, error) {
	common, err := gitCommonDir(path)
	if err != nil {
		return "", err
	}
	parent := filepath.Dir(common)
	if parentCommon, err := gitCommonDir(parent); err == nil && parentCommon == common {
		return parent, nil
	}
	return common, nil
}

// worktreePresent reports whether dir's repository still has a worktree at
// path, compared by resolved path: worktree.create can record a path that
// differs textually (a temporary directory that is a symlink) from what a
// later `git worktree list` reports for the same worktree. A path that does
// not exist at all is simply not present, not an error: that is what makes a
// second, idempotent run of worktreeRemove pass after the first already
// removed it.
func worktreePresent(dir, path string) (bool, error) {
	out, err := runGit(dir, "worktree", "list", "--porcelain")
	if err != nil {
		return false, err
	}
	resolved, err := resolvedAbs(path)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	for line := range strings.SplitSeq(out, "\n") {
		wt, ok := strings.CutPrefix(line, "worktree ")
		if !ok {
			continue
		}
		if r, err := resolvedAbs(wt); err == nil && r == resolved {
			return true, nil
		}
	}
	return false, nil
}

// worktreeDirty reports whether the worktree at dir has uncommitted or
// untracked changes.
func worktreeDirty(dir string) (bool, error) {
	out, err := runGit(dir, "status", "--porcelain")
	if err != nil {
		return false, err
	}
	return strings.TrimSpace(out) != "", nil
}

// hasLocalBranch reports whether the repository at dir has a local branch
// named branch.
func hasLocalBranch(dir, branch string) bool {
	_, err := exec.Command("git", "-C", dir, "rev-parse", "--verify", "--quiet", "refs/heads/"+branch).Output()
	return err == nil
}

// hasOriginBranch reports whether origin has a branch of the same name as
// branch, as a remote-tracking ref in the repository at dir.
func hasOriginBranch(dir, branch string) bool {
	_, err := exec.Command("git", "-C", dir, "rev-parse", "--verify", "--quiet", "refs/remotes/origin/"+branch).Output()
	return err == nil
}

// pushedTip is what [branchOnOrigin] found out about a branch.
type pushedTip struct {
	// Unpushed is the number of commits of the branch that are not on Ref.
	// It is 0 when the branch is safe by any test.
	Unpushed int
	// Ref is the ref the count was made against.
	Ref string
	// Note says which test passed, when it was not the plain count.
	Note string
}

// branchOnOrigin tells whether every commit of branch, in the repository at
// dir, is already on origin. It stops at the first test that passes:
//
//  1. The branch has no commits that are not reachable from origin's branch
//     of the same name, else from origin's default branch. This checks
//     refs/remotes/origin/<branch> directly, not branch's own @{upstream}:
//     branch.create makes a branch with `git branch NAME origin/<default>`,
//     which git's autoSetupMerge tracks against the default branch by
//     itself, so @{upstream} is never empty even for a branch nothing has
//     ever pushed under its own name.
//  2. The tip of branch is an ancestor of origin's default branch.
//  3. The tip of branch is, or is an ancestor of, a value that
//     refs/remotes/origin/<branch> has held. This is the case of a remote
//     that rewrote or deleted the branch after a merge. A ref with no
//     reflog skips this test.
//
// It does not prune: a pruned ref takes its reflog, which is the evidence
// for test 3.
func branchOnOrigin(dir, branch string) (pushedTip, error) {
	var res pushedTip
	def, defErr := defaultRemoteBranch(dir)
	hasRef := hasOriginBranch(dir, branch)
	switch {
	case hasRef:
		res.Ref = "origin/" + branch
	case defErr != nil:
		return pushedTip{}, defErr
	default:
		res.Ref = "origin/" + def
	}
	countOut, err := runGit(dir, "rev-list", "--count", branch, "^"+res.Ref)
	if err != nil {
		return pushedTip{}, err
	}
	res.Unpushed, err = strconv.Atoi(strings.TrimSpace(countOut))
	if err != nil || res.Unpushed == 0 {
		return res, err
	}

	tip, err := runGit(dir, "rev-parse", "--verify", "refs/heads/"+branch)
	if err != nil {
		return pushedTip{}, err
	}
	tip = strings.TrimSpace(tip)
	if defErr == nil && isAncestor(dir, tip, "refs/remotes/origin/"+def) {
		res.Unpushed = 0
		res.Note = fmt.Sprintf("branch %s removed (tip on origin/%s)", branch, def)
		return res, nil
	}
	if hasRef {
		out, err := runGit(dir, "reflog", "show", "--format=%H", "refs/remotes/origin/"+branch)
		if err == nil {
			for i, held := range strings.Fields(out) {
				if isAncestor(dir, tip, held) {
					res.Unpushed = 0
					res.Note = fmt.Sprintf("branch %s removed (tip %s was on origin/%s at @{%d})", branch, tipAbbrev(tip), branch, i)
					return res, nil
				}
			}
		}
	}
	return res, nil
}

// isAncestor reports whether commit is, or is an ancestor of, rev in the
// repository at dir.
func isAncestor(dir, commit, rev string) bool {
	_, err := exec.Command("git", "-C", dir, "merge-base", "--is-ancestor", commit, rev).Output()
	return err == nil
}

// tipAbbrev returns the first ten characters of a commit hash.
func tipAbbrev(h string) string {
	if len(h) > 10 {
		return h[:10]
	}
	return h
}

// agentsClose closes every session that session.spawned recorded for the
// task, except the one that runs this very move: closing it would end the
// move before it could record anything. A session is told apart as "the
// caller's own" by its agent type: the caller is only ever a genuine harness
// session (a.Session set) of one agent type, and the workflow never runs two
// sessions of the same agent type on one task at once (instance: reuse never
// records a second session.spawned for a status it finds an existing session
// for), so the caller's own agent type identifies its session without
// needing to translate a harness session ID into a backend reference. A
// session already marked closed is skipped, not reverified, for the same
// reason worktree.remove treats an already-removed worktree as done: this is
// what makes the action idempotent. A reference the backend reports gone, or
// a backend that cannot close at all, both pass; only a genuine failure to
// ask the backend refuses the move.
//
// b.Close is given sess's own place ([taskPlace] of t and sess.Agent)
// alongside sess.Ref, so a backend that can tell (cmux; see
// [CmuxBackend.Close]) closes only the tab that still carries it —
// never a different session's, should cmux's own reference numbers have
// been reused since sess.Ref was recorded, whether by a restart (ACS-104)
// or simply by cmux reusing a closed workspace's number for an unrelated
// session (ACS-107). The session.closed event this records still keys to
// sess.Ref, the reference [State.apply]'s own TypeSessionClosed fold
// matches against, whichever reference the backend actually closed
// underneath.
func (p *Project) agentsClose(a Actor, t *Task) (ActionRan, []actionExtra, error) {
	var extra []actionExtra
	p.requestHandoffs(a, t)
	for _, sess := range t.Sessions {
		if sess.Closed {
			continue
		}
		if a.Session != "" && sess.Agent == a.Name {
			continue
		}
		b, err := p.resolveBackend(sess.Backend)
		if err != nil {
			return ActionRan{}, extra, err
		}
		result, err := b.Close(context.Background(), sess.Ref, p.taskPlace(t, sess.Agent))
		if err != nil {
			return ActionRan{}, extra, fmt.Errorf("closing %s's session (%s %s): %w", sess.Agent, sess.Backend, sess.Ref, err)
		}
		extra = append(extra, actionExtra{Type: TypeSessionClosed, Data: SessionClosed{Backend: sess.Backend, Ref: sess.Ref, Result: result}})
	}
	return ActionRan{}, extra, nil
}

// requestHandoffs asks every live session of t that [Project.agentsClose]
// will close for a handoff note, all at once, so that the wait is one
// timeout and not one for each session. A session that it cannot ask is
// skipped: the close, and its own errors, follow.
func (p *Project) requestHandoffs(a Actor, t *Task) {
	var wg sync.WaitGroup
	for _, sess := range t.Sessions {
		if sess.Closed || (a.Session != "" && sess.Agent == a.Name) {
			continue
		}
		hook := t.hooks.lastWithProcess(sess.Agent)
		if hook == nil || hook.state == "ended" || p.harnessGone(hook) {
			continue
		}
		b, err := p.resolveBackend(sess.Backend)
		if err != nil {
			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _ = p.requestHandoff(context.Background(), b, sess.Ref, p.taskPlace(t, sess.Agent), sess.Agent, t.ID, p.HandoffTimeout)
		}()
	}
	wg.Wait()
}

// resolveBackend returns the [Backend] named name, for [Project.agentsClose]:
// "cmux", "terminal" and [NoneBackendName] resolve to the real backends,
// unless [Project.backendByName] overrides the lookup, which a test does to
// reach a fake instead.
func (p *Project) resolveBackend(name string) (Backend, error) {
	if p.backendByName != nil {
		return p.backendByName(name)
	}
	switch name {
	case "cmux":
		return NewCmuxBackend(), nil
	case "terminal":
		return NewTerminalBackend(), nil
	case NoneBackendName:
		return NewNoneBackend(), nil
	default:
		return nil, fmt.Errorf("backend %q is not known", name)
	}
}

// agentSpawnAction is the built agent.spawn action: it resolves the owner of
// the transition's target status, to, and starts, or finds, that owner's
// session, the same as acs spawn does for a task already in that status. It
// uses to, not t.Status, because every action runs before the move it
// belongs to is written. If to's owner is not a task-scope agent type —
// human, coordinator, system, a project-scope agent type, or a status with
// no owner — the action passes and does nothing: spawning is only ever for
// a task-scope agent type's own session, never the coordinator's or the
// architect's. The working directory comes from [Project.SpawnCwd], with no
// explicit override: to's owner decides it, by its own cwd mode, not
// whatever t.Workdir happens to hold — a task can carry a code worktree
// from an earlier status and still move into one a root-cwd agent type
// owns.
//
// agentSpawnAction shares [Project.spawnSession] with [Project.Spawn]: by
// the time it returns, a session it started, or found under a new
// reference, is already recorded, under the same per-task, per-agent lock
// that a concurrent acs spawn of the same task would also wait on. It adds
// the result to its own action.ran event, naming the session as "started"
// or, on [NoneBackend], "not started (ACS_BACKEND=none)", with its
// reference.
//
// A session it only found, rather than started, is a session that was
// already running before this move — the very case a human or the
// coordinator otherwise has to notice and wake by hand (ACS-140).
// agentSpawnAction delivers the wake itself, through [Waker], with a fixed
// pointer naming the task and its new status ([wakePointer]), and records
// the outcome in the same event, in [wakeReusedResult]: "found and woken"
// once delivery succeeds, "found" with WakeError set once it does not — a
// backend the reused session's own [Waker] cannot reach, or a delivery
// [Waker] itself refused — and "found, not woken (ACS_BACKEND=none)" for
// [NoneBackend], which never has a real session to wake at all. A wake
// failure does not fail the move: [classifyEvent] already flags a bare
// "found" Spawned as needing a human's or the coordinator's own attention,
// exactly as it did before agent.spawn ever tried to wake anything.
func (p *Project) agentSpawnAction(a Actor, t *Task, tr profile.Transition) (ActionRan, []actionExtra, error) {
	to := tr.To
	w := p.Profile.Workflows[t.Workflow]
	owner := w.Statuses[to].Owner
	agent, ok := p.Profile.Agents[owner]
	if !ok || agent.IsProjectScope() {
		return ActionRan{}, nil, nil
	}

	target := *t
	target.Status = to
	target.StayCount = t.StayOrdinalOnMove(to, tr.Name)
	cwd, err := p.SpawnCwd(t, to, "")
	if err != nil {
		return ActionRan{}, nil, err
	}

	b, err := p.chooseSpawnBackend()
	if err != nil {
		return ActionRan{}, nil, err
	}
	res, err := p.spawnSession(context.Background(), a, b, &target, cwd, "", false, tr.Return)
	if err != nil {
		return ActionRan{}, nil, err
	}
	if res.Reused {
		return p.wakeReusedResult(t.ID, to, owner, b, res), nil, nil
	}
	spawned := res.Outcome()
	if res.Backend == NoneBackendName {
		spawned = "not started (ACS_BACKEND=none)"
	}
	if res.Warning != "" && p.OnSpawnWarning != nil {
		p.OnSpawnWarning(SpawnWarning{Task: t.ID, Agent: owner, Ref: res.Ref, Warning: res.Warning})
	}
	return ActionRan{Spawned: spawned, SpawnRef: res.Ref, Note: res.Warning}, nil, nil
}

// A SpawnWarning reports a session that agent.spawn started although a later
// step of the start failed: the session of Agent on Task, at the backend reference
// Ref. Warning says what failed.
type SpawnWarning struct {
	Task    string
	Agent   string
	Ref     string
	Warning string
}

// wakePointer is the fixed message agentSpawnAction delivers to a session it
// finds already running for task id moving into status: enough for the
// session to pick up from, without agent.spawn composing anything of its
// own for it to get wrong.
func wakePointer(id, status string) string {
	return fmt.Sprintf("%s is now %s: read acs show %s", id, status, id)
}

// WakeConfirmTimeout is how long [Project.wakeReusedResult] waits for the
// woken session to begin a turn with the wake pointer, both before and after
// the backend's second net.
const WakeConfirmTimeout = 10 * time.Second

// wakeConfirmPoll is how often [Project.awaitPrompt] reads the log.
const wakeConfirmPoll = 200 * time.Millisecond

// wakeReusedResult builds agent.spawn's own action.ran result for res.Reused
// (ACS-140): it delivers [wakePointer] to the session res names, through b's
// own [Waker], and reports what happened. [NoneBackend] never has a real
// session behind res.Ref, so wakeReusedResult does not even attempt a
// delivery for it; a backend with no [Waker] at all (a plain terminal
// cannot be typed into headlessly), or one whose delivery itself fails,
// records the failure on WakeError and leaves Spawned "found", unchanged
// from before agent.spawn ever tried to wake anything.
//
// Typing the pointer is not delivering it: a session that is mid-turn, or in a
// state that swallows Enter, leaves the text unsent. So after Wake returns,
// wakeReusedResult waits up to [WakeConfirmTimeout] for a session.turn-started
// or session.prompt-queued from owner on the task whose text is the pointer
// ([Project.awaitPrompt]). Seeing it, Spawned is "found and woken". Not seeing
// it, a b that is a [WakeNudger] gets one try: it reads the screen and, if the
// pointer sits unsent, submits it; wakeReusedResult then waits the same bound
// again. Still nothing: Spawned stays "found" and WakeError says the wake was
// not confirmed, which [Project.classifyEvent] flags for the coordinator like
// any other wake error.
func (p *Project) wakeReusedResult(id, to, owner string, b Backend, res SpawnResult) ActionRan {
	ran := ActionRan{Spawned: "found", SpawnRef: res.Ref}
	if res.Backend == NoneBackendName {
		ran.Spawned = "found, not woken (ACS_BACKEND=none)"
		return ran
	}
	place, pointer := res.Plan.Place, wakePointer(id, to)
	seen, err := p.deliverWake(b, res.Ref, place, owner, id, pointer)
	switch {
	case err != nil:
		ran.WakeError = err.Error()
	case !seen:
		ran.WakeError = fmt.Sprintf("wake not confirmed within %s", p.wakeTimeout())
	default:
		ran.Spawned = "found and woken"
	}
	if ran.WakeError != "" && p.OnWakeFailed != nil {
		p.OnWakeFailed(WakeFailure{Task: id, Agent: owner, Ref: res.Ref, Error: ran.WakeError})
	}
	return ran
}

// A WakeFailure is a session that agent.spawn found and could not wake: the
// session of Agent on Task, at the backend reference Ref. Error says why.
type WakeFailure struct {
	Task  string
	Agent string
	Ref   string
	Error string
}

// wakeTimeout is [WakeConfirmTimeout], or the shorter bound that a test of p
// sets.
func (p *Project) wakeTimeout() time.Duration {
	if p.wakeConfirmTimeout > 0 {
		return p.wakeConfirmTimeout
	}
	return WakeConfirmTimeout
}

// deliverWake types pointer into the session that ref names, through b's own
// [Waker], and waits for the prompt event of agent on subject ("" for a
// project session) that carries it ([Project.awaitPrompt]), with one try of
// the backend's [WakeNudger] in between: the delivery that
// [Project.wakeReusedResult] describes. seen is false, with no error, when no
// such event came.
func (p *Project) deliverWake(b Backend, ref string, place Place, agent, subject, pointer string) (seen bool, err error) {
	waker, ok := b.(Waker)
	if !ok {
		return false, fmt.Errorf("%s cannot wake a session it only found", b.Name())
	}
	after, err := p.lastSeq()
	if err != nil {
		return false, err
	}
	if err := waker.Wake(context.Background(), ref, place, pointer); err != nil {
		return false, err
	}
	return p.confirmDelivery(b, ref, place, agent, subject, pointer, after)
}

// confirmDelivery waits for the prompt event that carries pointer
// after sequence number after, with one try of the backend's [WakeNudger] in
// between: the second half of [Project.deliverWake].
func (p *Project) confirmDelivery(b Backend, ref string, place Place, agent, subject, pointer string, after int) (seen bool, err error) {
	timeout := p.wakeTimeout()
	seen, err = p.awaitPrompt(agent, subject, pointer, after, timeout)
	if err == nil && !seen {
		if nudger, ok := b.(WakeNudger); ok {
			var nudged bool
			if nudged, err = nudger.Nudge(context.Background(), ref, place, pointer); err == nil && nudged {
				seen, err = p.awaitPrompt(agent, subject, pointer, after, timeout)
			}
		}
	}
	return seen, err
}

// lastSeq returns the sequence number of the log's last event, 0 for an
// empty log.
func (p *Project) lastSeq() (int, error) {
	s, err := p.State()
	if err != nil {
		return 0, err
	}
	return s.LastSeq(), nil
}

// eventsSince returns the events of the log after sequence number after. It
// reads the end of the log and decodes no event before them.
func (p *Project) eventsSince(after int) ([]eventlog.Event, error) {
	s, err := p.State()
	if err != nil {
		return nil, err
	}
	events, err := s.RecentEvents(s.LastSeq() - after)
	if err != nil {
		return nil, p.explain(err)
	}
	return events, nil
}

// awaitPrompt polls the log for up to timeout for a session.turn-started or
// session.prompt-queued event after sequence number after, whose actor is
// agent, whose subject is task and whose text is pointer. A queued prompt
// counts because the harness delivers its queue itself. The text of a prompt
// is the first line of the prompt, cut to [harness.PromptMax] characters, so a
// long pointer matches by that cut. It reports whether it saw one.
func (p *Project) awaitPrompt(agent, task, pointer string, after int, timeout time.Duration) (bool, error) {
	deadline := time.Now().Add(timeout)
	for {
		events, err := p.eventsSince(after)
		if err != nil {
			return false, err
		}
		for _, e := range events {
			if e.Seq() <= after || (e.ShortType() != TypeSessionTurnStarted && e.ShortType() != TypeSessionPromptQueued) || e.Actor != agent || e.Subject != task {
				continue
			}
			if d, err := turnData(e); err == nil && (strings.Contains(d.Text, pointer) || d.Text == harness.FirstLine(pointer)) {
				return true, nil
			}
		}
		if !time.Now().Before(deadline) {
			return false, nil
		}
		time.Sleep(min(wakeConfirmPoll, time.Until(deadline)))
	}
}

// idParts splits a task ID into its lower-case prefix and its number, for
// example "acs" and "20" for "ACS-20".
func idParts(id string) (prefix, number string) {
	prefix, number, _ = strings.Cut(id, "-")
	return strings.ToLower(prefix), number
}

// branchPattern returns the glob that matches any branch of task id, for
// [existingBranch].
func branchPattern(id string) string {
	prefix, number := idParts(id)
	return prefix + "-" + number + "-*"
}

// branchName returns the branch name for a task: the lower case prefix, the
// number, and a slug of the title.
func branchName(id, title string) string {
	prefix, number := idParts(id)
	return prefix + "-" + number + "-" + slugify(title)
}

// slugNonWord matches a run of characters that a slug does not keep.
var slugNonWord = regexp.MustCompile(`[^a-z0-9]+`)

// slugify returns title as a slug: lower case, only a-z, 0-9 and hyphens, 30
// characters at most, cut at a word so it never ends mid-word.
func slugify(title string) string {
	s := strings.Trim(slugNonWord.ReplaceAllString(strings.ToLower(title), "-"), "-")
	if len(s) <= 30 {
		return s
	}
	s = s[:30]
	if i := strings.LastIndex(s, "-"); i >= 0 {
		s = s[:i]
	}
	return strings.Trim(s, "-")
}

// runGit runs git in dir with args and returns its combined output. A
// nonzero exit is an error that includes the output, so the caller does not
// need to inspect the command separately.
func runGit(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return string(out), nil
}

// existingBranch returns the first local branch of dir that matches
// pattern, or "" if there is none. `git branch --list` marks the branch of
// the current worktree with "*", and one checked out in another worktree
// with "+"; existingBranch strips either.
func existingBranch(dir, pattern string) (string, error) {
	out, err := runGit(dir, "branch", "--list", pattern)
	if err != nil {
		return "", err
	}
	for line := range strings.SplitSeq(out, "\n") {
		line = strings.TrimSpace(strings.TrimLeft(line, "*+ \t"))
		if line != "" {
			return line, nil
		}
	}
	return "", nil
}

// defaultRemoteBranch returns the branch that origin's HEAD points to, for
// example "main".
func defaultRemoteBranch(dir string) (string, error) {
	out, err := runGit(dir, "ls-remote", "--symref", "origin", "HEAD")
	if err != nil {
		return "", err
	}
	for line := range strings.SplitSeq(out, "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 2 && fields[0] == "ref:" {
			return strings.TrimPrefix(fields[1], "refs/heads/"), nil
		}
	}
	return "", fmt.Errorf("origin has no HEAD symref in %s", dir)
}

// worktreeForBranch returns the path of dir's git worktree that has branch
// checked out, or "" if there is none.
func worktreeForBranch(dir, branch string) (string, error) {
	out, err := runGit(dir, "worktree", "list", "--porcelain")
	if err != nil {
		return "", err
	}
	var path string
	for line := range strings.SplitSeq(out, "\n") {
		switch {
		case strings.HasPrefix(line, "worktree "):
			path = strings.TrimPrefix(line, "worktree ")
		case line == "branch refs/heads/"+branch:
			return path, nil
		}
	}
	return "", nil
}
