// Package reexec restarts a long-running command in place when the binary it
// started from is installed again.
package reexec

import (
	"context"
	"log"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

// reexecPollInterval is how often [Watch] compares the running
// binary's file against the one it last saw.
const reexecPollInterval = 10 * time.Second

// reexecStabilityWait is how long the executable's file must go unchanged
// before [Watch] treats an install as finished and restarts.
const reexecStabilityWait = 2 * time.Second

// executableStat is a file's size and modification time: cheap enough to
// poll every tick, and precise enough to tell a freshly installed binary
// from the one a dashboard started with.
type executableStat struct {
	modTime time.Time
	size    int64
}

// statExecutable reads path's size and modification time.
func statExecutable(path string) (executableStat, error) {
	fi, err := os.Stat(path)
	if err != nil {
		return executableStat{}, err
	}
	return executableStat{modTime: fi.ModTime(), size: fi.Size()}, nil
}

// changed reports whether b differs from a in size or modification time.
// [Watch] uses this one rule twice: to detect that the binary on
// disk changed since the last stat it took, and, given two stats taken
// [reexecStabilityWait] apart, to tell whether the file has stopped
// changing.
func changed(a, b executableStat) bool {
	return a.size != b.size || !a.modTime.Equal(b.modTime)
}

// reexecWatcher restarts the process it runs in when the binary it started
// from changes on disk (d37: a running dashboard otherwise keeps the
// binary it started with until a human restarts it by hand). A test sets
// its exec, poll, settle and after fields, so it never calls the real
// [syscall.Exec] and never waits the production intervals.
type reexecWatcher struct {
	// command names the process in its log lines.
	command string
	path    string
	exec    func(path string) error
	poll    time.Duration
	settle  time.Duration
	// after is the timer of both the poll and the settle wait. A test sets
	// it to control when each wait ends. A nil value means [time.After].
	after func(time.Duration) <-chan time.Time
	// hold is called before each exec, and returns when the process can be
	// replaced (see the hold of [Watch]). A nil value holds nothing. Its
	// results are:
	//   - release takes the hold back.
	//   - waited reports whether the hold took time.
	//   - ok is false when the watch must end with no exec.
	hold func(ctx context.Context) (release func(), waited, ok bool)
}

// A Hold returns when the process can be replaced. release takes the hold
// back. waited reports whether the hold took time, and ok is false when the
// watch must end with no restart.
type Hold func(ctx context.Context) (release func(), waited, ok bool)

// Watch resolves the binary this process started from ([os.Executable],
// resolved through symlinks) and watches it until ctx is canceled. On a
// change, once the file has gone [reexecStabilityWait] without changing again —
// an install still writing it — it waits for hold, logs one line that names
// command and replaces the process in place with [syscall.Exec], with the same
// arguments and environment. A nil hold holds nothing.
//
// A failure to exec is logged and leaves the process running: it is not tried
// again until the file changes again, so a persistent failure logs once per
// install, not once per poll.
func Watch(ctx context.Context, command string, hold Hold) {
	path, err := os.Executable()
	if err != nil {
		log.Printf("%s: warning: could not watch the installed binary: %v", command, err)
		return
	}
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		path = resolved
	}
	started, err := statExecutable(path)
	if err != nil {
		log.Printf("%s: warning: could not watch the installed binary: %v", command, err)
		return
	}
	w := &reexecWatcher{command: command, path: path, exec: execInPlace, poll: reexecPollInterval, settle: reexecStabilityWait, hold: hold}
	w.run(ctx, started)
}

// run polls w.path every w.poll, starting from the stat started, until ctx
// is canceled, w.hold ends the watch, or an exec succeeds — which never returns in production; a
// test's fake exec does, so the loop can go on to prove a retry rule.
func (w *reexecWatcher) run(ctx context.Context, started executableStat) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-w.wait(w.poll):
		}
		cur, err := statExecutable(w.path)
		if err != nil || !changed(started, cur) {
			continue
		}
		stable, release, ok := w.waitReady(ctx, cur)
		if !ok {
			return
		}
		started = stable
		log.Printf("%s: restarting: the installed binary changed (%s)", w.command, w.path)
		if err := w.exec(w.path); err != nil {
			log.Printf("%s: warning: could not restart: %v", w.command, err)
			release()
		}
	}
}

// waitReady blocks until the file of w is stable and w.hold lets the process
// be replaced. An install can start while the hold waits, so a file that
// changed in that time must become stable again. release takes the hold back.
func (w *reexecWatcher) waitReady(ctx context.Context, last executableStat) (stable executableStat, release func(), ok bool) {
	for {
		stable, ok = w.waitStable(ctx, last)
		if !ok {
			return stable, nil, false
		}
		if w.hold == nil {
			return stable, func() {}, true
		}
		release, waited, ok := w.hold(ctx)
		if !ok {
			return stable, nil, false
		}
		if !waited {
			return stable, release, true
		}
		cur, err := statExecutable(w.path)
		if err == nil && !changed(stable, cur) {
			return stable, release, true
		}
		release()
		last = stable
	}
}

// wait returns the channel that fires when a wait of d ends.
func (w *reexecWatcher) wait(d time.Duration) <-chan time.Time {
	if w.after != nil {
		return w.after(d)
	}
	return time.After(d)
}

// waitStable blocks until two stats of w.path taken w.settle apart agree,
// or ctx is canceled, and reports which happened first.
func (w *reexecWatcher) waitStable(ctx context.Context, last executableStat) (stable executableStat, ok bool) {
	for {
		select {
		case <-ctx.Done():
			return last, false
		case <-w.wait(w.settle):
		}
		cur, err := statExecutable(w.path)
		if err != nil {
			continue
		}
		if !changed(last, cur) {
			return cur, true
		}
		last = cur
	}
}

// execInPlace replaces the running process with the binary at path, using
// the process's own argument list and environment, so the new process
// keeps the same flags and rebinds the same port.
func execInPlace(path string) error {
	return syscall.Exec(path, os.Args, os.Environ())
}
