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
// running acs version made it. It removes nothing.
func (p *Project) SavedStateSwitchedOff() bool { return p.switchedOff(false) }

// RenderAfterSavedStateChange renders the board file, for a caller that saw the
// switch-off file appear or go, so that "Needs you" in the file follows it. It
// writes nothing in a project that a development build may not write to.
func (p *Project) RenderAfterSavedStateChange() error {
	if p.checkLiveBoard() != nil {
		return nil
	}
	return p.Render()
}

// Check compares the saved state of p with s, the state that the caller holds
// for the events of the log from the first. It compares at its first call, and
// then at most once in each interval (a minute). It brings the saved state to
// the event that s ends at with the events that s holds. It decodes no event of
// the log: it reads one line, to see that the log still holds the last line
// that the saved state covers ([eventlog.Cover]).
//
// A difference does what `acs check` does: the file is put aside as
// [SavedStateBadFile], project.state-differed is recorded, the board file is
// rendered, and differed is true. Check does nothing, and returns false, in
// these cases:
//   - p is a project that a development build may not write to.
//   - A switch-off file of the running version exists. A switch-off file of
//     another version is removed.
//   - There is no saved state, or it is of another version, or it does not
//     decode.
//   - The saved state is ahead of s: it is left for the next compare.
//   - s holds no raw events ([State.HoldsEvents]), or the log no longer holds
//     the last line that the saved state covers. `acs check` drops such a file.
//   - Another process put the saved state aside first.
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
	if err != nil || !p.sameLegacy(h) || !s.HoldsEvents() || h.Cover.Count > s.EventCount() {
		return false, nil
	}
	held, err := p.Log.HoldsCover(h.Cover)
	if err != nil {
		return false, p.explain(err)
	}
	if !held {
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
	switch err := p.switchOffSavedState(len(events), diff); {
	case errors.Is(err, errSavedStateGone):
		return false, nil
	case err != nil:
		return false, err
	}
	if err := p.Render(); err != nil {
		return true, err
	}
	return true, nil
}
