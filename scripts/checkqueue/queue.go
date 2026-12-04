package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const ticketPrefix = "ticket-"

// queue is the line of commands that wait for one place, kept in dir. Each
// command has a ticket file and holds a file lock on it while its process
// lives. Thus nothing locks the ticket of a process that is gone. The command
// of the first live ticket, in the order of the numbers, holds the place.
type queue struct{ dir string }

// entry is what a ticket says about its command. Started is zero while the
// command waits.
type entry struct {
	Worktree string    `json:"worktree"`
	Target   string    `json:"target"`
	Joined   time.Time `json:"joined"`
	Started  time.Time `json:"started,omitzero"`

	path string
}

// describe returns the state of e at the time now, as "running 3s" or
// "waiting 3s".
func (e entry) describe(now time.Time) string {
	if e.Started.IsZero() {
		return "waiting " + now.Sub(e.Joined).Round(time.Second).String()
	}
	return "running " + now.Sub(e.Started).Round(time.Second).String()
}

// ticket is the ticket of this process.
type ticket struct {
	file  *os.File
	entry entry
}

// locked runs fn while no other process reads or changes the queue.
func (q queue) locked(fn func() error) error {
	if err := os.MkdirAll(q.dir, 0o700); err != nil {
		return err
	}
	f, err := os.OpenFile(filepath.Join(q.dir, "lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		return fmt.Errorf("lock the queue: %w", err)
	}
	return fn()
}

// nextNumber returns the number of a new ticket and records the one after
// it. The number is also higher than that of each ticket in the folder,
// because the counter can be lost or empty. The caller holds the queue's lock.
func (q queue) nextNumber() (int, error) {
	counter := filepath.Join(q.dir, "next")
	data, err := os.ReadFile(counter)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return 0, err
	}
	n, _ := strconv.Atoi(strings.TrimSpace(string(data)))
	paths, err := q.tickets()
	if err != nil {
		return 0, err
	}
	if len(paths) > 0 {
		last, err := strconv.Atoi(strings.TrimPrefix(filepath.Base(paths[len(paths)-1]), ticketPrefix))
		if err != nil {
			return 0, fmt.Errorf("read the number of the ticket %s: %w", paths[len(paths)-1], err)
		}
		n = max(n, last+1)
	}
	return n, os.WriteFile(counter, []byte(strconv.Itoa(n+1)), 0o600)
}

// tickets returns the paths of the ticket files in the order of their numbers.
func (q queue) tickets() ([]string, error) {
	paths, err := filepath.Glob(filepath.Join(q.dir, ticketPrefix+"*"))
	slices.Sort(paths)
	return paths, err
}

// join puts a command at the end of the queue.
func (q queue) join(worktree, target string) (*ticket, error) {
	t := &ticket{entry: entry{Worktree: worktree, Target: target, Joined: time.Now()}}
	err := q.locked(func() error {
		n, err := q.nextNumber()
		if err != nil {
			return err
		}
		t.entry.path = filepath.Join(q.dir, fmt.Sprintf("%s%012d", ticketPrefix, n))
		if t.file, err = os.OpenFile(t.entry.path, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0o600); err != nil {
			return err
		}
		if err := syscall.Flock(int(t.file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
			return fmt.Errorf("lock the ticket: %w", err)
		}
		return t.write()
	})
	return t, err
}

// write replaces the content of the ticket file. The caller holds the queue's lock.
func (t *ticket) write() error {
	data, err := json.Marshal(t.entry)
	if err != nil {
		return err
	}
	if err := t.file.Truncate(0); err != nil {
		return err
	}
	_, err = t.file.WriteAt(data, 0)
	return err
}

// start records on the ticket that its command runs now.
func (q queue) start(t *ticket) error {
	return q.locked(func() error {
		t.entry.Started = time.Now()
		return t.write()
	})
}

// leave removes the ticket from the queue.
func (q queue) leave(t *ticket) error {
	return q.locked(func() error {
		defer t.file.Close()
		return os.Remove(t.entry.path)
	})
}

// entries returns the live tickets in the order in which they joined, and
// removes each ticket whose process is gone.
func (q queue) entries() ([]entry, error) {
	var live []entry
	err := q.locked(func() error {
		paths, err := q.tickets()
		if err != nil {
			return err
		}
		for _, path := range paths {
			e, alive, err := readTicket(path)
			if err != nil {
				return err
			}
			if alive {
				live = append(live, e)
			}
		}
		return nil
	})
	return live, err
}

func readTicket(path string) (e entry, alive bool, err error) {
	f, err := os.Open(path)
	if err != nil {
		return e, false, err
	}
	defer f.Close()
	err = syscall.Flock(int(f.Fd()), syscall.LOCK_SH|syscall.LOCK_NB)
	if err == nil {
		return e, false, os.Remove(path)
	}
	if !errors.Is(err, syscall.EWOULDBLOCK) {
		return e, false, fmt.Errorf("examine the ticket %s: %w", path, err)
	}
	if err := json.NewDecoder(f).Decode(&e); err != nil {
		return e, false, fmt.Errorf("read the ticket %s: %w", path, err)
	}
	e.path = path
	return e, true, nil
}
