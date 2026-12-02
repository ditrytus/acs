package board

import (
	"errors"
	"strconv"
	"strings"
	"testing"

	"github.com/ditrytus/acs/internal/eventlog"
)

// TestTransactRefusesAnEventTheFoldRejects proves acceptance criterion 1
// for [Project.transact]: the write path every ordinary command shares,
// among them [Project.PromptAck]'s own `acs prompt --ack`. transact applies
// the event fn builds to the state it already folded, exactly as [Fold]
// would once BOARD.log held it, and refuses to write anything that does
// not agree — before the event exists, not after a bad line has to be
// read back. Nothing reaches the log: reading it before and after gives
// the same events.
func TestTransactRefusesAnEventTheFoldRejects(t *testing.T) {
	t.Parallel()
	p := personal(t)
	task := mustCreate(t, p, "work")

	before, err := p.Log.ReadAll()
	if err != nil {
		t.Fatal(err)
	}

	_, err = p.transact(func(s *State) ([]eventlog.Event, error) {
		e, err := p.event(coordinator, TypeTaskMoved, task.ID, TaskMoved{From: "not-the-real-status", To: "in-progress"})
		if err != nil {
			return nil, err
		}
		return []eventlog.Event{e}, nil
	})
	if err == nil {
		t.Fatal("transact must refuse an event the fold would reject")
	}
	var fe *FoldError
	if !errors.As(err, &fe) {
		t.Fatalf("err = %v, want it to wrap a *FoldError", err)
	}
	if fe.Type != TypeTaskMoved {
		t.Errorf("FoldError.Type = %q, want %q", fe.Type, TypeTaskMoved)
	}
	if fe.Seq != len(before)+1 {
		t.Errorf("FoldError.Seq = %d, want %d (the sequence the event would have gotten)", fe.Seq, len(before)+1)
	}

	after, err := p.Log.ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if len(after) != len(before) {
		t.Errorf("the log grew from %d to %d events; a refused event must write nothing", len(before), len(after))
	}
}

// TestTransactTimeoutRefusesAnEventTheFoldRejects proves the same guarantee
// for [Project.transactTimeout]: the write path [Project.RecordHook] and
// [Project.RecordUnwatched] share, so `acs hook` cannot put a bad line into
// the log either, even though [Project.RecordHook]'s own guard already
// keeps a stale ACS_TASK from reaching this point in the ordinary case.
func TestTransactTimeoutRefusesAnEventTheFoldRejects(t *testing.T) {
	t.Parallel()
	p := personal(t)
	task := mustCreate(t, p, "work")

	before, err := p.Log.ReadAll()
	if err != nil {
		t.Fatal(err)
	}

	_, err = p.transactTimeout(HookLockTimeout, func(s *State) ([]eventlog.Event, error) {
		e, err := p.event(developer, TypeTaskMoved, task.ID, TaskMoved{From: "not-the-real-status", To: "in-progress"})
		if err != nil {
			return nil, err
		}
		return []eventlog.Event{e}, nil
	})
	if err == nil {
		t.Fatal("transactTimeout must refuse an event the fold would reject")
	}
	var fe *FoldError
	if !errors.As(err, &fe) {
		t.Fatalf("err = %v, want it to wrap a *FoldError", err)
	}

	after, err := p.Log.ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if len(after) != len(before) {
		t.Errorf("the log grew from %d to %d events; a refused event must write nothing", len(before), len(after))
	}
}

// TestFoldErrorNamesSequenceAndType proves acceptance criterion 2's first
// half: [Fold]'s own error names the sequence and the short type of the
// event that broke it, not just that something did.
func TestFoldErrorNamesSequenceAndType(t *testing.T) {
	t.Parallel()
	created, _ := eventlog.New(TypeTaskCreated, "T-1", TaskCreated{ID: "T-1", Title: "x", Workflow: "delivery", Status: "new"})
	moved, _ := eventlog.New(TypeTaskMoved, "T-1", TaskMoved{From: "review", To: "done"})
	_, err := Fold([]eventlog.Event{created, moved})
	var fe *FoldError
	if !errors.As(err, &fe) {
		t.Fatalf("err = %v, want a *FoldError", err)
	}
	if fe.Seq != 2 {
		t.Errorf("FoldError.Seq = %d, want 2", fe.Seq)
	}
	if fe.Type != TypeTaskMoved {
		t.Errorf("FoldError.Type = %q, want %q", fe.Type, TypeTaskMoved)
	}
}

// TestStateFoldErrorNamesTheBoardLogLine proves acceptance criterion 2's
// second half: once a bad event already sits in BOARD.log — the only way
// one can, now that no acs command writes it there itself — [Project.State]
// and every other read through [Project.fold] names the physical line, not
// only the sequence, so a human can jump straight to it.
func TestStateFoldErrorNamesTheBoardLogLine(t *testing.T) {
	t.Parallel()
	p := personal(t)
	mustCreate(t, p, "work")

	// Simulate a hand edit, or a different binary version, appending an
	// event this binary's fold refuses: a raw write straight to the log
	// file, bypassing every acs command (and so also [Project.transact]'s
	// own guard, which exists precisely to make this the only way in).
	if _, err := p.Log.Transact(func(events []eventlog.Event) ([]eventlog.Event, error) {
		e, err := eventlog.New(TypeTaskMoved, "T-1", TaskMoved{From: "not-the-real-status", To: "done"})
		if err != nil {
			return nil, err
		}
		e.Actor = "human"
		return []eventlog.Event{e}, nil
	}); err != nil {
		t.Fatal(err)
	}

	_, err := p.State()
	if err == nil {
		t.Fatal("State must fail once the log holds an event the fold refuses")
	}
	var fe *FoldError
	if !errors.As(err, &fe) {
		t.Fatalf("err = %v, want it to wrap a *FoldError", err)
	}
	line, lerr := p.Log.LineNumber(fe.Seq)
	if lerr != nil {
		t.Fatal(lerr)
	}
	want := "BOARD.log line " + strconv.Itoa(line)
	if !strings.Contains(err.Error(), want) {
		t.Errorf("err = %q, want it to contain %q", err.Error(), want)
	}
}
