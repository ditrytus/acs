package board

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/ditrytus/acs/internal/eventlog"
	"github.com/ditrytus/acs/internal/profile"
)

// The tests of the witness set the environment, so none of them runs in
// parallel.

// followed returns the state that a long-lived process holds for p.
func followed(t *testing.T, p *Project) *State {
	t.Helper()
	s, err := p.Follow().Next()
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestTheWitnessAcceptsASavedStateThatIsTheStateOfTheLog(t *testing.T) {
	p, _ := taskInSavedState(t)
	var w SavedStateWitness
	differed, err := w.Check(p, followed(t, p), time.Now())
	if err != nil || differed {
		t.Fatalf("differed %v, error %v; want none", differed, err)
	}
	if has(p, SavedStateBadFile) {
		t.Error("the witness switched off a saved state that agrees with the log")
	}
}

func TestTheWitnessFindsAChangedFieldAndSwitchesTheSavedStateOffAsTheCheckDoes(t *testing.T) {
	p, id := taskInSavedState(t)
	changeTitle(t, p, id)
	st := followed(t, p)
	before := logCount(t, p)

	var w SavedStateWitness
	differed, err := w.Check(p, st, time.Now())
	if err != nil || !differed {
		t.Fatalf("differed %v, error %v; want a difference", differed, err)
	}
	if has(p, SavedStateFile) || !has(p, SavedStateBadFile) {
		t.Errorf("state file: %v, switch-off file: %v; want none and one", has(p, SavedStateFile), has(p, SavedStateBadFile))
	}
	events := mustRead(t, p)
	if len(events) != before+1 {
		t.Fatalf("the log holds %d events, want %d", len(events), before+1)
	}
	last := events[len(events)-1]
	var d StateDiffered
	if err := last.DecodeData(&d); err != nil {
		t.Fatal(err)
	}
	if last.ShortType() != TypeProjectStateDiffered || last.Actor != profile.ActorSystem || d.Task != id || d.Field != "Title" {
		t.Errorf("last event %s by %q with %+v; want project.state-differed by the system for %s, Title", last.ShortType(), last.Actor, d, id)
	}
}

func TestTheWitnessReadsNoEventFromTheLog(t *testing.T) {
	p, _ := taskInSavedState(t)
	st := followed(t, p)
	reads, decodes := p.Log.EventsRead(), eventlog.Decodes()
	var w SavedStateWitness
	if _, err := w.Check(p, st, time.Now()); err != nil {
		t.Fatal(err)
	}
	if got := p.Log.EventsRead() - reads; got != 0 {
		t.Errorf("the witness decoded %d events", got)
	}
	if got := eventlog.Decodes() - decodes; got != 0 {
		t.Errorf("the witness decoded the whole log %d times", got)
	}
}

func TestTheWitnessLeavesASavedStateThatIsAheadOfTheProcess(t *testing.T) {
	p, id := taskInSavedState(t)
	old := followed(t, p)
	for range 3 {
		note(t, p, id, "more")
	}
	if err := os.Remove(p.savedStatePath(SavedStateFile)); err != nil {
		t.Fatal(err)
	}
	_, cover, _, err := p.Log.ReadFrom(eventlog.Cover{})
	if err != nil {
		t.Fatal(err)
	}
	if err := p.writeSavedState(followed(t, p), cover); err != nil {
		t.Fatal(err)
	}
	changeTitle(t, p, id)

	var w SavedStateWitness
	differed, err := w.Check(p, old, time.Now())
	if err != nil || differed {
		t.Fatalf("differed %v, error %v; want the file left for the next minute", differed, err)
	}
	if has(p, SavedStateBadFile) || !has(p, SavedStateFile) {
		t.Error("the witness touched a saved state that is ahead of it")
	}
}

func TestTheWitnessComparesOnceAMinute(t *testing.T) {
	p, id := taskInSavedState(t)
	st := followed(t, p)
	var w SavedStateWitness
	now := time.Now()
	if differed, err := w.Check(p, st, now); err != nil || differed {
		t.Fatalf("first compare: %v, %v", differed, err)
	}
	changeTitle(t, p, id)
	if differed, err := w.Check(p, st, now.Add(30*time.Second)); err != nil || differed {
		t.Fatalf("a compare after 30 s: %v, %v; want none", differed, err)
	}
	if differed, err := w.Check(p, st, now.Add(61*time.Second)); err != nil || !differed {
		t.Fatalf("a compare after 61 s: %v, %v; want a difference", differed, err)
	}
}

func TestTheWitnessDoesNothingWhileTheSavedStateIsSwitchedOffOrInAProjectThatIsNotAFixture(t *testing.T) {
	p, id := taskInSavedState(t)
	changeTitle(t, p, id)
	st := followed(t, p)
	before := logCount(t, p)
	p.Config.Fixture = false
	var w SavedStateWitness
	if differed, err := w.Check(p, st, time.Now()); err != nil || differed {
		t.Fatalf("a project that is not a fixture: %v, %v", differed, err)
	}
	if logCount(t, p) != before || has(p, SavedStateBadFile) {
		t.Error("the witness wrote to a project that a development build may not write to")
	}
}

func TestTheSwitchOffIsAFactForTheNeedsYouSection(t *testing.T) {
	p, id := taskInSavedState(t)
	if p.SavedStateSwitchedOff() {
		t.Fatal("a project with no switch-off file is switched off")
	}
	changeTitle(t, p, id)
	if _, err := p.CheckSavedState(); err != nil {
		t.Fatal(err)
	}
	if !p.SavedStateSwitchedOff() {
		t.Error("the switch-off file does not show")
	}
	view, err := p.NeedsYouView(followed(t, p))
	if err != nil {
		t.Fatal(err)
	}
	if view.SavedStateOff == "" {
		t.Error("the view of Needs you has no line about the saved state")
	}
	if md, err := p.needsYou(followed(t, p)); err != nil || !strings.Contains(md, "saved state is switched off") {
		t.Errorf("the markdown of Needs you has no line about the saved state:\n%s", md)
	}
}

func TestTheWitnessLeavesAFileWhoseCoveredLineTheLogNoLongerHolds(t *testing.T) {
	p, id := taskInSavedState(t)
	changeTitle(t, p, id)
	log, err := os.ReadFile(p.Log.Path())
	if err != nil {
		t.Fatal(err)
	}
	edited := strings.Replace(string(log), "a note", "b note", 1)
	if edited == string(log) {
		t.Fatal("the log holds no note to edit")
	}
	if err := os.WriteFile(p.Log.Path(), []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}
	before := logCount(t, p)
	var w SavedStateWitness
	differed, err := w.Check(p, followed(t, p), time.Now())
	if err != nil || differed || has(p, SavedStateBadFile) || logCount(t, p) != before {
		t.Fatalf("differed %v, error %v, switch-off file %v; want the file left alone", differed, err, has(p, SavedStateBadFile))
	}
}

func TestTheWitnessLeavesAStateThatHoldsNoRawEvents(t *testing.T) {
	p, id := taskInSavedState(t)
	changeTitle(t, p, id)
	st := followed(t, p)
	attachEventSource(st, savedHeaderOf(t, p).Cover)
	var w SavedStateWitness
	differed, err := w.Check(p, st, time.Now())
	if err != nil || differed || has(p, SavedStateBadFile) {
		t.Fatalf("differed %v, error %v; want the file left alone", differed, err)
	}
}

func TestTheWitnessDoesNothingWhileASwitchOffFileOfThisVersionExists(t *testing.T) {
	p, id := taskInSavedState(t)
	changeTitle(t, p, id)
	if _, err := p.CheckSavedState(); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(p.savedStatePath(SavedStateBadFile), p.savedStatePath(SavedStateFile)); err != nil {
		t.Fatal(err)
	}
	before := logCount(t, p)
	var w SavedStateWitness
	differed, err := w.Check(p, followed(t, p), time.Now())
	if err != nil || differed || logCount(t, p) != before {
		t.Fatalf("differed %v, error %v; want nothing while the switch-off file exists", differed, err)
	}
}

func TestTheWitnessRendersTheBoardFileWithTheLine(t *testing.T) {
	p, id := taskInSavedState(t)
	changeTitle(t, p, id)
	var w SavedStateWitness
	if differed, err := w.Check(p, followed(t, p), time.Now()); err != nil || !differed {
		t.Fatalf("differed %v, error %v", differed, err)
	}
	board, err := os.ReadFile(p.BoardPath())
	if err != nil || !strings.Contains(string(board), "saved state is switched off") {
		t.Errorf("the board file has no line about the saved state: %v", err)
	}
}
