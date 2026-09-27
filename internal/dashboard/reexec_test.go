package dashboard

import (
	"errors"
	"os"
	"path/filepath"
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

// TestWatchExecutableRestartsAfterTheFileGoesStable checks the happy path:
// a changed file, left alone, is exec'd once it has gone settle without
// changing again.
func TestWatchExecutableRestartsAfterTheFileGoesStable(t *testing.T) {
	path := filepath.Join(t.TempDir(), "acs")
	rewrite(t, path, "v1", time.Now())
	started, err := statExecutable(path)
	if err != nil {
		t.Fatal(err)
	}
	calls := make(chan string, 8)
	w := &reexecWatcher{
		path:   path,
		exec:   func(path string) error { calls <- path; return nil },
		poll:   5 * time.Millisecond,
		settle: 20 * time.Millisecond,
	}
	ctx := t.Context()
	go w.run(ctx, started)

	time.Sleep(10 * time.Millisecond)
	rewrite(t, path, "v2", time.Now().Add(time.Second))

	select {
	case got := <-calls:
		if got != path {
			t.Errorf("exec called with %q, want %q", got, path)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("exec was never called after the file changed and settled")
	}
}

// TestWatchExecutableWaitsForTheFileToStopChanging checks the stability
// wait: a file rewritten far more often than the settle window must not be
// exec'd while that keeps up — an install still writing the binary — only
// once it finally goes quiet.
func TestWatchExecutableWaitsForTheFileToStopChanging(t *testing.T) {
	path := filepath.Join(t.TempDir(), "acs")
	rewrite(t, path, "v1", time.Now())
	started, err := statExecutable(path)
	if err != nil {
		t.Fatal(err)
	}
	calls := make(chan string, 8)
	w := &reexecWatcher{
		path:   path,
		exec:   func(path string) error { calls <- path; return nil },
		poll:   5 * time.Millisecond,
		settle: 40 * time.Millisecond,
	}
	ctx := t.Context()
	go w.run(ctx, started)

	base := time.Now()
	deadline := base.Add(150 * time.Millisecond)
	for n := 1; time.Now().Before(deadline); n++ {
		select {
		case got := <-calls:
			t.Fatalf("exec called with %q while the file was still changing", got)
		case <-time.After(10 * time.Millisecond):
		}
		rewrite(t, path, "still writing", base.Add(time.Duration(n)*time.Second))
	}

	select {
	case got := <-calls:
		if got != path {
			t.Errorf("exec called with %q, want %q", got, path)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("exec was never called once the file stopped changing")
	}
}

// TestWatchExecutableRetriesOnlyAfterTheNextChange checks the failure
// rule: a failed exec leaves the process running and is not retried until
// the file changes again, not on every following poll.
func TestWatchExecutableRetriesOnlyAfterTheNextChange(t *testing.T) {
	path := filepath.Join(t.TempDir(), "acs")
	rewrite(t, path, "v1", time.Now())
	started, err := statExecutable(path)
	if err != nil {
		t.Fatal(err)
	}
	calls := make(chan string, 8)
	w := &reexecWatcher{
		path:   path,
		exec:   func(path string) error { calls <- path; return errFailingExec },
		poll:   5 * time.Millisecond,
		settle: 10 * time.Millisecond,
	}
	ctx := t.Context()
	go w.run(ctx, started)

	rewrite(t, path, "v2", time.Now().Add(time.Second))
	select {
	case <-calls:
	case <-time.After(2 * time.Second):
		t.Fatal("exec was never called for the first change")
	}

	select {
	case got := <-calls:
		t.Fatalf("exec was called again (%q) with no further change to the file", got)
	case <-time.After(100 * time.Millisecond):
	}

	rewrite(t, path, "v3", time.Now().Add(2*time.Second))
	select {
	case <-calls:
	case <-time.After(2 * time.Second):
		t.Fatal("exec was never retried after the file changed again")
	}
}

// errFailingExec stands in for whatever [syscall.Exec] itself could
// return: a permission error, a missing file. Its message plays no part in
// the retry rule the test above checks.
var errFailingExec = errors.New("exec: simulated failure")
