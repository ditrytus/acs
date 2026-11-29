package board

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// WaitDir is the directory, relative to [PromptDir], where a live `acs
// wait` process records itself: a [WaitRecord] file named after the
// session it runs for.
const WaitDir = "waits"

// A WaitRecord is the fact that one `acs wait` process runs for a session.
// [Project.RecordWait] writes it while the process runs and removes it when
// the process ends. [Project.LiveWait] and [Project.LiveWaitForAgent] read
// it back, and treat a record as absent once its process is gone or a
// different one now holds its pid: a wait can die without removing its own
// record — a crash, a kill, a machine that slept — and the pid it named can
// then be given to an unrelated process. Started is not when RecordWait
// wrote the record; it is what the OS reports as the pid's own start time,
// read the same way when the record is read back, so a reused pid is never
// mistaken for the process that wrote the record.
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
//
// RecordWait refuses when a's agent type already has a live wait recorded
// for a different session: two waits of one agent type at a time could
// both read and overwrite the same stored [WaitCursor], and the second
// writer's version would win, silently losing whatever the first was about
// to see. The refusal names the session that already holds it.
func (p *Project) RecordWait(a Actor) (func(), error) {
	if rec, live, err := p.LiveWaitRecordForAgent(a.Name); err != nil {
		return nil, err
	} else if live && rec.Session != a.Session {
		return nil, fmt.Errorf("a wait for agent type %q already runs, in session %s (pid %d); only one wait per agent type runs at a time", a.Name, rec.Session, rec.PID)
	}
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
	pid := os.Getpid()
	started, ok, err := p.processStartTime(pid)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, fmt.Errorf("could not read this process's own start time (pid %d)", pid)
	}
	rec := WaitRecord{
		Project: p.Config.Name,
		Agent:   a.Name,
		Session: a.Session,
		PID:     pid,
		Started: started,
	}
	data, err := json.Marshal(rec)
	if err != nil {
		return nil, err
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return nil, err
	}
	return func() { _ = os.Remove(path) }, nil
}

// LiveWait reports whether session has a live wait recorded: a
// [WaitRecord] whose process still runs, holding the same pid it was
// written with ([Project.waitRecordLive]). A missing record is absent. A
// record that exists but is not live is removed on the spot, silently.
func (p *Project) LiveWait(session string) (bool, error) {
	if session == "" {
		return false, nil
	}
	_, live, err := p.readWaitRecordLive(p.waitRecordPath(session))
	return live, err
}

// LiveWaitForAgent reports whether any session of agent type agent has a
// live wait recorded: [Project.needsYou] uses it to clear the "unwatched"
// line for that agent type once any of its sessions arms a wait again, not
// only the exact session that a Stop hook once refused.
func (p *Project) LiveWaitForAgent(agent string) (bool, error) {
	_, live, err := p.LiveWaitRecordForAgent(agent)
	return live, err
}

// LiveWaitRecordForAgent returns the first live [WaitRecord] it finds for
// agent type agent: a session of that type whose `acs wait` process still
// runs. ok is false, with no error, when no such record exists.
// [Project.RecordWait] uses it to refuse a second concurrent wait of the
// same agent type, naming the session that already holds one.
func (p *Project) LiveWaitRecordForAgent(agent string) (WaitRecord, bool, error) {
	dir := filepath.Join(p.Root, PromptDir, WaitDir)
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return WaitRecord{}, false, nil
	}
	if err != nil {
		return WaitRecord{}, false, err
	}
	for _, entry := range entries {
		if entry.IsDir() || strings.HasSuffix(entry.Name(), refusalSuffix) {
			continue
		}
		rec, live, err := p.readWaitRecordLive(filepath.Join(dir, entry.Name()))
		if err != nil {
			continue
		}
		if live && rec.Agent == agent {
			return rec, true, nil
		}
	}
	return WaitRecord{}, false, nil
}

// PruneWaitRecords finds every [WaitRecord] under [WaitDir] whose process
// is no longer the one that wrote it ([Project.waitRecordLive]), removes it
// unless [Project.KeepsStaleRecords], and returns the file names of the
// stale records, in directory order. [Project.LiveWait] and
// [Project.LiveWaitRecordForAgent] remove each stale record that they read,
// silently; `acs check` calls this instead, to sweep the whole directory in
// one pass and report what a killed `acs wait` left behind.
func (p *Project) PruneWaitRecords() ([]string, error) {
	dir := filepath.Join(p.Root, PromptDir, WaitDir)
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	keep := p.KeepsStaleRecords()
	var stale []string
	for _, entry := range entries {
		if entry.IsDir() || strings.HasSuffix(entry.Name(), refusalSuffix) {
			continue
		}
		path := filepath.Join(dir, entry.Name())
		rec, ok, err := readWaitRecord(path)
		if err != nil || !ok || p.waitRecordLive(rec) {
			continue
		}
		if !keep {
			_ = os.Remove(path)
		}
		stale = append(stale, entry.Name())
	}
	return stale, nil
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

// waitRecordLive reports whether rec's process is still the one that wrote
// it: alive, and, per the OS, holding the pid since the same start time
// RecordWait recorded. A bare "is the pid alive" check (a signal-0 kill)
// cannot tell that process apart from an unrelated one the OS later gave
// the same pid; comparing start times can. A record with no start time —
// one an older version of `acs wait` wrote — is always stale: there is
// nothing to compare it against.
func (p *Project) waitRecordLive(rec WaitRecord) bool {
	if rec.PID <= 0 || rec.Started.IsZero() {
		return false
	}
	started, ok, err := p.processStartTime(rec.PID)
	if err != nil || !ok {
		return false
	}
	return started.Equal(rec.Started)
}

// readWaitRecordLive reads the [WaitRecord] at path and reports whether it
// is live ([Project.waitRecordLive]). A record that exists but is not live
// is removed on the spot. A path that names no record is not live, with no
// error.
func (p *Project) readWaitRecordLive(path string) (rec WaitRecord, live bool, err error) {
	rec, ok, err := readWaitRecord(path)
	if err != nil || !ok {
		return WaitRecord{}, false, err
	}
	if p.waitRecordLive(rec) {
		return rec, true, nil
	}
	_ = os.Remove(path)
	return rec, false, nil
}

// processStartTime returns the time the OS recorded as when the process
// with pid started, so that a wait record's own Started can be compared
// against it. A test overrides the lookup through
// [Project.processStartTimeFunc]; the default, [osProcessStartTime], is
// implemented per OS (see process_start_darwin.go, process_start_linux.go).
// ok is false, with no error, once no such process exists.
func (p *Project) processStartTime(pid int) (time.Time, bool, error) {
	if p.processStartTimeFunc != nil {
		return p.processStartTimeFunc(pid)
	}
	return osProcessStartTime(pid)
}
