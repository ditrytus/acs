package main

import (
	"strconv"
	"strings"
	"testing"

	"github.com/ditrytus/acs/internal/board"
	"github.com/ditrytus/acs/internal/eventlog"
)

// TestRunCheckEventPrintsTheEventAtThatSequence proves acceptance criterion
// 2's second half for the ordinary case: `acs check --event SEQ` prints the
// whole event at that sequence, straight from BOARD.log.
func TestRunCheckEventPrintsTheEventAtThatSequence(t *testing.T) {
	p, root := newWaitProject(t)
	task, err := p.CreateTask(board.Actor{Name: "human"}, board.NewTask{Title: "work", Type: "feature"})
	if err != nil {
		t.Fatal(err)
	}

	out, runErr := captureStdout(t, func() error { return runCheck(root, []string{"--event", "2"}) })
	if runErr != nil {
		t.Fatalf("runCheck --event 2 = %v", runErr)
	}
	if !strings.Contains(out, "task.created") || !strings.Contains(out, task.ID) {
		t.Errorf("output = %q, want it to name the task.created event and %s", out, task.ID)
	}
	if !strings.Contains(out, "BOARD.log line 2") {
		t.Errorf("output = %q, want it to name the physical line", out)
	}
}

// TestRunCheckEventErrorsForAnAbsentSequence proves that a sequence past
// the end of the log is an error, not silently empty output.
func TestRunCheckEventErrorsForAnAbsentSequence(t *testing.T) {
	_, root := newWaitProject(t)
	if _, runErr := captureStdout(t, func() error { return runCheck(root, []string{"--event", "99"}) }); runErr == nil {
		t.Error("runCheck --event of a sequence the log does not have must be an error")
	}
}

// TestRunCheckEventRejectsExtraArguments proves --event takes no other
// positional argument.
func TestRunCheckEventRejectsExtraArguments(t *testing.T) {
	_, root := newWaitProject(t)
	if _, runErr := captureStdout(t, func() error { return runCheck(root, []string{"--event", "1", "extra"}) }); runErr == nil {
		t.Error("runCheck --event with an extra argument must be an error")
	}
}

// TestRunCheckEventReadsTheLineTheFoldRefuses proves acceptance criterion 2
// in full: once BOARD.log holds an event [Project.fold] refuses — the one
// way that can still happen, a hand edit or a different binary version, now
// that no acs command writes such a line itself — plain `acs check` fails,
// but `acs check --event SEQ` still prints that one event whole.
func TestRunCheckEventReadsTheLineTheFoldRefuses(t *testing.T) {
	p, root := newWaitProject(t)
	task, err := p.CreateTask(board.Actor{Name: "human"}, board.NewTask{Title: "work", Type: "feature"})
	if err != nil {
		t.Fatal(err)
	}

	// A raw write straight to the log, bypassing every acs command: the
	// only way left for a bad line to land there.
	if _, err := p.Log.Transact(func(events []eventlog.Event) ([]eventlog.Event, error) {
		e, err := eventlog.New(board.TypeTaskMoved, task.ID, board.TaskMoved{From: "not-the-real-status", To: "done"})
		if err != nil {
			return nil, err
		}
		e.Actor = "human"
		return []eventlog.Event{e}, nil
	}); err != nil {
		t.Fatal(err)
	}
	badSeq := len(mustReadAll(t, p)) // the event just appended, 1-based and last

	if _, runErr := captureStdout(t, func() error { return runCheck(root, nil) }); runErr == nil {
		t.Fatal("acs check must fail once the log holds an event the fold refuses")
	}

	out, runErr := captureStdout(t, func() error { return runCheck(root, []string{"--event", strconv.Itoa(badSeq)}) })
	if runErr != nil {
		t.Fatalf("runCheck --event %d = %v, want it to print the event anyway", badSeq, runErr)
	}
	if !strings.Contains(out, "task.moved") || !strings.Contains(out, "not-the-real-status") {
		t.Errorf("output = %q, want the whole refused event", out)
	}
}

func mustReadAll(t *testing.T, p *board.Project) []eventlog.Event {
	t.Helper()
	events, err := p.Log.ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	return events
}
