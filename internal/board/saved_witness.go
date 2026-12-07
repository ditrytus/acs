package board

import (
	"errors"
	"os"
	"time"

	"github.com/ditrytus/acs/internal/version"
)

// savedWitnessEvery is how often a long-lived process compares the saved state
// with the state that it holds.
const savedWitnessEvery = time.Minute

// savedWitnessEnv sets the time between two compares, as a duration, in a
// fixture project that a development build writes to. A test sets it.
const savedWitnessEnv = "ACS_FIXTURE_WITNESS_EVERY"

// A SavedStateWitness is the compare of a long-lived process, such as `acs wait`
// or the dashboard. The process folded the log from its first event, so it does
// not depend on the saved state: a difference between the two is a defect in
// acs. The zero value is ready, and it is not safe for concurrent use.
type SavedStateWitness struct {
	next time.Time
}

// savedWitnessEvery returns the time between two compares in p.
func (p *Project) savedWitnessEvery() time.Duration {
	if p.Config.Fixture && version.Build != version.Release {
		if d, err := time.ParseDuration(os.Getenv(savedWitnessEnv)); err == nil && d > 0 {
			return d
		}
	}
	return savedWitnessEvery
}

// SavedStateSwitchedOff reports whether [SavedStateBadFile] exists in p and the
// running acs version made it. It removes nothing: a file of another version
// is removed by the commands that write a saved state and by `acs check`.
func (p *Project) SavedStateSwitchedOff() bool { return p.switchedOff(false) }

// Check compares the saved state of p with s, the state that the caller holds
// for the events of the log from the first, if the last compare was at least a
// minute before now. It brings the saved state to the event that s ends at with
// the events that s holds, and reads no event from the log.
//
// A difference does what `acs check` does: the file is put aside as
// [SavedStateBadFile] and project.state-differed is recorded, and differed is
// true. Check leaves a saved state that is ahead of s for the next compare, one
// of another version, one that does not decode, a state that holds no raw
// events (it would need a read of the log), and any file while a switch-off
// file exists. It reads only, as the check does, in a project that a
// development build may not write to.
func (w *SavedStateWitness) Check(p *Project, s *State, now time.Time) (differed bool, err error) {
	if now.Before(w.next) {
		return false, nil
	}
	w.next = now.Add(p.savedWitnessEvery())
	if p.checkLiveBoard() != nil || p.switchedOff(true) {
		return false, nil
	}
	data, err := os.ReadFile(p.savedStatePath(SavedStateFile))
	if err != nil {
		return false, nil
	}
	saved, h, err := DecodeState(data, version.Version)
	if err != nil || !s.HoldsEvents() || h.Cover.Count > s.EventCount() {
		return false, nil
	}
	events, err := s.Events()
	if err != nil {
		return false, err
	}
	restored, err := p.RestoreState(saved, events[h.Cover.Count:])
	if err != nil {
		return false, err
	}
	diff := DiffStates(restored, s)
	if diff == nil {
		return false, nil
	}
	if err := p.switchOffSavedState(len(events), diff); err != nil && !errors.Is(err, os.ErrNotExist) {
		return false, err
	}
	return true, nil
}
