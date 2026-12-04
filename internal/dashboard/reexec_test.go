package dashboard

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

// TestChanged is the pure detection logic ACS-114's acceptance criteria
// names: [changed] decides, from two stats alone, whether a file changed —
// with no file, no clock and no watcher involved.
func TestChanged(t *testing.T) {
	base := executableStat{modTime: time.Unix(1000, 0), size: 42}
	tests := []struct {
		name string
		b    executableStat
		want bool
	}{
		{"identical", base, false},
		{"different size", executableStat{modTime: base.modTime, size: 43}, true},
		{"different modTime", executableStat{modTime: time.Unix(1001, 0), size: base.size}, true},
		{"both different", executableStat{modTime: time.Unix(1001, 0), size: 43}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := changed(base, tt.b); got != tt.want {
				t.Errorf("changed(%+v, %+v) = %v, want %v", base, tt.b, got, tt.want)
			}
			if got := changed(tt.b, base); got != tt.want {
				t.Errorf("changed is not symmetric for %+v and %+v", base, tt.b)
			}
		})
	}
}

// rewrite writes data to path and gives the file a fresh, distinct
// modification time, so a test does not depend on the filesystem's own
// mtime resolution to see a change.
func rewrite(t *testing.T, path string, data string, at time.Time) {
	t.Helper()
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, at, at); err != nil {
		t.Fatal(err)
	}
}

// The intervals of a driven watcher. No test waits for them: they only
// name which wait the watcher is in.
const (
	testPoll   = time.Second
	testSettle = time.Minute
)

// pendingWait is one wait that a driven watcher is blocked in.
type pendingWait struct {
	d    time.Duration
	fire chan time.Time
}

// drivenWatcher is a running [reexecWatcher] whose waits end only when the
// test releases them. A watcher that asks for its next wait has done all the
// work of the wait before, so the test can then examine calls.
type drivenWatcher struct {
	path    string
	waits   chan pendingWait
	calls   chan string
	pending pendingWait
}

// driveWatcher starts a watcher on a new file whose exec returns execErr,
// and returns when the watcher is in its first poll wait.
func driveWatcher(t *testing.T, execErr error) *drivenWatcher {
	t.Helper()
	d := &drivenWatcher{
		path:  filepath.Join(t.TempDir(), "acs"),
		waits: make(chan pendingWait),
		calls: make(chan string, 8),
	}
	rewrite(t, d.path, "v1", time.Unix(1000, 0))
	started, err := statExecutable(d.path)
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	w := &reexecWatcher{
		path:   d.path,
		exec:   func(path string) error { d.calls <- path; return execErr },
		poll:   testPoll,
		settle: testSettle,
		after: func(dur time.Duration) <-chan time.Time {
			fire := make(chan time.Time, 1)
			select {
			case d.waits <- pendingWait{dur, fire}:
			case <-ctx.Done():
			}
			return fire
		},
	}
	go w.run(ctx, started)
	d.pending = <-d.waits
	d.wantWait(t, testPoll)
	return d
}

// release ends the current wait and returns when the watcher is in the next.
func (d *drivenWatcher) release() {
	d.pending.fire <- time.Time{}
	d.pending = <-d.waits
}

// wantWait fails the test if the watcher is not in a wait of dur.
func (d *drivenWatcher) wantWait(t *testing.T, dur time.Duration) {
	t.Helper()
	if d.pending.d != dur {
		t.Fatalf("the watcher waits %v, want %v", d.pending.d, dur)
	}
}

// wantNoExec fails the test if there is an exec call that no test examined.
func (d *drivenWatcher) wantNoExec(t *testing.T, when string) {
	t.Helper()
	if n := len(d.calls); n != 0 {
		t.Fatalf("exec was called %d times (%q) %s", n, <-d.calls, when)
	}
}

// wantOneExec fails the test unless exec was called once, with the path.
func (d *drivenWatcher) wantOneExec(t *testing.T, when string) {
	t.Helper()
	if n := len(d.calls); n != 1 {
		t.Fatalf("exec was called %d times %s, want 1", n, when)
	}
	if got := <-d.calls; got != d.path {
		t.Errorf("exec called with %q, want %q", got, d.path)
	}
}

// TestWatchExecutableRestartsAfterTheFileGoesStable checks the happy path:
// a changed file, left alone, is exec'd once it has gone settle without
// changing again.
func TestWatchExecutableRestartsAfterTheFileGoesStable(t *testing.T) {
	d := driveWatcher(t, nil)

	rewrite(t, d.path, "v2", time.Unix(2000, 0))
	d.release()
	d.wantNoExec(t, "before the settle wait")
	d.wantWait(t, testSettle)

	d.release()
	d.wantOneExec(t, "after the file changed and settled")
	d.wantWait(t, testPoll)
}

// TestWatchExecutableWaitsForTheFileToStopChanging checks the stability
// wait: a file rewritten in each settle window must not be exec'd while that
// keeps up — an install still writing the binary — only once it finally goes
// quiet.
func TestWatchExecutableWaitsForTheFileToStopChanging(t *testing.T) {
	d := driveWatcher(t, nil)

	rewrite(t, d.path, "v2", time.Unix(2000, 0))
	d.release()
	for n := range 10 {
		d.wantNoExec(t, "while the file was still changing")
		d.wantWait(t, testSettle)
		rewrite(t, d.path, "still writing", time.Unix(2001+int64(n), 0))
		d.release()
	}
	d.wantNoExec(t, "while the file was still changing")
	d.wantWait(t, testSettle)

	d.release()
	d.wantOneExec(t, "once the file stopped changing")
	d.wantWait(t, testPoll)
}

// TestWatchExecutableRetriesOnlyAfterTheNextChange checks the failure
// rule: a failed exec leaves the process running and is not retried until
// the file changes again, not on every following poll.
func TestWatchExecutableRetriesOnlyAfterTheNextChange(t *testing.T) {
	d := driveWatcher(t, errFailingExec)

	rewrite(t, d.path, "v2", time.Unix(2000, 0))
	d.release()
	d.release()
	d.wantOneExec(t, "for the first change")

	for range 10 {
		d.wantWait(t, testPoll)
		d.release()
		d.wantNoExec(t, "with no further change to the file")
	}

	rewrite(t, d.path, "v3", time.Unix(3000, 0))
	d.release()
	d.wantWait(t, testSettle)
	d.release()
	d.wantOneExec(t, "after the file changed again")
}

// TestWatchExecutableWaitFiresWithNoTimerSet checks the production timer: a
// watcher with no after field ends its waits on its own.
func TestWatchExecutableWaitFiresWithNoTimerSet(t *testing.T) {
	w := &reexecWatcher{}
	<-w.wait(time.Millisecond)
}

// errFailingExec stands in for whatever [syscall.Exec] itself could
// return: a permission error, a missing file. Its message plays no part in
// the retry rule the test above checks.
var errFailingExec = errors.New("exec: simulated failure")

func TestWatchExecutableSettlesAgainWhenTheFileChangedWhileItWaited(t *testing.T) {
	d := &drivenWatcher{path: filepath.Join(t.TempDir(), "acs"), calls: make(chan string, 8)}
	rewrite(t, d.path, "v1", time.Unix(1000, 0))
	started, err := statExecutable(d.path)
	if err != nil {
		t.Fatal(err)
	}
	rewrite(t, d.path, "v2", time.Unix(2000, 0))
	ctx, cancel := context.WithCancel(t.Context())
	var waits []time.Duration
	holds, released := 0, 0
	w := &reexecWatcher{
		path:   d.path,
		exec:   func(path string) error { d.calls <- path; cancel(); return nil },
		poll:   testPoll,
		settle: testSettle,
		after: func(dur time.Duration) <-chan time.Time {
			fire := make(chan time.Time, 1)
			if ctx.Err() == nil {
				waits = append(waits, dur)
				fire <- time.Time{}
			}
			return fire
		},
		hold: func(context.Context) (func(), bool, bool) {
			holds++
			if holds == 1 {
				rewrite(t, d.path, "v3, still written", time.Unix(3000, 0))
			}
			return func() { released++ }, holds == 1, true
		},
	}

	w.run(ctx, started)

	d.wantOneExec(t, "after the second settle")
	if want := []time.Duration{testPoll, testSettle, testSettle, testSettle}; !slices.Equal(waits, want) {
		t.Errorf("waits = %v, want %v", waits, want)
	}
	if holds != 2 || released != 1 {
		t.Errorf("holds = %d, released = %d, want 2 and 1", holds, released)
	}
}
