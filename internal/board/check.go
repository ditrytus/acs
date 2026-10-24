package board

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/ditrytus/acs/internal/profile"
)

// defaultCheckTimeout is the time limit for a check validator's command.
// When the limit ends, the engine kills the whole process group, and the
// check fails.
const defaultCheckTimeout = 10 * time.Minute

// checkKillDelay bounds how long the engine waits, after it kills a check's
// process group, for the command's pipes to close.
const checkKillDelay = 5 * time.Second

// checkOutputLines and checkOutputBytes bound the output tail that a
// check.ran event keeps, and the error tail that an action.ran event keeps.
const (
	checkOutputLines = 20
	checkOutputBytes = 2048
)

// runChecks runs each check validator of tr, in the order that the profile
// declares, and stops at the first one that fails. It holds no lock on the
// log, so a long check does not stop other agents from working. It
// resolves the directory to run in, [Project.checkDir], only if tr has at
// least one check validator: a transition with none never needs the
// task's own repository, so a task with an unresolvable repo label
// ([Project.ResolveRepo]) is not refused by a move that never reads it.
func (p *Project) runChecks(t *Task, tr profile.Transition) (ran []CheckRan, failed *CheckRan, err error) {
	var dir string
	for _, v := range tr.Validate {
		command, resolveIn := v.Check, tr.Dir()
		switch v.Kind() {
		case "check":
		case "repo-check":
			resolveIn = p.Root
			if command, err = p.repoCheckCommand(t); err != nil {
				return nil, nil, err
			}
		default:
			continue
		}
		if dir == "" {
			if dir, err = p.checkDir(t); err != nil {
				return nil, nil, err
			}
		}
		ran = append(ran, p.runCheck(t, command, dir, resolveIn))
		if !ran[len(ran)-1].Pass {
			return ran, &ran[len(ran)-1], nil
		}
	}
	return ran, nil, nil
}

// runCheck runs command through sh -c, in dir, with the caller's own
// environment plus the environment of a probe (ACS_TASK, ACS_BOARD,
// ACS_STATUS, ACS_STATUS_SINCE, one ACS_LINK_<KIND> per link of t and one
// ACS_LABEL_<NAME> per label of t; see [callerEnviron] and
// [Project.probeEnv]). If the first word of command
// names a file beside profileDir — tr.Dir()
// of the transition the validator belongs to — [profile.Profile.CheckCommand]
// resolves it there, the same as a probe path. If the command does not
// finish within the time limit, runCheck kills its whole process group, and
// the check fails.
func (p *Project) runCheck(t *Task, command, dir, profileDir string) CheckRan {
	start := time.Now()
	if _, err := os.Stat(dir); errors.Is(err, os.ErrNotExist) {
		return CheckRan{
			Command:  command,
			Dir:      dir,
			Duration: time.Since(start).Round(time.Millisecond).String(),
			ExitCode: -1,
			Output:   fmt.Sprintf("the directory %q does not exist (acs.yaml: workdir)", dir),
		}
	}

	timeout := p.checkTimeout
	if timeout <= 0 {
		timeout = defaultCheckTimeout
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, "sh", "-c", p.Profile.CheckCommand(profileDir, command))
	cmd.Dir = dir
	cmd.Env = append(callerEnviron(), p.probeEnv(t)...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.WaitDelay = checkKillDelay
	cmd.Cancel = func() error {
		return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out

	runErr := cmd.Run()
	r := CheckRan{
		Command:  command,
		Dir:      dir,
		Duration: time.Since(start).Round(time.Millisecond).String(),
		TimedOut: ctx.Err() != nil,
		Output:   tail(out.Bytes(), checkOutputLines, checkOutputBytes),
	}
	if commit, err := gitHead(dir); err == nil {
		r.Commit = commit
	}
	var exitErr *exec.ExitError
	switch {
	case runErr == nil:
		r.Pass = true
	case errors.As(runErr, &exitErr):
		r.ExitCode = exitErr.ExitCode()
	default:
		r.ExitCode = -1
	}
	return r
}

// repoCheckCommand returns the command that the repo-check validator runs
// for task t: the check of the entry of repos: that t's repo label names;
// else, for a task on the project's own repository, the top-level check;
// else make check.
func (p *Project) repoCheckCommand(t *Task) (string, error) {
	repo, err := p.ResolveRepo(t)
	if err != nil {
		return "", err
	}
	if repo.Name != "" {
		if c := p.Config.Repos[repo.Name].Check; c != "" {
			return string(c), nil
		}
	} else if p.Config.Check != "" {
		return string(p.Config.Check), nil
	}
	return "make check", nil
}

// checkDir returns the directory that a check command of task t runs in, in
// this order:
//
//  1. the workdir that t records, once worktree.create has made it and
//     while that directory still exists.
//  2. the caller's current directory, if it is a git worktree of the same
//     repository as t's own resolved repository, [Project.ResolveRepo].
//  3. that repository's own workdir: the entry of repos: that t's own
//     repo label names, or the project's workdir (the project root, if it
//     names none) with no such label.
func (p *Project) checkDir(t *Task) (string, error) {
	if t.Workdir != "" {
		if _, err := os.Stat(t.Workdir); err == nil {
			return t.Workdir, nil
		}
	}
	repo, err := p.ResolveRepo(t)
	if err != nil {
		return "", err
	}
	if caller, err := os.Getwd(); err == nil && sameRepository(caller, repo.Workdir) {
		return caller, nil
	}
	return repo.Workdir, nil
}

// workdirOrRoot returns the project's configured workdir, resolved against
// the project root, or the project root if the project names no workdir.
func (p *Project) workdirOrRoot() string {
	return resolvePath(p.Root, p.Config.Workdir)
}

// resolvePath resolves path, a workdir-shaped field of [Config] or
// [RepoConfig], against root: root itself if path is empty, path
// unchanged if it is already absolute, or path joined to root.
func resolvePath(root, path string) string {
	if path == "" {
		return root
	}
	if filepath.IsAbs(path) {
		return path
	}
	return filepath.Join(root, path)
}

// sameRepository reports whether a and b are directories of the same git
// repository, by comparing `git rev-parse --git-common-dir`.
func sameRepository(a, b string) bool {
	ca, aerr := gitCommonDir(a)
	cb, berr := gitCommonDir(b)
	return aerr == nil && berr == nil && ca == cb
}

// gitCommonDir returns the resolved git common directory of dir: the main
// repository directory that dir shares with every one of its git worktrees.
// It resolves symlinks, because git itself resolves them in some of its
// output but not all, and two equal directories must compare equal.
func gitCommonDir(dir string) (string, error) {
	abs, err := resolvedAbs(dir)
	if err != nil {
		return "", err
	}
	out, err := exec.Command("git", "-C", abs, "rev-parse", "--git-common-dir").Output()
	if err != nil {
		return "", err
	}
	common := strings.TrimSpace(string(out))
	if !filepath.IsAbs(common) {
		common = filepath.Join(abs, common)
	}
	common, err = resolvedAbs(common)
	if err != nil {
		return "", err
	}
	return common, nil
}

// resolvedAbs returns path as an absolute path with every symlink resolved.
func resolvedAbs(path string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	resolved, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return "", err
	}
	return resolved, nil
}

// gitHead returns the commit that HEAD names in dir, or an error if dir is
// not a git repository.
func gitHead(dir string) (string, error) {
	out, err := exec.Command("git", "-C", dir, "rev-parse", "HEAD").Output()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

// tail returns the last maxLines lines of data, cut again to the last
// maxBytes bytes.
func tail(data []byte, maxLines, maxBytes int) string {
	text := strings.TrimRight(string(data), "\n")
	if text == "" {
		return ""
	}
	lines := strings.Split(text, "\n")
	if len(lines) > maxLines {
		lines = lines[len(lines)-maxLines:]
	}
	out := strings.Join(lines, "\n")
	if len(out) > maxBytes {
		out = out[len(out)-maxBytes:]
	}
	return out
}

// checkFailedError explains why a check validator refused a move: the exit
// code and the same output tail that the check.ran event records.
func checkFailedError(r CheckRan) error {
	msg := fmt.Sprintf("check %q failed: exit code %d", r.Command, r.ExitCode)
	if r.TimedOut {
		msg += " (the time limit ended it)"
	}
	if r.Output != "" {
		msg += "\n" + r.Output
	}
	return errors.New(msg)
}
