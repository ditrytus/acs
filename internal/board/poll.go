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
	"time"

	"github.com/ditrytus/acs/internal/checkwait"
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

// maxProbesAtOnce is how many probes a pass of [Project.Poll] runs at the
// same time.
const maxProbesAtOnce = 8

// A PollMove is one move that a pass of [Project.Poll] made.
type PollMove struct {
	ID       string `json:"id"`
	From     string `json:"from"`
	To       string `json:"to"`
	On       string `json:"on"`
	Evidence string `json:"evidence"`
}

// String returns the line that reports m.
func (m PollMove) String() string {
	return fmt.Sprintf("%s: %s -> %s (on %s: %s)", m.ID, m.From, m.To, m.On, m.Evidence)
}

// PollResult is the outcome of one pass of [Project.Poll].
type PollResult struct {
	// Moved lists the tasks that a probe moved, in the order Poll moved
	// them.
	Moved []PollMove

	// Errors lists what went wrong in the pass: a probe with an exit code
	// other than 0 or 1, a probe that ran longer than its time limit, or a
	// move that a probe found correct but a validator then refused. Such a
	// failure writes nothing, and a later pass tries again.
	//
	// A move is not in the list when limits are its only refusal and one of
	// them is a named limit. It waits for room, and is in Pass.Held. So is a
	// move that an open item holds and no validator refuses.
	Errors []error

	// Pass is the record of the pass.
	Pass PollPass
}

// A stateReader returns the state of the board as it is now.
type stateReader func() (*State, error)

// A pollJob is the probes of one task, with the facts of the task as the pass
// read them.
type pollJob struct {
	id, status  string
	sinceSeq    int
	transitions []profile.Transition
	env         []string
}

// A probeReport is the outcome of one probe of the job at index job. last
// marks the final probe of that job.
type probeReport struct {
	job        int
	transition profile.Transition
	happened   bool
	evidence   string
	err        error
	last       bool
}

// Poll makes one pass over every task that existed when it started. For each
// task, it finds the transitions from the current status of the task that
// fire `on:` a trigger. It takes them in [profile.Workflow.TriggeredFrom]'s
// priority order — the lowest `order:` first, then the name — and runs
// their probes until one exits 0. The probes of different tasks run at the
// same time, at most [maxProbesAtOnce] of them. Poll sets the environment of
// every probe from the board as it was when the pass started. A command that a
// probe runs reads the current board.
//
// Poll makes the moves one at a time, in board order (the order in which the
// tasks were created), as the actor
// [profile.ActorSystem], naming the transition whose probe fired, so
// [Project.MoveTask] uses exactly that one even when another transition
// shares its from and to. It makes no move for a task that changed status
// after the pass read it, also through an earlier move of the same pass, and
// lists that move in Pass.Dropped. Validators and limits apply as for any move.
// A refusal writes nothing, and a later pass tries again.
//
// Poll keeps a record of the pass as it goes ([Project.LastPoll]).
//
// A signal that stops the probes ([StopCommands]) cuts the pass short: Poll
// makes no more moves, keeps the record with no end, and returns what it did
// with [ErrInterrupted].
func (p *Project) Poll() (PollResult, error) {
	return p.poll("acs poll", nil)
}

// passByRelay is the [PollPass.By] of a pass of the relay.
const passByRelay = "acs relay"

// RelayPass is [Project.Poll] for `acs relay`: the pass and its moves take
// their states from read, so that a process that runs many passes reads the
// log once ([Follower.Next]).
func (p *Project) RelayPass(read func() (*State, error)) (PollResult, error) {
	return p.poll(passByRelay, read)
}

// poll is [Project.Poll] for the command by. With waitRead set, the pass and
// its moves take their states from it, as [Move] says; with nil, they read the
// board as [Project.State] does. Each write still reads the log under its lock.
func (p *Project) poll(by string, waitRead stateReader) (PollResult, error) {
	read := waitRead
	if read == nil {
		read = p.State
	}
	p.ResetPromptCache()
	now := p.now
	if now == nil {
		now = time.Now
	}
	pass := PollPass{By: by, PID: os.Getpid(), Started: now().UTC()}
	if started, ok, err := p.processStartTime(pass.PID); err == nil && ok {
		pass.ProcessStarted = started
	}
	s, err := read()
	if err != nil {
		return PollResult{}, p.explain(err)
	}
	var jobs []pollJob
	for _, id := range s.Order {
		t := s.Tasks[id]
		trs := p.Profile.Workflows[t.Workflow].TriggeredFrom(t.Status)
		if len(trs) > 0 {
			jobs = append(jobs, pollJob{id: id, status: t.Status, sinceSeq: t.SinceSeq, transitions: trs, env: p.probeEnvIn(s, t)})
		}
	}

	var res PollResult
	fail := func(err error) {
		res.Errors = append(res.Errors, err)
		pass.Errors = append(pass.Errors, err.Error())
	}
	recordFailed := false
	record := func() {
		if err := p.writePollRecord(pass); err != nil && !recordFailed {
			recordFailed = true
			fail(fmt.Errorf("could not keep the record of the pass: %w", err))
		}
	}
	record()

	final := make([]*probeReport, len(jobs))
	next := 0
	for r := range p.runProbes(jobs) {
		pass.Probes++
		if r.err != nil {
			fail(fmt.Errorf("%s: trigger %s: %w", jobs[r.job].id, r.transition.On, r.err))
		}
		if r.happened {
			pass.Fired++
		}
		if r.last {
			final[r.job] = &r
		}
		record()
		for ; next < len(jobs) && final[next] != nil; next++ {
			if !final[next].happened || commandStopper.interrupted() {
				continue
			}
			job, tr, evidence := jobs[next], final[next].transition, final[next].evidence
			_, merr := p.MoveTask(Actor{Name: profile.ActorSystem}, Move{ID: job.id, To: tr.To, Transition: tr.Name, On: tr.On, Evidence: evidence, IfSince: job.sinceSeq, read: waitRead})
			var waits waitError
			var items holdError
			switch {
			case errors.Is(merr, ErrInterrupted):
				// The record has no such move: the pass did not end.
			case errors.Is(merr, errTaskMoved):
				pass.Dropped = append(pass.Dropped, PollDropped{ID: job.id, From: job.status, To: tr.To, On: tr.On})
			case errors.As(merr, &items):
				reason := strings.ReplaceAll(items.Error(), "\n", "; ")
				pass.Held = append(pass.Held, PollHeld{ID: job.id, From: job.status, To: tr.To, On: tr.On, Reason: reason, ByItem: true})
			case errors.As(merr, &waits):
				reason := strings.ReplaceAll(waits.Error(), "\n", "; ")
				pass.Held = append(pass.Held, PollHeld{ID: job.id, From: job.status, To: tr.To, On: tr.On, Reason: reason})
			case merr != nil:
				fail(fmt.Errorf("%s: %w", job.id, merr))
			default:
				pass.Moves = append(pass.Moves, PollMove{ID: job.id, From: job.status, To: tr.To, On: tr.On, Evidence: evidence})
			}
			record()
		}
	}
	if commandStopper.interrupted() {
		record()
		res.Moved, res.Pass = pass.Moves, pass
		return res, fmt.Errorf("%w: the pass was cut short", ErrInterrupted)
	}
	p.runDeferredReturns(read)
	for _, err := range p.runDeliveries(read) {
		fail(err)
	}
	pass.Ended = now().UTC()
	record()
	res.Moved, res.Pass = pass.Moves, pass
	return res, nil
}

// runProbes runs the probes of the jobs, the jobs at the same time and the
// probes of one job in their order until one fires. It sends the outcome of
// each probe, and closes the channel after the last one. The channel holds
// every outcome, so a slow reader does not hold a probe back.
func (p *Project) runProbes(jobs []pollJob) <-chan probeReport {
	total := 0
	queue := make(chan int, len(jobs))
	for i, j := range jobs {
		total += len(j.transitions)
		queue <- i
	}
	close(queue)
	reports := make(chan probeReport, total)
	var workers sync.WaitGroup
	for range min(maxProbesAtOnce, len(jobs)) {
		workers.Add(1)
		go func() {
			defer workers.Done()
			for i := range queue {
				for k, tr := range jobs[i].transitions {
					happened, evidence, err := p.runProbe(tr.On, jobs[i].env)
					if errors.Is(err, ErrInterrupted) {
						return
					}
					last := happened || k == len(jobs[i].transitions)-1
					reports <- probeReport{job: i, transition: tr, happened: happened, evidence: evidence, err: err, last: last}
					if last {
						break
					}
				}
			}
		}()
	}
	go func() {
		workers.Wait()
		close(reports)
	}()
	return reports
}

// runProbe runs the probe of the trigger named on: `sh PATH`, in the project
// root, with a time limit of [defaultProbeTimeout]. Its environment is
// [Project.scriptEnv] of taskEnv, the environment of the task as the pass
// read it ([Project.probeEnvIn]), with ACS_ACTOR set to
// [profile.ActorSystem]. Exit
// 0 means the trigger fired: the first line of stdout is the evidence.
// Exit 1 means the event did not occur. Each other exit code, or the time
// limit, is an error. It changes nothing.
func (p *Project) runProbe(on string, taskEnv []string) (happened bool, evidence string, err error) {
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
	cmd.Env = p.scriptEnv(Actor{Name: profile.ActorSystem}, taskEnv)
	// combined takes the output of both streams, so it needs a lock: Cmd
	// copies stdout and stderr in two different goroutines when they go to
	// two different writers, unlike [runCheck], which gives both streams
	// the very same writer and lets Cmd fold them into one goroutine.
	var stdout bytes.Buffer
	combined := &syncBuffer{}
	cmd.Stdout = io.MultiWriter(&stdout, combined)
	cmd.Stderr = combined

	runErr := runStoppable(cmd)
	if errors.Is(runErr, ErrInterrupted) {
		return false, "", runErr
	}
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

// scriptEnv returns the environment of a probe, a check or a script action:
// [callerEnviron], then taskEnv ([Project.probeEnv]), then ACS_ACTOR set to
// the name of a, which is the actor that the move's event records. When ACS_AGENT is not
// set and the process is a harness session with a [SessionRecord],
// ACS_AGENT is the agent of that record, because the command itself acts as
// that agent ([DetectIdentity]).
func (p *Project) scriptEnv(a Actor, taskEnv []string) []string {
	env := append(callerEnviron(), taskEnv...)
	env = append(env, "ACS_ACTOR="+a.Name)
	if id, err := DetectIdentity(p, os.Getenv); err == nil && id.FromRecord {
		env = append(env, "ACS_AGENT="+id.Actor.Name)
	}
	return env
}

// callerEnviron returns the process's own environment, with every variable
// [probeEnv] sets for a task removed: ACS_STATUS, ACS_STATUS_SINCE, each
// ACS_LINK_<KIND>, each ACS_LABEL_<NAME> and each ACS_SETTING_<NAME>. It
// removes ACS_ACTOR too, which [Project.scriptEnv] sets.
// [Project.scriptEnv] builds the environment of a probe, a check or a script
// action by appending the task's own variables to this, rather than to
// [os.Environ] directly, so a variable this process happens to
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
		if name == checkwait.Env || name == "ACS_ACTOR" || name == "ACS_AFTER" || name == "ACS_AFTER_REMAINING" || name == "ACS_STATUS" || name == "ACS_STATUS_SINCE" || strings.HasPrefix(name, "ACS_STACKED_") ||
			strings.HasPrefix(name, acsLinkPrefix) || strings.HasPrefix(name, acsLabelPrefix) || strings.HasPrefix(name, acsSettingPrefix) {
			continue
		}
		env = append(env, kv)
	}
	return env
}

// probeEnv returns the extra environment of a run of a probe or a check for
// task t, as the board is now. It holds ACS_TASK, ACS_BOARD, ACS_STATUS (the
// current status of t), ACS_STATUS_SINCE (RFC 3339, when t entered that
// status), one ACS_LINK_<KIND> for each link of t, one ACS_LABEL_<NAME> for
// each label of t, the settings, and the stack and after variables.
func (p *Project) probeEnv(t *Task) []string {
	s, err := p.State()
	if err != nil {
		s = nil
	}
	return p.probeEnvIn(s, t)
}

// probeEnvIn is [Project.probeEnv] over a state s that the caller already
// read. With a nil s, the stack and after variables are empty.
func (p *Project) probeEnvIn(s *State, t *Task) []string {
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
	env = append(env, p.stackEnv(s, t)...)
	return append(env, p.afterEnv(s, t)...)
}

// afterEnv returns the two after variables of task t: ACS_AFTER, the tasks
// that t finishes after (its base included), and ACS_AFTER_REMAINING, those
// not yet done. Each is empty when it does not apply.
func (p *Project) afterEnv(s *State, t *Task) []string {
	var all, remaining []string
	if s != nil {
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
// empty when it does not apply. ACS_STACKED_ON_BRANCH is the current branch of the
// base task, which a restack changes. It is empty when the base task has no branch.
func (p *Project) stackEnv(s *State, t *Task) []string {
	var base, branch, status, by string
	if s != nil {
		by = strings.Join(s.StackedBy(t.ID), ",")
		if b, ok := s.Tasks[t.StackedOn]; ok {
			base, branch, status = b.ID, b.Branch, b.Status
		}
	}
	return []string{
		"ACS_STACKED_ON=" + base,
		"ACS_STACKED_ON_BRANCH=" + branch,
		"ACS_STACKED_ON_STATUS=" + status,
		"ACS_STACKED_BY=" + by,
	}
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
