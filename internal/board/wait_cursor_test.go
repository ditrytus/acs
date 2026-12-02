package board

import (
	"os"
	"path/filepath"
	"testing"
)

func TestReadCursorWithNoneStoredIsNotOK(t *testing.T) {
	t.Parallel()
	p := personal(t)
	seq, ok, err := p.ReadCursor("coordinator")
	if err != nil {
		t.Fatal(err)
	}
	if ok || seq != 0 {
		t.Errorf("seq, ok = %d, %v; want 0, false", seq, ok)
	}
}

func TestWriteCursorThenReadCursorRoundTrips(t *testing.T) {
	t.Parallel()
	p := personal(t)
	if err := p.WriteCursor("coordinator", 42); err != nil {
		t.Fatal(err)
	}
	seq, ok, err := p.ReadCursor("coordinator")
	if err != nil {
		t.Fatal(err)
	}
	if !ok || seq != 42 {
		t.Errorf("seq, ok = %d, %v; want 42, true", seq, ok)
	}
}

func TestWriteCursorOverwritesAnEarlierValue(t *testing.T) {
	t.Parallel()
	p := personal(t)
	if err := p.WriteCursor("coordinator", 1); err != nil {
		t.Fatal(err)
	}
	if err := p.WriteCursor("coordinator", 2); err != nil {
		t.Fatal(err)
	}
	seq, ok, err := p.ReadCursor("coordinator")
	if err != nil {
		t.Fatal(err)
	}
	if !ok || seq != 2 {
		t.Errorf("seq, ok = %d, %v; want 2, true", seq, ok)
	}
}

func TestWriteCursorKeepsAgentTypesSeparate(t *testing.T) {
	t.Parallel()
	p := personal(t)
	if err := p.WriteCursor("coordinator", 5); err != nil {
		t.Fatal(err)
	}
	if err := p.WriteCursor("developer", 9); err != nil {
		t.Fatal(err)
	}
	if seq, ok, err := p.ReadCursor("coordinator"); err != nil || !ok || seq != 5 {
		t.Fatalf("coordinator: seq, ok, err = %d, %v, %v; want 5, true, nil", seq, ok, err)
	}
	if seq, ok, err := p.ReadCursor("developer"); err != nil || !ok || seq != 9 {
		t.Fatalf("developer: seq, ok, err = %d, %v, %v; want 9, true, nil", seq, ok, err)
	}
}

// TestWriteCursorLeavesNoTemporaryFileBehind checks the atomic-write side of
// [Project.WriteCursor]: only the final file remains, never its temporary.
func TestWriteCursorLeavesNoTemporaryFileBehind(t *testing.T) {
	t.Parallel()
	p := personal(t)
	if err := p.WriteCursor("coordinator", 7); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(p.Root, PromptDir, CursorDir)
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "coordinator.json" {
		t.Errorf("entries = %v, want only coordinator.json", entries)
	}
}

func TestCursorStatusCountsEventsAfterTheCursor(t *testing.T) {
	t.Parallel()
	p := personal(t)
	task := mustCreate(t, p, "work")
	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	cursor := s.Events[len(s.Events)-1].Seq()
	if err := p.WriteCursor("coordinator", cursor); err != nil {
		t.Fatal(err)
	}
	if err := p.NoteTask(developer, task.ID, "one"); err != nil {
		t.Fatal(err)
	}
	if err := p.NoteTask(developer, task.ID, "two"); err != nil {
		t.Fatal(err)
	}

	seq, ok, waiting, waking, err := p.CursorStatus("coordinator")
	if err != nil {
		t.Fatal(err)
	}
	if !ok || seq != cursor || waiting != 2 {
		t.Errorf("seq, ok, waiting = %d, %v, %d; want %d, true, 2", seq, ok, waiting, cursor)
	}
	if waking != 0 {
		t.Errorf("waking = %d, want 0: a note on a todo task (%s's status) is quiet", waking, task.Status)
	}
}

func TestCursorStatusReportsHowManyOfTheWaitingEventsAreWaking(t *testing.T) {
	t.Parallel()
	p := personal(t)
	task := mustCreate(t, p, "work")
	mustMove(t, p, coordinator, task.ID, "in-progress")
	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	cursor := s.Events[len(s.Events)-1].Seq()
	if err := p.WriteCursor("coordinator", cursor); err != nil {
		t.Fatal(err)
	}
	// A note on the now-active task is waking, but not the coordinator's
	// own: [Project.classifyEvent] excludes an event whose actor is the
	// caller, whatever its kind.
	if err := p.NoteTask(coordinator, task.ID, "own"); err != nil {
		t.Fatal(err)
	}
	if err := p.NoteTask(human, task.ID, "a human note on active work"); err != nil {
		t.Fatal(err)
	}

	_, _, waiting, waking, err := p.CursorStatus("coordinator")
	if err != nil {
		t.Fatal(err)
	}
	if waiting != 2 {
		t.Errorf("waiting = %d, want 2", waiting)
	}
	if waking != 1 {
		t.Errorf("waking = %d, want 1: only the human's note on the active task counts", waking)
	}
}

func TestCursorStatusWithNoneStoredIsNotOK(t *testing.T) {
	t.Parallel()
	p := personal(t)
	_, ok, _, _, err := p.CursorStatus("coordinator")
	if err != nil {
		t.Fatal(err)
	}
	if ok {
		t.Error("want not ok with no cursor stored")
	}
}

func TestResetCursorRefusesANonHuman(t *testing.T) {
	t.Parallel()
	p := personal(t)
	if err := p.WriteCursor("coordinator", 3); err != nil {
		t.Fatal(err)
	}
	if err := p.ResetCursor(Actor{Name: "coordinator"}, 0, true); err == nil {
		t.Fatal("a non-human resetting a cursor must be refused")
	}
	if seq, ok, err := p.ReadCursor("coordinator"); err != nil || !ok || seq != 3 {
		t.Errorf("cursor changed despite the refusal: seq, ok, err = %d, %v, %v", seq, ok, err)
	}
}

func TestResetCursorClearsTheCallersOwnCursor(t *testing.T) {
	t.Parallel()
	p := personal(t)
	if err := p.WriteCursor(human.Name, 3); err != nil {
		t.Fatal(err)
	}
	if err := p.ResetCursor(human, 0, true); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := p.ReadCursor(human.Name); err != nil || ok {
		t.Errorf("ok, err = %v, %v; want false, nil: the cursor must be cleared", ok, err)
	}
}

func TestResetCursorSetsTheCallersOwnCursor(t *testing.T) {
	t.Parallel()
	p := personal(t)
	if err := p.ResetCursor(human, 17, false); err != nil {
		t.Fatal(err)
	}
	if seq, ok, err := p.ReadCursor(human.Name); err != nil || !ok || seq != 17 {
		t.Errorf("seq, ok, err = %d, %v, %v; want 17, true, nil", seq, ok, err)
	}
}
