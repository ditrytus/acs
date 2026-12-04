package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

type buffer struct {
	mu   sync.Mutex
	data bytes.Buffer
}

func (b *buffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.data.Write(p)
}

func (b *buffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.data.String()
}

type run struct {
	messages buffer
	signals  chan os.Signal
	done     chan int
}

// start runs command in the queue in dir, with the changes that set makes.
func start(t *testing.T, dir, worktree string, command []string, set ...func(*runner)) *run {
	t.Helper()
	r := &run{signals: make(chan os.Signal, 1), done: make(chan int, 1)}
	q := runner{queue: queue{dir: dir}, poll: 5 * time.Millisecond, every: 50 * time.Millisecond, messages: &r.messages, signals: r.signals}
	for _, change := range set {
		change(&q)
	}
	go func() {
		code, err := q.run(worktree, "check", command)
		if err != nil {
			t.Error(err)
		}
		r.done <- code
	}()
	return r
}

// until is a command that ends when the file at path exists.
func until(path string) []string {
	return []string{"sh", "-c", `while [ ! -e "$0" ]; do sleep 0.01; done`, path}
}

func release(t *testing.T, path string) {
	t.Helper()
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
}

func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for deadline := time.Now().Add(10 * time.Second); !ok(); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("not in 10 seconds: %s", what)
		}
	}
}

func queued(t *testing.T, dir string, n int) []entry {
	t.Helper()
	var entries []entry
	eventually(t, strconv.Itoa(n)+" in the queue", func() bool {
		var err error
		if entries, err = (queue{dir: dir}).entries(); err != nil {
			t.Fatal(err)
		}
		return len(entries) == n
	})
	return entries
}

func TestAWaiterSaysAgainWhoIsAhead(t *testing.T) {
	t.Parallel()
	dir, end := t.TempDir(), filepath.Join(t.TempDir(), "end")
	holder := start(t, dir, "/one", until(end))
	queued(t, dir, 1)
	waiter := start(t, dir, "/two", []string{"true"})
	eventually(t, "two lines of the wait", func() bool {
		return strings.Count(waiter.messages.String(), "make check waits, 1 check ahead: /one (make check, running ") >= 2
	})
	release(t, end)
	if code := <-waiter.done; code != 0 {
		t.Errorf("exit code %d, want 0", code)
	}
	if got := waiter.messages.String(); !strings.Contains(got, "make check runs now, after a wait of ") {
		t.Errorf("messages = %q, want the length of the wait", got)
	}
	<-holder.done
	if got := holder.messages.String(); got != "" {
		t.Errorf("a command that did not wait said %q", got)
	}
	queued(t, dir, 0)
}

func TestAnInterruptedWaiterLeavesTheQueue(t *testing.T) {
	t.Parallel()
	dir, end := t.TempDir(), filepath.Join(t.TempDir(), "end")
	marker := filepath.Join(t.TempDir(), "ran")
	holder := start(t, dir, "/one", until(end))
	queued(t, dir, 1)
	waiter := start(t, dir, "/two", []string{"touch", marker})
	queued(t, dir, 2)
	waiter.signals <- syscall.SIGINT
	if code := <-waiter.done; code != 130 {
		t.Errorf("exit code %d, want 130", code)
	}
	if left := queued(t, dir, 1); left[0].Worktree != "/one" {
		t.Errorf("the queue holds %s, want /one", left[0].Worktree)
	}
	release(t, end)
	<-holder.done
	if _, err := os.Stat(marker); err == nil {
		t.Error("the interrupted command ran")
	}
}

func TestTheTicketOfAProcessThatIsGoneHasNoPlace(t *testing.T) {
	t.Parallel()
	q := queue{dir: t.TempDir()}
	gone, err := q.join("/gone", "check")
	if err != nil {
		t.Fatal(err)
	}
	// The system releases the lock of a process that is gone, as Close does.
	if err := gone.file.Close(); err != nil {
		t.Fatal(err)
	}
	next := start(t, q.dir, "/two", []string{"true"})
	if code := <-next.done; code != 0 {
		t.Errorf("exit code %d, want 0", code)
	}
}

func TestARunInsideTheHolderDoesNotQueue(t *testing.T) {
	t.Parallel()
	q := queue{dir: t.TempDir()}
	holder, err := q.join("/one", "check")
	if err != nil {
		t.Fatal(err)
	}
	inside := start(t, q.dir, "/one", []string{"true"}, func(r *runner) { r.held = holder.entry.path })
	if code := <-inside.done; code != 0 {
		t.Errorf("exit code %d, want 0", code)
	}

	// A name that is not the holder's ticket gives no way around the queue.
	outside := start(t, q.dir, "/two", []string{"true"}, func(r *runner) { r.held = filepath.Join(q.dir, "ticket-999") })
	queued(t, q.dir, 2)
	if err := q.leave(holder); err != nil {
		t.Fatal(err)
	}
	<-outside.done
}

func TestTheWaitIsAddedToTheWaitFile(t *testing.T) {
	t.Parallel()
	dir, end := t.TempDir(), filepath.Join(t.TempDir(), "end")
	waitFile := filepath.Join(t.TempDir(), "wait")
	if err := os.WriteFile(waitFile, []byte("100\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	holder := start(t, dir, "/one", until(end))
	queued(t, dir, 1)
	waiter := start(t, dir, "/two", []string{"true"}, func(r *runner) { r.waitFile = waitFile })
	reported := func() float64 {
		data, err := os.ReadFile(waitFile)
		if err != nil {
			t.Fatal(err)
		}
		n, err := strconv.ParseFloat(strings.TrimSpace(string(data)), 64)
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	eventually(t, "the wait is reported while it lasts", func() bool { return reported() >= 100.2 })
	release(t, end)
	<-waiter.done
	<-holder.done
	if got := reported(); got < 100.2 || got > 130 {
		t.Errorf("the wait file holds %v, want 100 plus the wait", got)
	}
}

func TestTheExitCodeOfTheCommandIsTheExitCode(t *testing.T) {
	t.Parallel()
	r := start(t, t.TempDir(), "/one", []string{"sh", "-c", "exit 3"})
	if code := <-r.done; code != 3 {
		t.Errorf("exit code %d, want 3", code)
	}
}

func TestThreeWaitersRunInTheOrderInWhichTheyJoined(t *testing.T) {
	t.Parallel()
	dir, end := t.TempDir(), filepath.Join(t.TempDir(), "end")
	order := filepath.Join(t.TempDir(), "order")
	holder := start(t, dir, "/holder", until(end))
	queued(t, dir, 1)
	var waiters []*run
	for i, name := range []string{"one", "two", "three"} {
		waiters = append(waiters, start(t, dir, "/"+name, []string{"sh", "-c", `echo "$0" >>"$1"`, name, order}))
		queued(t, dir, i+2)
	}
	release(t, end)
	<-holder.done
	for _, w := range waiters {
		<-w.done
	}
	data, err := os.ReadFile(order)
	if err != nil {
		t.Fatal(err)
	}
	if got := string(data); got != "one\ntwo\nthree\n" {
		t.Errorf("order = %q, want one, two, three", got)
	}
}

func TestALostCounterGivesNoNewcomerAPlaceAheadOfTheHolder(t *testing.T) {
	t.Parallel()
	for name, lose := range map[string]func(string) error{
		"empty": func(path string) error { return os.WriteFile(path, nil, 0o600) },
		"gone":  os.Remove,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			q := queue{dir: t.TempDir()}
			holder, err := q.join("/one", "check")
			if err != nil {
				t.Fatal(err)
			}
			if err := lose(filepath.Join(q.dir, "next")); err != nil {
				t.Fatal(err)
			}
			second, err := q.join("/two", "check")
			if err != nil {
				t.Fatal(err)
			}
			if entries := queued(t, q.dir, 2); entries[0].path != holder.entry.path || entries[1].path != second.entry.path {
				t.Errorf("the first of the queue is %s, want the holder /one", entries[0].Worktree)
			}
		})
	}
}
