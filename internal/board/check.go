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
	"time"

	"github.com/ditrytus/acs/internal/checkwait"
	"github.com/ditrytus/acs/internal/profile"
	"github.com/ditrytus/acs/internal/version"
)

// defaultCheckTimeout is the time limit for a check validator's command.
// When the limit ends, the engine kills the whole process group, and the
// check fails.
const defaultCheckTimeout = 10 * time.Minute

// checkLimitEnv sets a short time limit for a check, on a fixture board of a
// development build only, for the end-to-end scenarios.
const checkLimitEnv = "ACS_FIXTURE_CHECK_LIMIT"

// checkKillDelay is how long a check, the script of an action or a probe has to
// end after [stopper.stopGroup] asks it to, before the engine kills it. It also bounds
// how long the engine waits, after such a command ended or was killed, for its
// pipes to close.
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
// Each check gets ACS_ACTOR set to the name of a ([Project.scriptEnv]).
func (p *Project) runChecks(a Actor, t *Task, tr profile.Transition, cut *Cut) (ran []CheckRan, failed *CheckRan, err error) {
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
		r, err := p.runCheck(a, t, command, dir, resolveIn, cut)
		if err != nil {
			return nil, nil, err
		}
		ran = append(ran, r)
		if !ran[len(ran)-1].Pass {
			return ran, &ran[len(ran)-1], nil
		}
	}
	return ran, nil, nil
}

// runCheck runs command through sh -c, in dir, with the environment of
// [Project.scriptEnv]: the caller's own, plus ACS_TASK, ACS_BOARD,
// ACS_STATUS, ACS_STATUS_SINCE, one ACS_LINK_<KIND> per link of t, one
// ACS_LABEL_<NAME> per label of t, ACS_ACTOR set to the name of a, and the
// ACS_AGENT of a session's record when the variable is not set. If the first
// word of command names a file beside profileDir — tr.Dir()
// of the transition the validator belongs to — [profile.Profile.CheckCommand]
// resolves it there, the same as a probe path. If the command does not
// finish within the time limit, runCheck kills its whole process group, and
// the check fails. The time limit does not count the wait that the command
// reports in the file that [checkwait.Env] names. A reported wait of more
// than [checkwait.Max] ends the check too.
//
// A signal or cut that stops the check makes runCheck return [ErrInterrupted]
// and no result.
func (p *Project) runCheck(a Actor, t *Task, command, dir, profileDir string, cut *Cut) (CheckRan, error) {
	start := time.Now()
	if _, err := os.Stat(dir); errors.Is(err, os.ErrNotExist) {
		return CheckRan{
			Command:  command,
			Dir:      dir,
			Duration: time.Since(start).Round(time.Millisecond).String(),
			ExitCode: -1,
			Output:   fmt.Sprintf("the directory %q does not exist (acs.yaml: workdir)", dir),
		}, nil
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	cmd := exec.CommandContext(ctx, "sh", "-c", p.Profile.CheckCommand(profileDir, command))
	cmd.Dir = dir
	cmd.Env = p.scriptEnv(a, p.probeEnv(t))
	// With no folder for the file, the command gets no variable and the check
	// has the time limit alone.
	var waitFile string
	if tmp, err := os.MkdirTemp("", "acs-check-"); err == nil {
		defer func() { _ = os.RemoveAll(tmp) }()
		waitFile = filepath.Join(tmp, "wait")
		cmd.Env = append(cmd.Env, checkwait.Env+"="+waitFile)
	}
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out

	cut.runs(Command{Kind: "check", Name: command})
	defer cut.runs(Command{})
	end, runErr := runWithin(cmd, cancel, p.CheckLimit(), waitFile, cut)
	if errors.Is(runErr, ErrInterrupted) {
		return CheckRan{}, fmt.Errorf("%w: the check %q was stopped; the move is not made, and the board has no new event", ErrInterrupted, command)
	}
	r := CheckRan{
		Command:       command,
		Dir:           dir,
		Duration:      time.Since(start).Round(time.Millisecond).String(),
		TimedOut:      end == limitPassed,
		WaitedTooLong: end == waitPassed,
		Output:        tail(out.Bytes(), checkOutputLines, checkOutputBytes),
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
	return r, nil
}

// CheckLimit returns the time limit of a check: [defaultCheckTimeout], or the
// one that a test sets.
func (p *Project) CheckLimit() time.Duration {
	if p.checkTimeout > 0 {
		return p.checkTimeout
	}
	if version.Build == version.Dev && p.Config.Fixture {
		if d, err := time.ParseDuration(os.Getenv(checkLimitEnv)); err == nil && d > 0 {
			return d
		}
	}
	return defaultCheckTimeout
}

// checkEnd says which limit ended a check, if one did.
type checkEnd int

const (
	notEnded checkEnd = iota
	limitPassed
	waitPassed
)

// runWithin runs cmd with [stopper.runCut] and calls stop when its time, less
// the wait that waitFile reports, passes limit, or when that wait passes
// [checkwait.Max]. A command that exits by itself before the stop reaches it
// was not ended. It returns [ErrInterrupted] for a command that a signal or
// cut stopped, and keeps in cut the wait that the command reported.
func runWithin(cmd *exec.Cmd, stop context.CancelFunc, limit time.Duration, waitFile string, cut *Cut) (checkEnd, error) {
	start := time.Now()
	done := make(chan error, 1)
	go func() { done <- commandStopper.runCut(cmd, cut) }()
	defer func() {
		cut.report(checkwait.Read(waitFile))
		cut.endCheck()
	}()
	tick := time.NewTicker(min(limit/10+time.Millisecond, time.Second))
	defer tick.Stop()
	for {
		select {
		case err := <-done:
			return notEnded, err
		case <-tick.C:
		}
		waited := checkwait.Read(waitFile)
		cut.report(waited)
		var end checkEnd
		switch {
		case waited > checkwait.Max:
			end = waitPassed
		case time.Since(start)-waited > limit:
			end = limitPassed
		default:
			continue
		}
		stop()
		err := <-done
		if errors.Is(err, ErrInterrupted) {
			return notEnded, err
		}
		if s := cmd.ProcessState; s != nil && s.Exited() {
			// The stop can turn the success of such a command into an error.
			if s.Success() {
				err = nil
			}
			return notEnded, err
		}
		return end, err
	}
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
	if r.WaitedTooLong {
		msg += fmt.Sprintf(" (it waited too long for its turn: more than %g hours)", checkwait.Max.Hours())
	}
	if r.Output != "" {
		msg += "\n" + r.Output
	}
	if r.TimedOut {
		return &timeLimitError{msg}
	}
	return errors.New(msg)
}

// ErrTimeLimit means that the time limit of a check or of the script of an
// action ended it, and thus the move was refused.
var ErrTimeLimit = errors.New("the time limit ended a command")

// A timeLimitError is an error that is [ErrTimeLimit] and has its own text.
type timeLimitError struct{ text string }

func (e *timeLimitError) Error() string { return e.text }

// Unwrap makes [errors.Is] find [ErrTimeLimit].
func (e *timeLimitError) Unwrap() error { return ErrTimeLimit }
