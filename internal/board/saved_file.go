package board

import (
	"bytes"
	"encoding/gob"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/ditrytus/acs/internal/eventlog"
	"github.com/ditrytus/acs/internal/profile"
	"github.com/ditrytus/acs/internal/version"
)

// The files of a saved state in a project root.
const (
	// SavedStateFile holds the saved state: the fold of the log up to a byte.
	SavedStateFile = "BOARD.state"
	// SavedStateBadFile is the switch-off file: what [SavedStateFile] becomes
	// when `acs check` finds that it differs from the log. While this file
	// exists and the acs version that made it is the running one, no acs
	// command writes a saved state.
	SavedStateBadFile = "BOARD.state.bad"
	// savedStateTempPrefix starts the name of the file that a writer fills
	// before it renames the file to [SavedStateFile].
	savedStateTempPrefix = "BOARD.state.tmp-"
)

// savedStateIgnored lists what git must ignore for a saved state.
var savedStateIgnored = []string{SavedStateFile, SavedStateBadFile, savedStateTempPrefix + "*"}

// savedStateLag is the number of events that the saved state may be behind
// before a command writes a new one.
const savedStateLag = 256

// savedStateTempAge is how old a temporary file must be before `acs check`
// removes it: a younger file can belong to a writer that is still at work.
const savedStateTempAge = time.Minute

// savedStateEnv is the environment variable that lets a development build
// write a saved state to a fixture project when its value is "1". A test sets
// it.
const savedStateEnv = "ACS_FIXTURE_SAVED_STATE"

// savedHeaderRead is how many bytes of a saved state hold its header.
const savedHeaderRead = 4096

// writesSavedState reports whether this binary writes a saved state to p: a
// release build that was made from a clean working tree, or a development
// build on a fixture that [savedStateEnv] asks for.
func (p *Project) writesSavedState() bool {
	if version.Build == version.Release {
		return !strings.HasSuffix(version.Version, "-dirty")
	}
	return p.Config.Fixture && os.Getenv(savedStateEnv) == "1"
}

// savedStatePath returns the path of the file called name in the project root.
func (p *Project) savedStatePath(name string) string { return filepath.Join(p.Root, name) }

// readSavedHeader returns the header of the saved state at path, without a
// check of its checksum. ok is false for a missing file or one whose start is
// not a header.
func readSavedHeader(path string) (h SavedHeader, ok bool) {
	f, err := os.Open(path)
	if err != nil {
		return SavedHeader{}, false
	}
	defer f.Close()
	buf := make([]byte, savedHeaderRead)
	n, err := io.ReadFull(f, buf)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) {
		return SavedHeader{}, false
	}
	buf = buf[:n]
	if !bytes.HasPrefix(buf, savedMagic) {
		return SavedHeader{}, false
	}
	if err := gob.NewDecoder(bytes.NewReader(buf[len(savedMagic):])).Decode(&h); err != nil {
		return SavedHeader{}, false
	}
	return h, true
}

// switchedOff reports whether a switch-off file, [SavedStateBadFile], of the
// running acs version exists. With remove, it removes a switch-off file of
// another acs version. A switch-off file whose header cannot be read also
// switches the saved state off, until a human removes it.
func (p *Project) switchedOff(remove bool) bool {
	path := p.savedStatePath(SavedStateBadFile)
	if _, err := os.Stat(path); err != nil {
		return false
	}
	h, ok := readSavedHeader(path)
	if ok && h.Version != version.Version {
		if remove {
			_ = os.Remove(path)
		}
		return false
	}
	return true
}

// saveState writes s, the state of the log up to c, as the saved state of
// the project, when this binary writes one and the file is missing, is of
// another version, or is more than [savedStateLag] events behind; with force,
// whatever the age of the file. The caller has released the log's lock. A
// failure leaves the old file and is not reported: a saved state is a cache
// that a later command writes again.
func (p *Project) saveState(s *State, c eventlog.Cover, force bool) {
	if !p.writesSavedState() || p.switchedOff(true) {
		return
	}
	if h, ok := readSavedHeader(p.savedStatePath(SavedStateFile)); !force && ok && h.Version == version.Version && c.Count-h.Cover.Count <= savedStateLag {
		return
	}
	_ = p.writeSavedState(s, c)
}

// sameLegacy reports whether the saved state of h read the old events with the
// legacy map of the profile. A state that read them with another map is not
// the fold of the log.
func (p *Project) sameLegacy(h SavedHeader) bool { return maps.Equal(h.Legacy, p.Profile.Legacy) }

// A savedRead is what [Project.savedToStartFrom] found.
type savedRead struct {
	// state is the saved state, settled with the profile, for a read or a
	// transaction to start from; nil when there is none to use.
	state *State
	// cover is the part of the log that state covers.
	cover eventlog.Cover
	// unusable is true when a file exists that state is not made from, so the
	// caller writes a new file whatever the lag of the old one.
	unusable bool
}

// savedToStartFrom returns the saved state that a read or a transaction of p
// may start from. It returns none when p does not read the saved state
// ([Project.fromSaved]), when this build neither reads nor writes one, when a
// switch-off file of this version exists, or when the file is damaged, is of
// another version, or does not agree with the profile. The caller checks the
// conditions on the log, under the log's lock. See "The saved state" in
// docs/durability.md.
func (p *Project) savedToStartFrom() savedRead {
	if !p.fromSaved || !p.writesSavedState() || p.switchedOff(false) {
		return savedRead{}
	}
	data, err := os.ReadFile(p.savedStatePath(SavedStateFile))
	if err != nil {
		return savedRead{}
	}
	s, h, err := DecodeState(data, version.Version)
	if err != nil || !p.sameLegacy(h) || p.settleSaved(s) != nil {
		return savedRead{unusable: true}
	}
	return savedRead{state: s, cover: h.Cover}
}

// writeSavedState writes the file to a temporary file in the project root
// and renames it to [SavedStateFile]. Two writers at once each fill a file of
// their own, and the last rename wins.
func (p *Project) writeSavedState(s *State, c eventlog.Cover) error {
	data, err := EncodeState(s, SavedHeader{Version: version.Version, Cover: c, Legacy: p.Profile.Legacy})
	if err != nil {
		return err
	}
	if err := ensureIgnored(p.Root, savedStateIgnored...); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(p.Root, savedStateTempPrefix+"*")
	if err != nil {
		return err
	}
	_, err = tmp.Write(data)
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(tmp.Name(), p.savedStatePath(SavedStateFile))
	}
	if err != nil {
		_ = os.Remove(tmp.Name())
	}
	return err
}

// RemoveSavedState removes the saved state, as `acs repair` does. A project
// that a development build may not write to keeps it.
func (p *Project) RemoveSavedState() error {
	if p.checkLiveBoard() != nil {
		return nil
	}
	if err := os.Remove(p.savedStatePath(SavedStateFile)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// A SavedStateReport is what [Project.CheckSavedState] found.
type SavedStateReport struct {
	// Notes are facts for the human that are not errors, such as a file that
	// was damaged and removed.
	Notes []string
	// Err is the error of the check: the saved state differs from the log, or
	// a switch-off file exists. It is nil when the saved state is right or
	// absent.
	Err error
}

// CheckSavedState compares the saved state with the full read of the log.
//
// For a difference it renames the saved state to [SavedStateBadFile], records
// project.state-differed with the system as its actor, and returns the
// difference as the error of the report. While a switch-off file of the
// running acs version exists, the error says so.
//
// It also removes a switch-off file of another acs version, a saved state
// that is damaged or does not fit the log, and the temporary files that a
// crash left. A project that a development build may not write to keeps all
// its files, and the check only reads.
func (p *Project) CheckSavedState() (SavedStateReport, error) {
	var rep SavedStateReport
	writable := p.checkLiveBoard() == nil
	if writable {
		p.removeOldTempFiles()
	}
	if _, err := os.Stat(p.savedStatePath(SavedStateBadFile)); err == nil {
		if p.switchedOff(writable) {
			rep.Err = fmt.Errorf("the saved state is switched off: %s exists; find the cause in the event project.state-differed, then remove the file", SavedStateBadFile)
			return rep, nil
		}
	}
	data, err := os.ReadFile(p.savedStatePath(SavedStateFile))
	if errors.Is(err, fs.ErrNotExist) {
		return rep, nil
	}
	if err != nil {
		return rep, err
	}
	saved, h, err := DecodeState(data, version.Version)
	switch {
	case errors.Is(err, ErrSavedVersion):
		return rep, nil
	case err != nil:
		return p.dropSavedState(rep, writable, err.Error())
	case !p.sameLegacy(h):
		return rep, nil
	}
	events, err := p.Log.ReadAll()
	if err != nil {
		return rep, p.explain(err)
	}
	if h.Cover.Count > len(events) {
		return p.dropSavedState(rep, writable, "it covers more events than the log holds")
	}
	tail, _, ok, err := p.Log.ReadFrom(h.Cover)
	if err != nil {
		return rep, err
	}
	if !ok {
		return p.dropSavedState(rep, writable, "the log has no longer the line where it ends")
	}
	if n := len(events) - h.Cover.Count; len(tail) > n {
		tail = tail[:n]
	}
	restored, err := p.RestoreState(saved, tail)
	if err != nil {
		return rep, err
	}
	full, err := p.fold(events[:h.Cover.Count+len(tail)])
	if err != nil {
		return rep, err
	}
	diff := DiffStates(restored, full)
	if diff == nil {
		return rep, nil
	}
	rep.Err = fmt.Errorf("the saved state differs from the log: %w", diff)
	if !writable {
		return rep, nil
	}
	if err := p.switchOffSavedState(h.Cover.Count+len(tail), diff); err != nil {
		return rep, err
	}
	rep.Err = fmt.Errorf("%w; it is put aside as %s and no command writes a saved state while that file exists", rep.Err, SavedStateBadFile)
	return rep, nil
}

// errSavedStateGone is the error of [Project.switchOffSavedState] when another
// process removed or put aside the saved state first.
var errSavedStateGone = errors.New("the saved state is gone")

// switchOffSavedState puts the saved state aside as [SavedStateBadFile] and
// records project.state-differed for the difference diff, found at the event
// number event.
func (p *Project) switchOffSavedState(event int, diff error) error {
	if err := os.Rename(p.savedStatePath(SavedStateFile), p.savedStatePath(SavedStateBadFile)); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("%w: %w", errSavedStateGone, err)
		}
		return err
	}
	d := StateDiffered{Version: version.Version, Event: event}
	var sd *StateDifference
	if errors.As(diff, &sd) {
		d.Task, d.Field = sd.Task, sd.Field
	}
	return p.recordStateDiffered(d)
}

// dropSavedState removes a saved state that cannot be compared and says why.
func (p *Project) dropSavedState(rep SavedStateReport, writable bool, why string) (SavedStateReport, error) {
	if !writable {
		rep.Notes = append(rep.Notes, fmt.Sprintf("the saved state cannot be used: %s", why))
		return rep, nil
	}
	if err := os.Remove(p.savedStatePath(SavedStateFile)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return rep, err
	}
	rep.Notes = append(rep.Notes, fmt.Sprintf("removed the saved state, which cannot be used: %s", why))
	return rep, nil
}

// removeOldTempFiles removes the temporary files of a saved state that a
// crash left.
func (p *Project) removeOldTempFiles() {
	names, err := filepath.Glob(p.savedStatePath(savedStateTempPrefix + "*"))
	if err != nil {
		return
	}
	for _, name := range names {
		if info, err := os.Stat(name); err == nil && time.Since(info.ModTime()) > savedStateTempAge {
			_ = os.Remove(name)
		}
	}
}

// StateDiffered is the data of a project.state-differed event: `acs check`
// found that the saved state of Version differs from the log at Event, in
// the field Field of the task Task. Task is empty for a difference in the
// project.
type StateDiffered struct {
	Version string `json:"version"`
	Event   int    `json:"event"`
	Task    string `json:"task,omitempty"`
	Field   string `json:"field"`
}

// recordStateDiffered records a project.state-differed event. The event has no
// task, so each wait wakes for it unless the actor is the waiter. The system
// is the actor, so no waiter is.
func (p *Project) recordStateDiffered(d StateDiffered) error {
	_, err := p.transact(func(s *State) ([]eventlog.Event, error) {
		e, err := p.event(Actor{Name: profile.ActorSystem}, TypeProjectStateDiffered, "", d)
		return []eventlog.Event{e}, err
	})
	return p.explain(err)
}
