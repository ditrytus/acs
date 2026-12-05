package board

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

// ErrInterrupted means that a signal or a [Cut] stopped a command of the
// profile (a check, the script of an action or a probe), or that a command did
// not start, because one of them had already stopped the commands.
var ErrInterrupted = errors.New("interrupted")

// groupPoll is how often a stop looks whether a process group is empty.
const groupPoll = 20 * time.Millisecond

// groupKillLimit is how long a stop waits for a process group to be empty
// after it killed the group.
const groupKillLimit = 5 * time.Second

// A stopper stops the commands of the profile that run when the process gets
// SIGINT, SIGTERM or SIGHUP. It watches the signals only while a command
// runs, so that at other times a signal ends the process as usual. A stop is
// final: the process must end after it, and no later command starts.
type stopper struct {
	mu      sync.Mutex
	stop    chan struct{}
	running int
	idle    sync.WaitGroup
	by      os.Signal
	signals chan os.Signal
	unwatch chan struct{}
	watched chan struct{}

	// killLimit is [groupKillLimit], and warn gets the processes that a stop
	// leaves. A test replaces them.
	killLimit time.Duration
	warn      io.Writer
}

var commandStopper = newStopper()

func newStopper() *stopper {
	return &stopper{stop: make(chan struct{}), killLimit: groupKillLimit, warn: os.Stderr}
}

// StopCommands stops each command of the profile that runs, as a signal
// does, and returns when no process of those commands is left. If a process
// is left [groupKillLimit] after it was killed, StopCommands names it on
// stderr and returns.
func StopCommands() { commandStopper.stopAll() }

// StoppedBy returns the first signal that stopped the commands of the profile,
// or nil if no signal did. A process whose commands a signal stopped ends by
// that signal, so that its parent, such as a shell loop, stops too.
func StoppedBy() os.Signal {
	commandStopper.mu.Lock()
	defer commandStopper.mu.Unlock()
	return commandStopper.by
}

// Interrupted returns a channel that is closed when a signal, or
// [StopCommands], stops the commands of the profile.
func Interrupted() <-chan struct{} { return commandStopper.stop }

// AwaitStopped returns at once if nothing stopped the commands of the
// profile. If something did, it returns when no process of them is left.
func AwaitStopped() {
	if commandStopper.interrupted() {
		commandStopper.idle.Wait()
	}
}

func (s *stopper) interrupted() bool {
	select {
	case <-s.stop:
		return true
	default:
		return false
	}
}

func (s *stopper) stopAll() {
	s.interrupt(nil)
	s.idle.Wait()
}

// interrupt makes the stop. sig is the signal that asks for it, or nil.
func (s *stopper) interrupt(sig os.Signal) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.by == nil {
		s.by = sig
	}
	if !s.interrupted() {
		close(s.stop)
	}
}

// StopSignals returns the signals that stop a command of the profile. An
// interrupt or a hang-up that the parent of the process set to be ignored, as
// nohup does, is not one of them.
func StopSignals() []os.Signal {
	signals := []os.Signal{syscall.SIGTERM}
	for _, sig := range []os.Signal{os.Interrupt, syscall.SIGHUP} {
		if !signal.Ignored(sig) {
			signals = append(signals, sig)
		}
	}
	return signals
}

func (s *stopper) enter() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.interrupted() {
		return ErrInterrupted
	}
	if s.running == 0 {
		s.signals = make(chan os.Signal, 1)
		s.unwatch, s.watched = make(chan struct{}), make(chan struct{})
		signal.Notify(s.signals, StopSignals()...)
		go s.watch(s.signals, s.unwatch, s.watched)
	}
	s.running++
	s.idle.Add(1)
	return nil
}

func (s *stopper) watch(signals <-chan os.Signal, unwatch <-chan struct{}, watched chan<- struct{}) {
	defer close(watched)
	for {
		select {
		case sig := <-signals:
			s.interrupt(sig)
		case <-unwatch:
			// A signal that came before the end of the watch must not be lost.
			select {
			case sig := <-signals:
				s.interrupt(sig)
			default:
			}
			return
		}
	}
}

// leave ends the watch of one command.
func (s *stopper) leave() {
	defer s.idle.Done()
	s.mu.Lock()
	s.running--
	if s.running > 0 {
		s.mu.Unlock()
		return
	}
	signal.Stop(s.signals)
	close(s.unwatch)
	watched := s.watched
	s.mu.Unlock()
	<-watched
}

// runStoppable runs cmd, which [exec.CommandContext] made with the time limit
// of the command, in its own process group. At the time limit it kills the
// group. On a signal it asks the group to terminate, kills what is left after
// [checkKillDelay], and returns [ErrInterrupted] when the group is empty. If a
// process is left [groupKillLimit] after the kill, it names what is left in a
// warning and returns.
func runStoppable(cmd *exec.Cmd) error { return commandStopper.runStoppable(cmd) }

func (s *stopper) runStoppable(cmd *exec.Cmd) error { return s.runCut(cmd, nil) }

// runCut is [stopper.runStoppable] for a command that cut can stop too, in
// the same way. A nil cut stops nothing.
func (s *stopper) runCut(cmd *exec.Cmd, cut *Cut) error {
	if cut.stopped() {
		return ErrInterrupted
	}
	if err := s.enter(); err != nil {
		return err
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.WaitDelay = checkKillDelay
	cmd.Cancel = func() error {
		return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
	err := s.run(cmd, cut.stopping())
	s.leave()
	if s.interrupted() || cut.stopped() {
		return ErrInterrupted
	}
	return err
}

func (s *stopper) run(cmd *exec.Cmd, cut <-chan struct{}) error {
	if err := cmd.Start(); err != nil {
		return err
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		select {
		case <-s.stop:
			s.stopGroup(cmd.Process.Pid, nil)
		case <-cut:
			s.stopGroup(cmd.Process.Pid, nil)
		default:
		}
		return err
	case <-s.stop:
	case <-cut:
	}
	s.stopGroup(cmd.Process.Pid, done)
	return ErrInterrupted
}

// stopGroup asks the process group pgid to terminate, and kills it if a
// process of it is left after [checkKillDelay]. It returns when the group is
// empty and, with done, the channel of the end of the group's leader, when
// the leader ended. A process can stay after the kill, for example in an
// uninterruptible wait. Thus, [stopper.killLimit] after the kill, stopGroup
// names each process that is left and returns.
func (s *stopper) stopGroup(pgid int, done <-chan error) {
	_ = syscall.Kill(-pgid, syscall.SIGTERM)
	kill := time.After(checkKillDelay)
	var giveUp <-chan time.Time
	tick := time.NewTicker(groupPoll)
	defer tick.Stop()
	for done != nil || groupLeft(pgid) {
		select {
		case <-done:
			done = nil
		case <-tick.C:
		case <-kill:
			_ = syscall.Kill(-pgid, syscall.SIGKILL)
			giveUp = time.After(s.killLimit)
		case <-giveUp:
			if groupLeft(pgid) {
				_, _ = fmt.Fprintf(s.warn, "acs: warning: process group %d is not gone %s after SIGKILL; left: %s\n", pgid, s.killLimit, groupMembers(pgid))
				return
			}
			// The group is empty. [exec.Cmd.WaitDelay] limits the wait for done.
			giveUp = nil
		}
	}
}

// groupLeft reports whether a process of the group pgid exists, also one that
// ended and was not reaped, or one that this process cannot signal.
func groupLeft(pgid int) bool {
	return !errors.Is(syscall.Kill(-pgid, 0), syscall.ESRCH)
}

// groupMembers returns the ID, the state and the command of each process of
// the group pgid, for a person to read.
func groupMembers(pgid int) string {
	ctx, cancel := context.WithTimeout(context.Background(), checkKillDelay)
	defer cancel()
	out, err := exec.CommandContext(ctx, "ps", "-A", "-o", "pgid=,pid=,stat=,args=").Output()
	if err != nil {
		return fmt.Sprintf("unknown (ps: %v)", err)
	}
	var members []string
	for line := range strings.Lines(string(out)) {
		if f := strings.Fields(line); len(f) > 3 && f[0] == strconv.Itoa(pgid) {
			members = append(members, fmt.Sprintf("pid %s (%s) %s", f[1], f[2], strings.Join(f[3:], " ")))
		}
	}
	return strings.Join(members, "; ")
}
