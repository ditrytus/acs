package board

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ditrytus/acs/internal/eventlog"
	"github.com/ditrytus/acs/internal/profile"
	"github.com/ditrytus/acs/internal/version"
)

// The tests of the saved state file change the environment or the version of
// the build, so none of them runs in parallel.

// savingProject returns a fixture project whose commands write a saved state.
func savingProject(t *testing.T) *Project {
	t.Helper()
	t.Setenv(savedStateEnv, "1")
	p := keptStateProject(t)
	p.kept = nil
	return p
}

func note(t *testing.T, p *Project, id, text string) {
	t.Helper()
	if err := p.NoteTask(human, id, text); err != nil {
		t.Fatal(err)
	}
}

func newTask(t *testing.T, p *Project, title string) string {
	t.Helper()
	return mustCreate(t, p, title).ID
}

func savedHeaderOf(t *testing.T, p *Project) SavedHeader {
	t.Helper()
	h, ok := readSavedHeader(p.savedStatePath(SavedStateFile))
	if !ok {
		t.Fatal("the project holds no saved state")
	}
	return h
}

func has(p *Project, name string) bool {
	_, err := os.Stat(p.savedStatePath(name))
	return err == nil
}

// taskInSavedState returns a project whose saved state holds one task, with a
// note after it in the log. A saved state is not written again while it is
// less than 256 events behind, so the file of the first command, which holds
// no task, is removed first.
func taskInSavedState(t *testing.T) (*Project, string) {
	t.Helper()
	p := savingProject(t)
	id := newTask(t, p, "First")
	if err := os.Remove(p.savedStatePath(SavedStateFile)); err != nil {
		t.Fatal(err)
	}
	note(t, p, id, "a note")
	return p, id
}

func logCount(t *testing.T, p *Project) int {
	t.Helper()
	return len(mustRead(t, p))
}

func TestACommandLeavesASavedStateThatIsTheStateOfTheLog(t *testing.T) {
	p := savingProject(t)
	id := newTask(t, p, "First")
	note(t, p, id, "a note")
	data, err := os.ReadFile(p.savedStatePath(SavedStateFile))
	if err != nil {
		t.Fatalf("no saved state: %v", err)
	}
	s, h, err := DecodeState(data, version.Version)
	if err != nil {
		t.Fatal(err)
	}
	if h.Cover.Count == 0 || h.Cover.Count > logCount(t, p) {
		t.Fatalf("the file covers %d of %d events", h.Cover.Count, logCount(t, p))
	}
	tail, _, ok, err := p.Log.ReadFrom(h.Cover)
	if err != nil || !ok {
		t.Fatalf("the log does not hold the cover: ok=%v err=%v", ok, err)
	}
	got, err := p.RestoreState(s, tail)
	if err != nil {
		t.Fatal(err)
	}
	want, err := p.read()
	if err != nil {
		t.Fatal(err)
	}
	if err := DiffStates(got, want); err != nil {
		t.Errorf("the saved state is not the state of the log: %v", err)
	}
}

func TestADevelopmentBuildWritesNoSavedStateUnlessAskedTo(t *testing.T) {
	t.Setenv(savedStateEnv, "")
	p := keptStateProject(t)
	id := newTask(t, p, "First")
	note(t, p, id, "a note")
	if has(p, SavedStateFile) {
		t.Error("a development build wrote a saved state")
	}
}

func TestABuildOfAChangedWorkingTreeWritesNoSavedState(t *testing.T) {
	p := keptStateProject(t)
	oldBuild, oldVersion := version.Build, version.Version
	t.Cleanup(func() { version.Build, version.Version = oldBuild, oldVersion })
	version.Build = version.Release

	version.Version = "v1-dirty"
	newTask(t, p, "First")
	if has(p, SavedStateFile) {
		t.Error("a -dirty build wrote a saved state")
	}
	version.Version = "v1"
	newTask(t, p, "Second")
	if !has(p, SavedStateFile) {
		t.Error("a release build of a clean tree wrote no saved state")
	}
}

func TestACommandWritesANewSavedStateOnlyWhenTheFileIsMoreThan256EventsBehind(t *testing.T) {
	p := savingProject(t)
	id := newTask(t, p, "First")
	first := savedHeaderOf(t, p).Cover.Count
	for i := range 5 {
		note(t, p, id, strings.Repeat("n", i+1))
	}
	if got := savedHeaderOf(t, p).Cover.Count; got != first {
		t.Fatalf("the file covers %d events, was %d: a file 5 events behind is rewritten", got, first)
	}
	var batch []eventlog.Event
	for range savedStateLag {
		e, err := eventlog.New(TypeTaskNoted, id, TaskNoted{Text: "bulk"})
		if err != nil {
			t.Fatal(err)
		}
		e.Actor = "human"
		batch = append(batch, e)
	}
	if _, err := p.Log.Transact(func([]eventlog.Event) ([]eventlog.Event, error) { return batch, nil }); err != nil {
		t.Fatal(err)
	}
	note(t, p, id, "after the bulk")
	if got, want := savedHeaderOf(t, p).Cover.Count, logCount(t, p); got != want {
		t.Errorf("the file covers %d events, the log holds %d", got, want)
	}
}

func TestACommandReplacesASavedStateOfAnotherVersion(t *testing.T) {
	p := savingProject(t)
	id := newTask(t, p, "First")
	s, err := p.read()
	if err != nil {
		t.Fatal(err)
	}
	data, err := EncodeState(s, SavedHeader{Version: "another", Cover: savedHeaderOf(t, p).Cover})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p.savedStatePath(SavedStateFile), data, 0o644); err != nil {
		t.Fatal(err)
	}
	note(t, p, id, "a note")
	if got := savedHeaderOf(t, p).Version; got != version.Version {
		t.Errorf("the file is of version %q, want %q", got, version.Version)
	}
}

func TestASwitchOffFileOfThisVersionStopsEveryWriteOfASavedState(t *testing.T) {
	p := savingProject(t)
	id := newTask(t, p, "First")
	if err := os.Rename(p.savedStatePath(SavedStateFile), p.savedStatePath(SavedStateBadFile)); err != nil {
		t.Fatal(err)
	}
	note(t, p, id, "a note")
	if has(p, SavedStateFile) {
		t.Error("a command wrote a saved state while the switch-off file exists")
	}
	if !has(p, SavedStateBadFile) {
		t.Error("the switch-off file is gone")
	}
}

func TestASwitchOffFileOfAnotherVersionIsRemovedAndTheSavedStateWritten(t *testing.T) {
	p := savingProject(t)
	id := newTask(t, p, "First")
	s, err := p.read()
	if err != nil {
		t.Fatal(err)
	}
	data, err := EncodeState(s, SavedHeader{Version: "another", Cover: savedHeaderOf(t, p).Cover})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p.savedStatePath(SavedStateBadFile), data, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(p.savedStatePath(SavedStateFile)); err != nil {
		t.Fatal(err)
	}
	note(t, p, id, "a note")
	if has(p, SavedStateBadFile) {
		t.Error("the switch-off file of another version stands")
	}
	if !has(p, SavedStateFile) {
		t.Error("no saved state was written once the switch-off file was gone")
	}
}

func TestASwitchOffFileThatNoHeaderOpensStaysUntilAHumanRemovesIt(t *testing.T) {
	p := savingProject(t)
	id := newTask(t, p, "First")
	if err := os.Remove(p.savedStatePath(SavedStateFile)); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p.savedStatePath(SavedStateBadFile), []byte("by hand"), 0o644); err != nil {
		t.Fatal(err)
	}
	note(t, p, id, "a note")
	if has(p, SavedStateFile) || !has(p, SavedStateBadFile) {
		t.Errorf("state file: %v, switch-off file: %v; want none and one", has(p, SavedStateFile), has(p, SavedStateBadFile))
	}
}

func TestGitIgnoresTheSavedStateInANewProjectAndInOneThatLacksTheNames(t *testing.T) {
	p := keptStateProject(t)
	want := []string{"/BOARD.state", "/BOARD.state.bad", "/BOARD.state.tmp-*"}
	read := func() []string {
		data, err := os.ReadFile(filepath.Join(p.Root, ".gitignore"))
		if err != nil {
			t.Fatal(err)
		}
		return strings.Split(string(data), "\n")
	}
	for _, name := range want {
		if !slices.Contains(read(), name) {
			t.Errorf("a new project does not ignore %s", name)
		}
	}
	if err := os.WriteFile(filepath.Join(p.Root, ".gitignore"), []byte("/BOARD.log\n/BOARD.md\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv(savedStateEnv, "1")
	note(t, p, newTask(t, p, "First"), "a note")
	for _, name := range want {
		if !slices.Contains(read(), name) {
			t.Errorf("a project that had no such lines does not ignore %s after the first write", name)
		}
	}
}

func TestTwoWritersAtOnceLeaveOneWholeFileThatADecodeAccepts(t *testing.T) {
	p := savingProject(t)
	newTask(t, p, "First")
	s, err := p.read()
	if err != nil {
		t.Fatal(err)
	}
	cover := savedHeaderOf(t, p).Cover
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := p.writeSavedState(s, cover); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	data, err := os.ReadFile(p.savedStatePath(SavedStateFile))
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := DecodeState(data, version.Version); err != nil {
		t.Errorf("a decode refuses the file: %v", err)
	}
	left, _ := filepath.Glob(p.savedStatePath(savedStateTempPrefix + "*"))
	if len(left) > 0 {
		t.Errorf("temporary files are left: %v", left)
	}
}

// editSaved rewrites the saved state of p with the state and the header that
// edit changed.
func editSaved(t *testing.T, p *Project, edit func(s *State, h *SavedHeader)) {
	t.Helper()
	data, err := os.ReadFile(p.savedStatePath(SavedStateFile))
	if err != nil {
		t.Fatal(err)
	}
	s, h, err := DecodeState(data, version.Version)
	if err != nil {
		t.Fatal(err)
	}
	edit(s, &h)
	data, err = EncodeState(s, h)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p.savedStatePath(SavedStateFile), data, 0o644); err != nil {
		t.Fatal(err)
	}
}

// changeTitle rewrites the saved state of p with the title of the task id
// changed in it.
func changeTitle(t *testing.T, p *Project, id string) {
	t.Helper()
	editSaved(t, p, func(s *State, _ *SavedHeader) { s.Tasks[id].Title = "changed" })
}

func TestTheCheckAcceptsASavedStateThatIsTheStateOfTheLog(t *testing.T) {
	p := savingProject(t)
	id := newTask(t, p, "First")
	note(t, p, id, "a note")
	rep, err := p.CheckSavedState()
	if err != nil || rep.Err != nil || len(rep.Notes) > 0 {
		t.Fatalf("report %+v, error %v; want none", rep, err)
	}
	if !has(p, SavedStateFile) || has(p, SavedStateBadFile) {
		t.Error("the check moved a file that agrees with the log")
	}
}

func TestTheCheckFindsAChangedFieldPutsTheFileAsideAndRecordsAnEvent(t *testing.T) {
	p, id := taskInSavedState(t)
	changeTitle(t, p, id)
	before := logCount(t, p)

	rep, err := p.CheckSavedState()
	if err != nil {
		t.Fatal(err)
	}
	if rep.Err == nil || !strings.Contains(rep.Err.Error(), id) || !strings.Contains(rep.Err.Error(), "Title") {
		t.Fatalf("the check says %v; want an error that names %s and Title", rep.Err, id)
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
	if last.ShortType() != TypeProjectStateDiffered || last.Subject != "" || last.Actor != profile.ActorSystem {
		t.Errorf("last event %s of %q by %q", last.ShortType(), last.Subject, last.Actor)
	}
	if d.Task != id || d.Field != "Title" || d.Version != version.Version || d.Event != before {
		t.Errorf("event data %+v; want task %s, field Title, version %s, event %d", d, id, version.Version, before)
	}

	note(t, p, id, "after")
	if has(p, SavedStateFile) {
		t.Error("a command wrote a saved state after the difference")
	}
	again, err := p.CheckSavedState()
	if err != nil || again.Err == nil || !strings.Contains(again.Err.Error(), SavedStateBadFile) {
		t.Errorf("the next check says %v, %v; want an error that names %s", again.Err, err, SavedStateBadFile)
	}
}

func TestTheCheckOfAProjectThatIsNotAFixtureOnlyReads(t *testing.T) {
	p, id := taskInSavedState(t)
	changeTitle(t, p, id)
	p.Config.Fixture = false
	rep, err := p.CheckSavedState()
	if err != nil {
		t.Fatal(err)
	}
	if rep.Err == nil {
		t.Error("the check does not report the difference")
	}
	if !has(p, SavedStateFile) || has(p, SavedStateBadFile) {
		t.Error("a development build moved a file of a project that is not a fixture")
	}
}

func TestTheCheckRemovesASavedStateThatIsDamagedOrDoesNotFitTheLog(t *testing.T) {
	p := savingProject(t)
	newTask(t, p, "First")
	good, err := os.ReadFile(p.savedStatePath(SavedStateFile))
	if err != nil {
		t.Fatal(err)
	}
	damaged := bytes.Clone(good)
	damaged[len(damaged)/2] ^= 0xff
	_, h, err := DecodeState(good, version.Version)
	if err != nil {
		t.Fatal(err)
	}
	s, _, _ := DecodeState(good, version.Version)
	h.Cover.LastSum[0] ^= 0xff
	elsewhere, err := EncodeState(s, h)
	if err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string][]byte{"damaged": damaged, "another log": elsewhere} {
		if err := os.WriteFile(p.savedStatePath(SavedStateFile), data, 0o644); err != nil {
			t.Fatal(err)
		}
		rep, err := p.CheckSavedState()
		if err != nil || rep.Err != nil || len(rep.Notes) != 1 {
			t.Errorf("%s: report %+v, error %v; want one note", name, rep, err)
		}
		if has(p, SavedStateFile) || has(p, SavedStateBadFile) {
			t.Errorf("%s: the file stands, or it is put aside as a difference", name)
		}
	}
}

func TestTheCheckLeavesASavedStateOfAnotherVersion(t *testing.T) {
	p := savingProject(t)
	newTask(t, p, "First")
	s, err := p.read()
	if err != nil {
		t.Fatal(err)
	}
	data, err := EncodeState(s, SavedHeader{Version: "another", Cover: savedHeaderOf(t, p).Cover})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p.savedStatePath(SavedStateFile), data, 0o644); err != nil {
		t.Fatal(err)
	}
	rep, err := p.CheckSavedState()
	if err != nil || rep.Err != nil || len(rep.Notes) > 0 {
		t.Errorf("report %+v, error %v; want none", rep, err)
	}
	if !has(p, SavedStateFile) {
		t.Error("the check removed the file of another version")
	}
}

func TestTheCheckRemovesTheTemporaryFilesThatACrashLeft(t *testing.T) {
	p := savingProject(t)
	newTask(t, p, "First")
	old := p.savedStatePath(savedStateTempPrefix + "old")
	young := p.savedStatePath(savedStateTempPrefix + "young")
	for _, name := range []string{old, young} {
		if err := os.WriteFile(name, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	past := time.Now().Add(-time.Hour)
	if err := os.Chtimes(old, past, past); err != nil {
		t.Fatal(err)
	}
	if _, err := p.CheckSavedState(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(old); !errors.Is(err, os.ErrNotExist) {
		t.Error("an old temporary file stands")
	}
	if _, err := os.Stat(young); err != nil {
		t.Error("a temporary file of a writer that may still work was removed")
	}
}

func TestRemoveSavedStateRemovesTheFileOnlyWhereTheBuildMayWrite(t *testing.T) {
	p := savingProject(t)
	newTask(t, p, "First")
	p.Config.Fixture = false
	if err := p.RemoveSavedState(); err != nil || !has(p, SavedStateFile) {
		t.Fatalf("a project that is not a fixture lost its saved state (error %v)", err)
	}
	p.Config.Fixture = true
	if err := p.RemoveSavedState(); err != nil || has(p, SavedStateFile) {
		t.Fatalf("the saved state stands (error %v)", err)
	}
	if err := p.RemoveSavedState(); err != nil {
		t.Errorf("removing a missing file is an error: %v", err)
	}
}

func TestTheEventThatTheCheckRecordsWakesAWaitAndIsInTheBoardFile(t *testing.T) {
	p, id := taskInSavedState(t)
	changeTitle(t, p, id)
	if _, err := p.CheckSavedState(); err != nil {
		t.Fatal(err)
	}
	events := mustRead(t, p)
	e := events[len(events)-1]
	s, err := p.read()
	if err != nil {
		t.Fatal(err)
	}
	if !unwrap(p.classifyEvent(s, e, "coordinator")) {
		t.Error("the event does not wake a wait")
	}
	if err := p.Render(); err != nil {
		t.Fatal(err)
	}
	md, err := os.ReadFile(filepath.Join(p.Root, BoardFile))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(md), "the saved state differs from the log at "+id+" Title") {
		t.Errorf("BOARD.md does not describe the event:\n%s", md)
	}
}

func TestACheckThatMayNotWriteKeepsASwitchOffFileOfAnotherVersion(t *testing.T) {
	p, _ := taskInSavedState(t)
	data, err := os.ReadFile(p.savedStatePath(SavedStateFile))
	if err != nil {
		t.Fatal(err)
	}
	s, h, err := DecodeState(data, version.Version)
	if err != nil {
		t.Fatal(err)
	}
	h.Version = "another"
	if data, err = EncodeState(s, h); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p.savedStatePath(SavedStateBadFile), data, 0o644); err != nil {
		t.Fatal(err)
	}
	p.Config.Fixture = false
	if _, err := p.CheckSavedState(); err != nil {
		t.Fatal(err)
	}
	if !has(p, SavedStateBadFile) {
		t.Error("a check of a project that is not a fixture removed the switch-off file")
	}
}
