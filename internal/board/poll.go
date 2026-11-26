package board

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/ditrytus/acs/internal/profile"
)

// acsLinkPrefix is the prefix of every per-kind link variable that
// [Project.probeEnv] sets; see [callerEnviron].
const acsLinkPrefix = "ACS_LINK_"

// acsLabelPrefix is the prefix of every per-name label variable that
// [Project.probeEnv] sets; see [callerEnviron].
const acsLabelPrefix = "ACS_LABEL_"

// defaultProbeTimeout is the time limit for the probe command of a trigger.
const defaultProbeTimeout = 30 * time.Second

// A PollMove is one move that a run of [Project.Poll] made.
type PollMove struct {
	ID       string
	From     string
	To       string
	On       string
	Evidence string
}

// PollResult is the outcome of one run of [Project.Poll].
type PollResult struct {
	// Moved lists the tasks that a probe moved, in the order Poll moved
	// them.
	Moved []PollMove

	// Errors lists what went wrong in the run: a probe with an exit code
	// other than 0 or 1, a probe that ran longer than its time limit, or a
	// move that a probe found correct but a validator then refused.
	// None of these write anything. A later run tries again.
	Errors []error
}

// Poll makes one run on every task that existed when it started. For each
// task, it finds the transitions from the current status of the task that
// fire `on:` a trigger. It takes them in [profile.Workflow.TriggeredFrom]'s
// priority order — the lowest `order:` first, then the name — and runs
// their probes until one exits 0. It then makes that move as the actor
// [profile.ActorSystem], naming the transition whose probe fired, so
// [Project.MoveTask] uses exactly that one even when another transition
// shares its from and to. Validators and limits apply as for any move. A
// refusal writes nothing.
//
// Before it runs the probes of a task, Poll reads the status of the task.
// It reads the status of the task again right after, to make sure that no
// different actor moved the task while a probe ran. If one did, Poll makes
// no move for that task in this run. A later run tries again.
func (p *Project) Poll() (PollResult, error) {
	first, err := p.State()
	if err != nil {
		return PollResult{}, p.explain(err)
	}
	var res PollResult
	for _, id := range first.Order {
		s, err := p.State()
		if err != nil {
			return res, p.explain(err)
		}
		t, err := s.Task(id)
		if err != nil {
			continue
		}
		w := p.Profile.Workflows[t.Workflow]
		for _, tr := range w.TriggeredFrom(t.Status) {
			happened, evidence, perr := p.runProbe(t, tr.On)
			if perr != nil {
				res.Errors = append(res.Errors, fmt.Errorf("%s: trigger %s: %w", id, tr.On, perr))
				continue
			}
			if !happened {
				continue
			}
			fresh, err := p.State()
			if err != nil {
				res.Errors = append(res.Errors, p.explain(err))
				break
			}
			cur, err := fresh.Task(id)
			if err != nil {
				break
			}
			if cur.SinceSeq != t.SinceSeq {
				break // the task moved while the probe ran. A later run tries again.
			}
			_, merr := p.MoveTask(Actor{Name: profile.ActorSystem}, Move{ID: id, To: tr.To, Transition: tr.Name, On: tr.On, Evidence: evidence})
			if merr != nil {
				res.Errors = append(res.Errors, fmt.Errorf("%s: %w", id, merr))
			} else {
				res.Moved = append(res.Moved, PollMove{ID: id, From: t.Status, To: tr.To, On: tr.On, Evidence: evidence})
			}
			break
		}
	}
	p.runDeferredReturns()
	return res, nil
}

// runProbe runs the probe of the trigger named on for task t: `sh PATH`, in
// the project root, with a time limit of [defaultProbeTimeout]. Its
// environment has ACS_TASK, ACS_BOARD, ACS_STATUS (the current status of
// t), ACS_STATUS_SINCE (RFC 3339, when t entered that status), one
// ACS_LINK_<KIND> for each link of t, and one ACS_LABEL_<NAME> for each
// label of t — and nothing else of either shape: see [callerEnviron]. Exit
// 0 means the trigger fired: the first line of stdout is the evidence.
// Exit 1 means the event did not occur. Each other exit code, or the time
// limit, is an error. It changes nothing.
func (p *Project) runProbe(t *Task, on string) (happened bool, evidence string, err error) {
	path, err := p.Profile.TriggerProbePath(on)
	if err != nil {
		return false, "", err
	}

	timeout := p.probeTimeout
	if timeout <= 0 {
		timeout = defaultProbeTimeout
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, "sh", path)
	cmd.Dir = p.Root
	cmd.Env = append(callerEnviron(), p.probeEnv(t)...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.WaitDelay = checkKillDelay
	cmd.Cancel = func() error {
		return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
	// combined takes the output of both streams, so it needs a lock: Cmd
	// copies stdout and stderr in two different goroutines when they go to
	// two different writers, unlike [runCheck], which gives both streams
	// the very same writer and lets Cmd fold them into one goroutine.
	var stdout bytes.Buffer
	combined := &syncBuffer{}
	cmd.Stdout = io.MultiWriter(&stdout, combined)
	cmd.Stderr = combined

	runErr := cmd.Run()
	if ctx.Err() != nil {
		return false, "", fmt.Errorf("probe %s timed out after %s", on, timeout)
	}
	var exitErr *exec.ExitError
	switch {
	case runErr == nil:
		return true, firstLine(stdout.String()), nil
	case errors.As(runErr, &exitErr) && exitErr.ExitCode() == 1:
		return false, "", nil
	case errors.As(runErr, &exitErr):
		return false, "", probeError(on, exitErr.ExitCode(), combined.Bytes())
	default:
		return false, "", fmt.Errorf("probe %s: %w", on, runErr)
	}
}

// syncBuffer is a [bytes.Buffer] that two goroutines can write to at the
// same time.
type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) Bytes() []byte {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Bytes()
}

// callerEnviron returns the process's own environment, with every variable
// [probeEnv] sets for a task removed: ACS_STATUS, ACS_STATUS_SINCE, each
// ACS_LINK_<KIND>, each ACS_LABEL_<NAME> and each ACS_SETTING_<NAME>. runProbe and runCheck build a
// probe's or a check's environment by appending probeEnv(t) to this, rather
// than to [os.Environ] directly, so a variable this process happens to
// carry from a task of its own — for example its own PR link, when acs
// runs inside a session that acs itself started — cannot show through as a
// stray fact of a different task: probeEnv sets ACS_LINK_<KIND> and
// ACS_LABEL_<NAME> only for a link or a label the task actually has, so a
// kind or a name the task lacks would otherwise keep whatever value the
// caller's environment held, with nothing appended after it to override
// that value.
func callerEnviron() []string {
	base := os.Environ()
	env := make([]string, 0, len(base))
	for _, kv := range base {
		name, _, _ := strings.Cut(kv, "=")
		if name == "ACS_AFTER" || name == "ACS_AFTER_REMAINING" || name == "ACS_STATUS" || name == "ACS_STATUS_SINCE" || strings.HasPrefix(name, "ACS_STACKED_") ||
			strings.HasPrefix(name, acsLinkPrefix) || strings.HasPrefix(name, acsLabelPrefix) || strings.HasPrefix(name, acsSettingPrefix) {
			continue
		}
		env = append(env, kv)
	}
	return env
}

// probeEnv returns the extra environment of a run of a probe for task t, in
// addition to ACS_TASK and ACS_BOARD.
func (p *Project) probeEnv(t *Task) []string {
	env := []string{
		"ACS_TASK=" + t.ID,
		"ACS_BOARD=" + p.Root,
		"ACS_STATUS=" + t.Status,
		"ACS_STATUS_SINCE=" + t.Since.UTC().Format(time.RFC3339),
	}
	kinds := make([]string, 0, len(t.Links))
	for k := range t.Links {
		kinds = append(kinds, k)
	}
	sort.Strings(kinds)
	for _, k := range kinds {
		env = append(env, acsLinkPrefix+linkEnvName(k)+"="+t.Links[k])
	}
	names := make([]string, 0, len(t.Labels))
	for n := range t.Labels {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		env = append(env, acsLabelPrefix+linkEnvName(n)+"="+t.Labels[n])
	}
	env = append(env, p.settingEnv()...)
	env = append(env, p.stackEnv(t)...)
	return append(env, p.afterEnv(t)...)
}

// afterEnv returns the two after variables of task t: ACS_AFTER, the tasks
// that t finishes after (its base included), and ACS_AFTER_REMAINING, those
// not yet done. Each is empty when it does not apply.
func (p *Project) afterEnv(t *Task) []string {
	var all, remaining []string
	if s, err := p.State(); err == nil {
		all = afterIDs(t)
		_, remaining = p.afterProgress(s, t, "")
	}
	return []string{
		"ACS_AFTER=" + strings.Join(all, ","),
		"ACS_AFTER_REMAINING=" + strings.Join(remaining, ","),
	}
}

// stackEnv returns the four stack variables of task t: ACS_STACKED_ON,
// ACS_STACKED_ON_BRANCH, ACS_STACKED_ON_STATUS and ACS_STACKED_BY. Each is
// empty when it does not apply. [Project.stackedOnBase] gives the base and its branch.
func (p *Project) stackEnv(t *Task) []string {
	var base, branch, status, by string
	if s, err := p.State(); err == nil {
		by = strings.Join(s.StackedBy(t.ID), ",")
		var b *Task
		if b, branch = p.stackedOnBase(s, t); b != nil {
			base, status = b.ID, b.Status
		}
	}
	return []string{
		"ACS_STACKED_ON=" + base,
		"ACS_STACKED_ON_BRANCH=" + branch,
		"ACS_STACKED_ON_STATUS=" + status,
		"ACS_STACKED_BY=" + by,
	}
}

// stackedOnBase returns the base task of t, or nil when t is not stacked, and the
// base branch of t. That branch is the one t started from, which its pull
// request targets while the base is open. A task that recorded no start, or
// whose base is done, gets the base's own branch.
func (p *Project) stackedOnBase(s *State, t *Task) (base *Task, branch string) {
	base, ok := s.Tasks[t.StackedOn]
	if !ok {
		return nil, ""
	}
	if t.BranchFrom != "" && !p.isDone(s, base.ID) {
		return base, t.BranchFrom
	}
	return base, base.Branch
}

// linkEnvName returns the ACS_LINK_<KIND> or ACS_LABEL_<NAME> suffix for a
// link kind or a label name, for example "PR" for "pr".
func linkEnvName(kind string) string {
	return strings.ToUpper(strings.ReplaceAll(kind, "-", "_"))
}

// firstLine returns the first line of s, cut of white space, for the
// evidence of a probe.
func firstLine(s string) string {
	line, _, _ := strings.Cut(s, "\n")
	return strings.TrimSpace(line)
}

// probeError formats the failure of a probe: its exit code, and the tail of
// the mixed output of the probe, if it printed one.
func probeError(on string, code int, output []byte) error {
	if out := tail(output, checkOutputLines, checkOutputBytes); out != "" {
		return fmt.Errorf("probe %s: exit code %d: %s", on, code, out)
	}
	return fmt.Errorf("probe %s: exit code %d", on, code)
}
