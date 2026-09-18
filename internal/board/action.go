package board

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/ditrytus/acs/internal/profile"
)

// builtActions are the action names the engine can run. A name from
// [profile.KnownActions] that is not a key here still parses, but
// [Project.runAction] refuses it with [ErrNotImplemented].
var builtActions = map[string]func(*Project, *Task) (ActionRan, error){
	"branch.create":   (*Project).branchCreate,
	"worktree.create": (*Project).worktreeCreate,
}

// allBuilt reports whether [builtActions] knows every name in names.
func allBuilt(names []string) bool {
	for _, name := range names {
		if _, ok := builtActions[name]; !ok {
			return false
		}
	}
	return true
}

// runActions runs each action of tr, in the order that the profile
// declares, and stops at the first one that fails. It holds no lock on the
// log, so a slow action does not stop other agents from working.
func (p *Project) runActions(t *Task, tr profile.Transition) (ran []ActionRan, failed *ActionRan, failErr error) {
	for _, name := range tr.Actions {
		r, err := p.runAction(t, name)
		ran = append(ran, r)
		if err != nil {
			return ran, &ran[len(ran)-1], err
		}
	}
	return ran, nil, nil
}

// runAction runs the action named name for task t and times it. An action
// that [builtActions] does not know fails with [ErrNotImplemented].
func (p *Project) runAction(t *Task, name string) (ActionRan, error) {
	start := time.Now()
	fn, ok := builtActions[name]
	if !ok {
		err := fmt.Errorf("action %q: %w", name, ErrNotImplemented)
		return ActionRan{Action: name, Duration: elapsed(start), Error: tail([]byte(err.Error()), checkOutputLines, checkOutputBytes)}, err
	}
	if p.actionDelay > 0 {
		time.Sleep(p.actionDelay)
	}
	r, err := fn(p, t)
	r.Action = name
	r.Duration = elapsed(start)
	if err != nil {
		err = fmt.Errorf("action %q failed: %w", name, err)
		r.Error = tail([]byte(err.Error()), checkOutputLines, checkOutputBytes)
		return r, err
	}
	r.Pass = true
	return r, nil
}

// elapsed returns the time since start, for an action.ran event's Duration.
func elapsed(start time.Time) string {
	return time.Since(start).Round(time.Millisecond).String()
}

// branchCreate makes the task's branch in the project workdir: the lower
// case task prefix, the task number, and a slug of the title, made from
// origin/<default branch>. It is idempotent: a branch that already matches
// the task, of any slug, is reused.
func (p *Project) branchCreate(t *Task) (ActionRan, error) {
	dir := p.workdirOrRoot()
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

// worktreeCreate makes a git worktree for the task's branch at
// [Project.WorktreesDir]/<TASK-ID>. It needs branch.create before it in the
// same list, or an existing branch for the task. It is idempotent: a
// worktree that already checks out the branch, at any path, is reused.
func (p *Project) worktreeCreate(t *Task) (ActionRan, error) {
	dir := p.workdirOrRoot()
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
	target := filepath.Join(p.WorktreesDir(), t.ID)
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
