package board

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

// WaitDir is the directory, relative to [PromptDir], where a live `acs
// wait` process records itself: a [WaitRecord] file named after the
// session it runs for.
const WaitDir = "waits"

// A WaitRecord is the fact that one `acs wait` process runs for a session.
// [Project.RecordWait] writes it while the process runs and removes it when
// the process ends. [Project.LiveWait] and [Project.LiveWaitForAgent] read
// it back, and treat a record whose process no longer exists as absent: a
// wait can die without removing its own record — a crash, a kill, a machine
// that slept.
type WaitRecord struct {
	Project string    `json:"project"`
	Agent   string    `json:"agent"`
	Session string    `json:"session"`
	PID     int       `json:"pid"`
	Started time.Time `json:"started"`
}

// waitRecordPath returns the file that records a live wait for session.
func (p *Project) waitRecordPath(session string) string {
	return filepath.Join(p.Root, PromptDir, WaitDir, session+".json")
}

// RecordWait writes a [WaitRecord] naming the running process for a's
// session, and returns a function that removes it. `acs wait` calls it
// before it starts waiting, and defers the returned function so the record
// does not outlive the process. a.Session empty — `acs wait` runs outside
// any harness session — records nothing, and the returned function does
// nothing: there is no session for a Stop hook to ever check against.
func (p *Project) RecordWait(a Actor) (func(), error) {
	if a.Session == "" {
		return func() {}, nil
	}
	path := p.waitRecordPath(a.Session)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	if err := ensureIgnored(p.Root, PromptDir); err != nil {
		return nil, err
	}
	rec := WaitRecord{
		Project: p.Config.Name,
		Agent:   a.Name,
		Session: a.Session,
		PID:     os.Getpid(),
		Started: time.Now().UTC(),
	}
	data, err := json.Marshal(rec)
	if err != nil {
		return nil, err
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return nil, err
	}
	return func() { os.Remove(path) }, nil
}

// LiveWait reports whether session has a live wait recorded: a
// [WaitRecord] whose process still runs. A missing record, or one whose
// process is gone, is absent.
func (p *Project) LiveWait(session string) (bool, error) {
	if session == "" {
		return false, nil
	}
	rec, ok, err := readWaitRecord(p.waitRecordPath(session))
	if err != nil || !ok {
		return false, err
	}
	return processAlive(rec.PID), nil
}

// LiveWaitForAgent reports whether any session of agent type agent has a
// live wait recorded: [Project.needsYou] uses it to clear the "unwatched"
// line for that agent type once any of its sessions arms a wait again, not
// only the exact session that a Stop hook once refused.
func (p *Project) LiveWaitForAgent(agent string) (bool, error) {
	dir := filepath.Join(p.Root, PromptDir, WaitDir)
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		rec, ok, err := readWaitRecord(filepath.Join(dir, entry.Name()))
		if err != nil || !ok {
			continue
		}
		if rec.Agent == agent && processAlive(rec.PID) {
			return true, nil
		}
	}
	return false, nil
}

// readWaitRecord reads and decodes the [WaitRecord] at path. ok is false,
// with no error, if there is no file there.
func readWaitRecord(path string) (rec WaitRecord, ok bool, err error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return WaitRecord{}, false, nil
	}
	if err != nil {
		return WaitRecord{}, false, err
	}
	if err := json.Unmarshal(data, &rec); err != nil {
		return WaitRecord{}, false, err
	}
	return rec, true, nil
}

// processAlive reports whether a process with pid still runs. Signal 0 is
// delivered to nobody: the kernel only checks that the process exists and
// is reachable.
func processAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	return syscall.Kill(pid, 0) == nil
}
