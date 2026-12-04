// Command checkqueue lets one heavy command of this repository run at a time
// on a machine. The others wait, first come, first served.
//
//	checkqueue run TARGET -- COMMAND [ARG...]
//	checkqueue show
//
// run takes a place in the queue, waits until the place is the first one,
// runs the command, and gives the place back. A run inside a command that
// holds the place does not queue again. TARGET is the make target that the
// messages name. show prints the queue.
//
// The queue is the folder that ACS_CHECK_QUEUE_DIR names, else
// acs-check-queue in the user's cache folder. A run that waits prints a line
// each 30 seconds, or each ACS_CHECK_QUEUE_EVERY. If ACS_CHECK_WAIT_FILE is
// set, the run adds the seconds that it waits to the number in that file, so
// that acs does not count them against its time limit for a check.
package main

import (
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const (
	dirEnv      = "ACS_CHECK_QUEUE_DIR"
	everyEnv    = "ACS_CHECK_QUEUE_EVERY"
	waitFileEnv = "ACS_CHECK_WAIT_FILE"
	// heldEnv names the ticket of the command that holds the place, for the
	// runs inside it.
	heldEnv = "ACS_CHECK_QUEUE_HELD"
)

const usage = "usage: checkqueue run TARGET -- COMMAND [ARG...] | checkqueue show"

// runner runs commands one at a time through its queue.
type runner struct {
	queue    queue
	poll     time.Duration
	every    time.Duration
	waitFile string
	held     string
	messages io.Writer
	signals  <-chan os.Signal
}

func main() {
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP)
	r := runner{
		poll:     200 * time.Millisecond,
		every:    30 * time.Second,
		waitFile: os.Getenv(waitFileEnv),
		held:     os.Getenv(heldEnv),
		messages: os.Stderr,
		signals:  signals,
	}
	if d, err := time.ParseDuration(os.Getenv(everyEnv)); err == nil && d > 0 {
		r.every = d
	}
	code, err := r.main(os.Args[1:])
	if err != nil {
		fmt.Fprintln(os.Stderr, "check-queue:", err)
		code = max(code, 1)
	}
	os.Exit(code)
}

func (r runner) main(args []string) (int, error) {
	dir := os.Getenv(dirEnv)
	if dir == "" {
		cache, err := os.UserCacheDir()
		if err != nil {
			return 1, err
		}
		dir = filepath.Join(cache, "acs-check-queue")
	}
	r.queue = queue{dir: dir}
	switch {
	case len(args) == 1 && args[0] == "show":
		return 0, r.show(os.Stdout)
	case len(args) >= 4 && args[0] == "run" && args[2] == "--":
		worktree, err := os.Getwd()
		if err != nil {
			return 1, err
		}
		return r.run(worktree, args[1], args[3:])
	}
	return 2, errors.New(usage)
}

// show writes one line for each command of the queue.
func (r runner) show(w io.Writer) error {
	entries, err := r.queue.entries()
	if err != nil {
		return err
	}
	if len(entries) == 0 {
		fmt.Fprintln(w, "no check runs")
		return nil
	}
	now := time.Now()
	for _, e := range entries {
		fmt.Fprintf(w, "%s: make %s in %s\n", e.describe(now), e.Target, e.Worktree)
	}
	return nil
}

// run runs command when it is the turn of this process, and returns the exit
// code of the command.
func (r runner) run(worktree, target string, command []string) (int, error) {
	inside, err := r.insideHolder()
	if err != nil {
		return 1, err
	}
	if inside {
		return r.execute(command, r.held)
	}
	p, err := r.queue.join(worktree, target)
	if err != nil {
		return 1, err
	}
	defer func() {
		if err := r.queue.leave(p); err != nil {
			fmt.Fprintln(r.messages, "check-queue:", err)
		}
	}()
	if sig, err := r.wait(p); err != nil {
		return 1, err
	} else if sig != nil {
		return 128 + int(sig.(syscall.Signal)), nil
	}
	if err := r.queue.start(p); err != nil {
		return 1, err
	}
	return r.execute(command, p.entry.path)
}

// insideHolder reports whether this run is a part of the command that holds
// the place: the ticket that its environment names is the first of the queue.
func (r runner) insideHolder() (bool, error) {
	if r.held == "" {
		return false, nil
	}
	entries, err := r.queue.entries()
	return err == nil && len(entries) > 0 && entries[0].path == r.held, err
}

// wait returns when p is the first of the queue, or with the signal that
// interrupted the wait.
func (r runner) wait(p *place) (os.Signal, error) {
	before := r.waited()
	poll := time.NewTicker(r.poll)
	defer poll.Stop()
	var said time.Time
	for {
		entries, err := r.queue.entries()
		if err != nil {
			return nil, err
		}
		ahead := 0
		for ahead < len(entries) && entries[ahead].path != p.entry.path {
			ahead++
		}
		if ahead == len(entries) {
			return nil, fmt.Errorf("the ticket %s is gone from the queue", p.entry.path)
		}
		waited := time.Since(p.entry.Joined)
		if ahead == 0 {
			if !said.IsZero() {
				r.report(before + waited)
				fmt.Fprintf(r.messages, "check-queue: make %s runs now, after a wait of %s\n", p.entry.Target, waited.Round(time.Second))
			}
			return nil, nil
		}
		r.report(before + waited)
		if time.Since(said) >= r.every {
			said = time.Now()
			fmt.Fprintln(r.messages, waitingLine(p.entry.Target, entries[:ahead], said))
		}
		select {
		case sig := <-r.signals:
			return sig, nil
		case <-poll.C:
		}
	}
}

// waitingLine says how many commands are ahead of the command for target, and
// what each one does.
func waitingLine(target string, ahead []entry, now time.Time) string {
	noun := "checks"
	if len(ahead) == 1 {
		noun = "check"
	}
	others := make([]string, len(ahead))
	for i, e := range ahead {
		others[i] = fmt.Sprintf("%s (make %s, %s)", e.Worktree, e.Target, e.describe(now))
	}
	return fmt.Sprintf("check-queue: make %s waits, %d %s ahead: %s", target, len(ahead), noun, strings.Join(others, "; "))
}

// waited returns the wait that the wait file holds already, from an earlier
// command of the same check.
func (r runner) waited() time.Duration {
	data, err := os.ReadFile(r.waitFile)
	if err != nil {
		return 0
	}
	seconds, err := strconv.ParseFloat(strings.TrimSpace(string(data)), 64)
	if err != nil || math.IsNaN(seconds) || math.IsInf(seconds, 0) || seconds < 0 {
		return 0
	}
	return time.Duration(seconds * float64(time.Second))
}

// report writes total to the wait file, in one step, so that a reader never
// sees a part of the number. A file that cannot be written does not stop the
// command: its wait then counts against the time limit.
func (r runner) report(total time.Duration) {
	if r.waitFile == "" {
		return
	}
	next := r.waitFile + ".next"
	err := os.WriteFile(next, fmt.Appendf(nil, "%.1f\n", total.Seconds()), 0o600)
	if err == nil {
		err = os.Rename(next, r.waitFile)
	}
	if err != nil {
		fmt.Fprintln(r.messages, "check-queue: cannot report the wait:", err)
	}
}

// execute runs command, with ticket as the place that it holds, and passes on
// each signal that this process gets. It returns when the command ends.
func (r runner) execute(command []string, ticket string) (int, error) {
	cmd := exec.Command(command[0], command[1:]...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	// The wait file is for the wait for the place only, and this command has it.
	for _, kv := range os.Environ() {
		if name, _, _ := strings.Cut(kv, "="); name != waitFileEnv && name != heldEnv {
			cmd.Env = append(cmd.Env, kv)
		}
	}
	cmd.Env = append(cmd.Env, heldEnv+"="+ticket)
	if err := cmd.Start(); err != nil {
		return 1, err
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	for {
		select {
		case sig := <-r.signals:
			// The command can be gone already; Wait then reports how it ended.
			_ = cmd.Process.Signal(sig)
		case err := <-done:
			var exit *exec.ExitError
			if !errors.As(err, &exit) {
				return 0, err
			}
			if status, ok := exit.Sys().(syscall.WaitStatus); ok && status.Signaled() {
				return 128 + int(status.Signal()), nil
			}
			return exit.ExitCode(), nil
		}
	}
}
