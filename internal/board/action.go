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
	"strconv"
	"strings"
	"syscall"
	"time"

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
// Each function takes the transition's target status too,
// [profile.Transition.To], because an action runs before the move it
// belongs to is written: agent.spawn needs the status the task is
// entering, not the one it still has.
var builtActions = map[string]func(*Project, Actor, *Task, string) (ActionRan, []actionExtra, error){
	"branch.create": func(p *Project, _ Actor, t *Task, _ string) (ActionRan, []actionExtra, error) {
		r, err := p.branchCreate(t)
		return r, nil, err
	},
	"worktree.create": func(p *Project, _ Actor, t *Task, _ string) (ActionRan, []actionExtra, error) {
		r, err := p.worktreeCreate(t)
		return r, nil, err
	},
	"worktree.remove": func(p *Project, a Actor, t *Task, _ string) (ActionRan, []actionExtra, error) {
		return p.worktreeRemove(a, t)
	},
	"agents.close": func(p *Project, a Actor, t *Task, _ string) (ActionRan, []actionExtra, error) {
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
// action's result is folded onto t before the next one runs, the same way
// the fold of its action.ran event would, so that a later action in the same
// list sees the workdir or the branch that an earlier one just made:
// agent.spawn, last in the list, needs the workdir that worktree.create made
// earlier in it.
func (p *Project) runActions(a Actor, t *Task, tr profile.Transition) (ran []ActionRan, extra []actionExtra, failed *ActionRan, failErr error) {
	for _, name := range tr.Actions {
		r, ex, err := p.runAction(a, t, name, tr.To)
		ran = append(ran, r)
		extra = append(extra, ex...)
		applyActionResult(t, r)
		if err != nil {
			return ran, extra, &ran[len(ran)-1], err
		}
	}
	return ran, extra, nil, nil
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
	} else if r.Branch != "" {
		t.Branch = r.Branch
	}
}

// runAction runs the action named name for task t and times it. to is the
// transition's target status. An action that [Project.actionKnown] does not
// know fails with [ErrNotImplemented].
func (p *Project) runAction(a Actor, t *Task, name, to string) (ActionRan, []actionExtra, error) {
	start := time.Now()
	run, err := p.actionRunner(name)
	if err != nil {
		return ActionRan{Action: name, Duration: elapsed(start), Error: tail([]byte(err.Error()), checkOutputLines, checkOutputBytes)}, nil, err
	}
	if p.actionDelay > 0 {
		time.Sleep(p.actionDelay)
	}
	r, extra, err := run(a, t, to)
	r.Action = name
	r.Duration = elapsed(start)
	if err != nil {
		err = fmt.Errorf("action %q failed: %w", name, err)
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
func (p *Project) actionRunner(name string) (func(Actor, *Task, string) (ActionRan, []actionExtra, error), error) {
	if fn, ok := builtActions[name]; ok {
		return func(a Actor, t *Task, to string) (ActionRan, []actionExtra, error) {
			return fn(p, a, t, to)
		}, nil
	}
	if _, ok := p.Profile.Actions[name]; ok {
		return func(_ Actor, t *Task, to string) (ActionRan, []actionExtra, error) {
			r, err := p.runScriptAction(t, name, to)
			return r, nil, err
		}, nil
	}
	return nil, fmt.Errorf("action %q: %w", name, ErrNotImplemented)
}

// runScriptAction runs the script of the profile-declared action named
// name — `sh PATH`, PATH resolved by [profile.Profile.ActionScriptPath] —
// for task t moving into status to. It runs in the same directory a check
// validator's command would ([Project.checkDir]), with the same
// environment a check gets ([Project.probeEnv]) plus ACS_TO, the
// transition's target status, and the same [defaultCheckTimeout] limit,
// overridable the same way ([Project.checkTimeout]). Exit 0 succeeds; any
// other exit code refuses the move, with the exit code and the tail of the
// script's combined output as the error.
func (p *Project) runScriptAction(t *Task, name, to string) (ActionRan, error) {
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
	cmd.Env = append(callerEnviron(), append(p.probeEnv(t), "ACS_TO="+to)...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.WaitDelay = checkKillDelay
	cmd.Cancel = func() error {
		return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out

	runErr := cmd.Run()
	if ctx.Err() != nil {
		return ActionRan{}, fmt.Errorf("timed out after %s", timeout)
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
	pattern := branchPattern(t.ID)
	existing, err := existingBranch(dir, pattern)
	if err != nil {
		return ActionRan{}, err
	}
	if existing != "" {
		return ActionRan{Branch: existing}, nil
	}
	def, err := defaultRemoteBranch(dir)
	if err != nil {
		return ActionRan{}, err
	}
	name := branchName(t.ID, t.Title)
	if _, err := runGit(dir, "branch", name, "origin/"+def); err != nil {
		return ActionRan{}, err
	}
	return ActionRan{Branch: name}, nil
}

// worktreeCreate makes a git worktree for the task's branch at t's own
// resolved repository's own worktrees directory ([Project.ResolveRepo]),
// <worktrees>/<TASK-ID>. It needs branch.create before it in the same
// list, or an existing branch for the task. It is idempotent: a worktree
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
	if branch == "" {
		return ActionRan{}, fmt.Errorf("no branch for %s; run branch.create first, or make one by hand", t.ID)
	}
	if existing, err := worktreeForBranch(dir, branch); err != nil {
		return ActionRan{}, err
	} else if existing != "" {
		return ActionRan{Workdir: existing}, nil
	}
	target := filepath.Join(repo.Worktrees, t.ID)
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return ActionRan{}, err
	}
	if _, err := runGit(dir, "worktree", "add", target, branch); err != nil {
		return ActionRan{}, err
	}
	// Resolved, so that a later, idempotent run finds the same string:
	// `git worktree list` reports the worktree's real path, which can
	// differ textually from target when a temporary directory is a symlink.
	resolved, err := resolvedAbs(target)
	if err != nil {
		return ActionRan{}, err
	}
	return ActionRan{Workdir: resolved}, nil
}

// worktreeRemove removes the task's git worktree and deletes its local
// branch with -D: a squash merge leaves a branch looking unmerged even
// though everything on it reached the remote, so -D is the only form that
// always succeeds once the safety checks below pass. It refuses, and removes
// nothing, if the worktree has uncommitted or untracked files, or if origin
// has no branch of the same name, or has one that the local branch has
// commits beyond: nothing is deleted that is not already safe on the
// remote. With no Workdir, it passes: there is nothing to remove. It is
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
	if t.Branch != "" {
		existing, err := existingBranch(dir, t.Branch)
		if err != nil {
			return ActionRan{}, nil, err
		}
		branchExists = existing != ""
		if branchExists {
			ahead, hasRemote, err := branchAheadOfOrigin(dir, t.Branch)
			if err != nil {
				return ActionRan{}, nil, err
			}
			if !hasRemote {
				return ActionRan{}, nil, fmt.Errorf("branch %s has no upstream; push it first", t.Branch)
			}
			if ahead > 0 {
				return ActionRan{}, nil, fmt.Errorf("branch %s has %d commit(s) its upstream does not have; push them first", t.Branch, ahead)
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
	return ActionRan{ClearWorkdir: true, ClearBranch: t.Branch != ""}, nil, nil
}

// worktreeRemoveDir returns the repository directory [Project.worktreeRemove]
// runs its git commands in: [worktreeRepo] of t.Workdir, when that worktree
// still exists on disk, so the result never depends on t's own "repo"
// label. It falls back to [Project.ResolveRepo] only when t.Workdir is
// already gone — a human removed it by hand, outside acs — since then
// there is no worktree left to derive a repository from.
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

// worktreeRepo returns the main repository directory that owns the git
// worktree at path: the parent of its own git common directory, since a
// linked worktree's --git-common-dir always resolves to
// <main worktree>/.git.
func worktreeRepo(path string) (string, error) {
	common, err := gitCommonDir(path)
	if err != nil {
		return "", err
	}
	return filepath.Dir(common), nil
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

// branchAheadOfOrigin reports how many commits branch has, in the repository
// at dir, that origin's own branch of the same name does not. hasRemote is
// false if origin has no branch of that name at all. This checks
// refs/remotes/origin/<branch> directly, not branch's own @{upstream}:
// branch.create makes a branch with `git branch NAME origin/<default>`,
// which git's autoSetupMerge tracks against the default branch by itself, so
// @{upstream} is never empty even for a branch nothing has ever pushed under
// its own name.
func branchAheadOfOrigin(dir, branch string) (ahead int, hasRemote bool, err error) {
	remote := "origin/" + branch
	if _, verr := exec.Command("git", "-C", dir, "rev-parse", "--verify", "--quiet", "refs/remotes/"+remote).Output(); verr != nil {
		return 0, false, nil
	}
	countOut, err := runGit(dir, "rev-list", "--count", branch, "^"+remote)
	if err != nil {
		return 0, true, err
	}
	n, err := strconv.Atoi(strings.TrimSpace(countOut))
	if err != nil {
		return 0, true, err
	}
	return n, true, nil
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
// [Project.closeSession] does the closing itself, per session: a reference
// the backend reports gone is not final by itself, since the log's own
// reference can simply be stale — a cmux restart, with no acs spawn in
// between to notice and record the new one ([Project.decideAndSpawn]'s own
// instance: reuse path does that when there was one).
func (p *Project) agentsClose(a Actor, t *Task) (ActionRan, []actionExtra, error) {
	var extra []actionExtra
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
		result, err := p.closeSession(context.Background(), b, t.ID, sess)
		if err != nil {
			return ActionRan{}, extra, fmt.Errorf("closing %s's session (%s %s): %w", sess.Agent, sess.Backend, sess.Ref, err)
		}
		extra = append(extra, actionExtra{Type: TypeSessionClosed, Data: SessionClosed{Backend: sess.Backend, Ref: sess.Ref, Result: result}})
	}
	return ActionRan{}, extra, nil
}

// closeSession asks b to close sess's own reference. A [CloseGone] result is
// not taken as final: before giving up on the session as gone, closeSession
// asks b to find it by its own title instead ([sessionTitle] of taskID and
// sess.Agent) — the restart case, where the log's reference is stale but the
// session itself is still there, just under a reference nothing has
// recorded. If that finds the session under a different reference,
// closeSession closes that one instead and reports its result; the session
// this reports closed is still sess's own, so the result stays keyed to
// sess.Ref, the reference [State.apply]'s own TypeSessionClosed fold
// actually matches against, whichever reference cmux itself was actually
// asked to close.
func (p *Project) closeSession(ctx context.Context, b Backend, taskID string, sess Session) (result string, err error) {
	result, err = b.Close(ctx, sess.Ref)
	if err != nil || result != CloseGone {
		return result, err
	}
	ref, found, err := b.Find(ctx, sessionTitle(taskID, sess.Agent))
	if err != nil || !found || ref == sess.Ref {
		return result, nil
	}
	return b.Close(ctx, ref)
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
// that a concurrent acs spawn of the same task would also wait on. It only
// adds the result to its own action.ran event, naming the session as
// "started", "found" or, on [NoneBackend], "not started
// (ACS_BACKEND=none)", with its reference — and, when a found session's own
// reference just replaced a stale one the log had, that stale reference
// too (SpawnPrevRef) — so a human or the coordinator reading the task's
// history knows to wake it themselves: this action never does.
func (p *Project) agentSpawnAction(a Actor, t *Task, to string) (ActionRan, []actionExtra, error) {
	w := p.Profile.Workflows[t.Workflow]
	owner := w.Statuses[to].Owner
	agent, ok := p.Profile.Agents[owner]
	if !ok || agent.IsProjectScope() {
		return ActionRan{}, nil, nil
	}

	target := *t
	target.Status = to
	cwd, err := p.SpawnCwd(t, to, "")
	if err != nil {
		return ActionRan{}, nil, err
	}

	b, err := p.chooseSpawnBackend()
	if err != nil {
		return ActionRan{}, nil, err
	}
	res, err := p.spawnSession(context.Background(), a, b, &target, cwd, "", false)
	if err != nil {
		return ActionRan{}, nil, err
	}
	if res.Reused {
		return ActionRan{Spawned: "found", SpawnRef: res.Ref, SpawnPrevRef: res.PrevRef}, nil, nil
	}
	spawned := "started"
	if res.Backend == NoneBackendName {
		spawned = "not started (ACS_BACKEND=none)"
	}
	return ActionRan{Spawned: spawned, SpawnRef: res.Ref}, nil, nil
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
