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
// command has a ticket file and holds a file lock on it for as long as it
// lives, so the ticket of a process that is gone is one that nothing locks.
// The first live ticket in the order of the numbers is the holder.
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

// place is the ticket of this process.
type place struct {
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

// join puts a command at the end of the queue.
func (q queue) join(worktree, target string) (*place, error) {
	p := &place{entry: entry{Worktree: worktree, Target: target, Joined: time.Now()}}
	err := q.locked(func() error {
		counter := filepath.Join(q.dir, "next")
		data, err := os.ReadFile(counter)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		n, _ := strconv.Atoi(strings.TrimSpace(string(data)))
		if err := os.WriteFile(counter, []byte(strconv.Itoa(n+1)), 0o600); err != nil {
			return err
		}
		p.entry.path = filepath.Join(q.dir, fmt.Sprintf("%s%012d", ticketPrefix, n))
		if p.file, err = os.OpenFile(p.entry.path, os.O_CREATE|os.O_TRUNC|os.O_RDWR, 0o600); err != nil {
			return err
		}
		if err := syscall.Flock(int(p.file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
			return fmt.Errorf("lock the ticket: %w", err)
		}
		return p.write()
	})
	return p, err
}

// write replaces the content of the ticket. The caller holds the queue's lock.
func (p *place) write() error {
	data, err := json.Marshal(p.entry)
	if err != nil {
		return err
	}
	if err := p.file.Truncate(0); err != nil {
		return err
	}
	_, err = p.file.WriteAt(data, 0)
	return err
}

// start records on the ticket that its command runs now.
func (q queue) start(p *place) error {
	return q.locked(func() error {
		p.entry.Started = time.Now()
		return p.write()
	})
}

// leave removes the ticket from the queue.
func (q queue) leave(p *place) error {
	return q.locked(func() error {
		defer p.file.Close()
		return os.Remove(p.entry.path)
	})
}

// entries returns the live tickets in the order in which they joined, and
// removes each ticket whose process is gone.
func (q queue) entries() ([]entry, error) {
	var live []entry
	err := q.locked(func() error {
		paths, err := filepath.Glob(filepath.Join(q.dir, ticketPrefix+"*"))
		if err != nil {
			return err
		}
		slices.Sort(paths)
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
