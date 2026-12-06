package main

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/ditrytus/acs/internal/board"
)

// newWaitProject makes a project with the personal profile, for the CLI
// tests below. No ACS_AGENT is set during Init, so the actor of
// project.created is human.
func newWaitProject(t *testing.T) (*board.Project, string) {
	t.Helper()
	abs, err := filepath.Abs("../../examples/personal/profile.yaml")
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	cfg := board.Config{Name: "test", Prefix: "T", Profile: abs, Checkpoint: board.CheckpointOff, Fixture: true}
	p, err := board.Init(root, cfg, func(string) string { return "" })
	if err != nil {
		t.Fatal(err)
	}
	return p, root
}

// captureStdout runs fn with os.Stdout redirected, and returns what it wrote.
func captureStdout(t *testing.T, fn func() error) (string, error) {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	orig := os.Stdout
	os.Stdout = w
	runErr := fn()
	w.Close()
	os.Stdout = orig
	var buf bytes.Buffer
	if _, err := io.Copy(&buf, r); err != nil {
		t.Fatal(err)
	}
	r.Close()
	return buf.String(), runErr
}

func TestRunWaitPrintsEventsAndNextLineOnMatch(t *testing.T) {
	p, root := newWaitProject(t)
	task, err := p.CreateTask(board.Actor{Name: "human"}, board.NewTask{Title: "work", Type: "feature"})
	if err != nil {
		t.Fatal(err)
	}
	// Active: a note here is a waking event.
	if _, err := p.MoveTask(board.Actor{Name: "human"}, board.Move{ID: task.ID, To: "in-progress"}); err != nil {
		t.Fatal(err)
	}
	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	after := mustEvents(t, s)[len(mustEvents(t, s))-1].Seq()
	if err := p.NoteTask(board.Actor{Name: "coordinator"}, task.ID, "go ahead"); err != nil {
		t.Fatal(err)
	}

	t.Setenv("ACS_AGENT", "developer")
	out, runErr := captureStdout(t, func() error {
		return runWait(root, []string{"--after", strconv.Itoa(after), "--settle", "0"})
	})
	if runErr != nil {
		t.Fatalf("runWait err = %v", runErr)
	}
	if !strings.Contains(out, "go ahead") {
		t.Errorf("output = %q, want the coordinator's note", out)
	}
	want := "next: acs wait\n"
	if !strings.HasSuffix(out, want) {
		t.Errorf("output = %q, want it to end with %q", out, want)
	}
}

func TestRunWaitIgnoresTheCallersOwnEvent(t *testing.T) {
	p, root := newWaitProject(t)
	task, err := p.CreateTask(board.Actor{Name: "human"}, board.NewTask{Title: "work", Type: "feature"})
	if err != nil {
		t.Fatal(err)
	}
	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	after := mustEvents(t, s)[len(mustEvents(t, s))-1].Seq()
	if err := p.NoteTask(board.Actor{Name: "developer"}, task.ID, "own note"); err != nil {
		t.Fatal(err)
	}

	t.Setenv("ACS_AGENT", "developer")
	out, runErr := captureStdout(t, func() error {
		return runWait(root, []string{"--after", strconv.Itoa(after), "--timeout", "20ms"})
	})
	if !errors.Is(runErr, errWaitTimeout) {
		t.Fatalf("err = %v, want errWaitTimeout: the caller's own note must not match", runErr)
	}
	if out != "next: acs wait --timeout 20ms\n" {
		t.Errorf("output = %q", out)
	}
}

func TestRunWaitTimesOutAndPrintsOnlyTheNextLine(t *testing.T) {
	_, root := newWaitProject(t)
	want := "next: acs wait --timeout 20ms\n"

	t.Setenv("ACS_AGENT", "developer")
	out, runErr := captureStdout(t, func() error {
		return runWait(root, []string{"--timeout", "20ms"})
	})
	if !errors.Is(runErr, errWaitTimeout) {
		t.Fatalf("err = %v, want errWaitTimeout", runErr)
	}
	if out != want {
		t.Errorf("output = %q, want only %q", out, want)
	}
	code, message := exitCode(runErr)
	if code != 3 || message {
		t.Errorf("exitCode = %d, %v; want 3, false", code, message)
	}
}

// TestRunWaitRecordsAndRemovesAWaitRecord covers the CLI end of
// [board.Project.RecordWait]: while `acs wait` runs inside a harness
// session, a live wait record exists for that session, and it is gone once
// the command returns.
func TestRunWaitRecordsAndRemovesAWaitRecord(t *testing.T) {
	p, root := newWaitProject(t)

	t.Setenv("ACS_AGENT", "coordinator")
	t.Setenv("CLAUDECODE", "1")
	t.Setenv("CLAUDE_CODE_SESSION_ID", "s-cli-wait")

	live, err := p.LiveWait("s-cli-wait")
	if err != nil {
		t.Fatal(err)
	}
	if live {
		t.Fatal("no wait has run yet")
	}

	done := make(chan struct{})
	var runErr error
	go func() {
		_, runErr = captureStdout(t, func() error {
			return runWait(root, []string{"--timeout", "300ms"})
		})
		close(done)
	}()

	waitUntil(t, inProcessDeadline, func() bool {
		live, err := p.LiveWait("s-cli-wait")
		return err == nil && live
	})

	<-done
	if !errors.Is(runErr, errWaitTimeout) {
		t.Fatalf("runWait err = %v, want errWaitTimeout", runErr)
	}
	live, err = p.LiveWait("s-cli-wait")
	if err != nil {
		t.Fatal(err)
	}
	if live {
		t.Error("the wait record must be gone once acs wait returns")
	}
}

const (
	// inProcessDeadline bounds waitUntil for a condition inside this test
	// binary's own process, such as a goroutine's write becoming visible to
	// the goroutine that started it. Such a condition happens right away or
	// not at all, so a short deadline still leaves headroom without slowing
	// the suite down when a real bug makes it fail.
	inProcessDeadline = 2 * time.Second

	// processDeadline bounds waitUntil for a real OS process to start or
	// exit. Under load — a parallel build, a busy CI runner — the scheduler
	// can take far longer than inProcessDeadline to run a new process or to
	// deliver its exit; this deadline must bound a hang, not a slow
	// machine.
	processDeadline = 30 * time.Second
)

// waitUntil polls cond until it is true, failing the test if it is still
// false after deadline. Use [inProcessDeadline] for a condition local to
// this process and [processDeadline] for a real process's start or exit.
func waitUntil(t *testing.T, deadline time.Duration, cond func() bool) {
	t.Helper()
	end := time.Now().Add(deadline)
	for !cond() {
		if time.Now().After(end) {
			t.Fatal("condition never became true")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestRunWaitRefusesANegativeAfter(t *testing.T) {
	_, root := newWaitProject(t)
	t.Setenv("ACS_AGENT", "developer")
	if err := runWait(root, []string{"--after", "-2"}); err == nil {
		t.Error("a negative --after must be an error")
	}
}

// TestRunWaitWithNoCursorAndNoAfterUsesTheLogsEnd covers the first-run case:
// with nothing stored yet, a plain `acs wait` behaves as it always has — an
// event already in the log does not match — and it then creates the cursor
// for next time.
func TestRunWaitWithNoCursorAndNoAfterUsesTheLogsEnd(t *testing.T) {
	p, root := newWaitProject(t)
	task, err := p.CreateTask(board.Actor{Name: "human"}, board.NewTask{Title: "work", Type: "feature"})
	if err != nil {
		t.Fatal(err)
	}
	if err := p.NoteTask(board.Actor{Name: "developer"}, task.ID, "already there"); err != nil {
		t.Fatal(err)
	}
	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	logEnd := mustEvents(t, s)[len(mustEvents(t, s))-1].Seq()

	if _, ok, err := p.ReadCursor("coordinator"); err != nil || ok {
		t.Fatalf("no cursor must be stored yet: ok=%v err=%v", ok, err)
	}

	t.Setenv("ACS_AGENT", "coordinator")
	out, runErr := captureStdout(t, func() error {
		return runWait(root, []string{"--timeout", "20ms"})
	})
	if !errors.Is(runErr, errWaitTimeout) {
		t.Fatalf("err = %v, want errWaitTimeout", runErr)
	}
	if strings.Contains(out, "already there") {
		t.Errorf("output = %q, an event already in the log before the first wait must not match", out)
	}

	seq, ok, err := p.ReadCursor("coordinator")
	if err != nil {
		t.Fatal(err)
	}
	if !ok || seq != logEnd {
		t.Errorf("cursor = %d, %v; want %d, true: the first wait must create the cursor at the log's end", seq, ok, logEnd)
	}
}

// TestRunWaitWithNoAfterContinuesFromTheStoredCursor is the core of ACS-67:
// a plain `acs wait`, run again for the same agent type — a fresh process,
// as after a coordinator restart — picks up an event that landed while
// nothing watched, instead of starting from the log's new end.
func TestRunWaitWithNoAfterContinuesFromTheStoredCursor(t *testing.T) {
	p, root := newWaitProject(t)
	task, err := p.CreateTask(board.Actor{Name: "human"}, board.NewTask{Title: "work", Type: "feature"})
	if err != nil {
		t.Fatal(err)
	}

	t.Setenv("ACS_AGENT", "coordinator")
	out1, err1 := captureStdout(t, func() error {
		return runWait(root, []string{"--timeout", "20ms"})
	})
	if !errors.Is(err1, errWaitTimeout) {
		t.Fatalf("first wait err = %v, want errWaitTimeout", err1)
	}
	if strings.Contains(out1, "go ahead") {
		t.Fatalf("first wait must see nothing yet: %q", out1)
	}

	// An event lands with nobody watching.
	if err := p.NoteTask(board.Actor{Name: "developer"}, task.ID, "go ahead"); err != nil {
		t.Fatal(err)
	}

	// A second, unrelated plain wait of the same agent type (no --after)
	// must return at once with the event that landed between the two.
	// --every-event: this checks cursor continuity, not waking
	// classification, and the note lands on a task still in its initial
	// (todo) status, which a note alone does not wake a wait for.
	out2, err2 := captureStdout(t, func() error {
		return runWait(root, []string{"--timeout", "2s", "--every-event"})
	})
	if err2 != nil {
		t.Fatalf("second wait err = %v", err2)
	}
	if !strings.Contains(out2, "go ahead") {
		t.Errorf("second wait output = %q, want the note that landed between the two waits", out2)
	}
}

// TestRunWaitAfterOverridesTheStoredCursor checks that an explicit --after
// still wins over a stored cursor, and that the wait still updates the
// cursor once it is done.
func TestRunWaitAfterOverridesTheStoredCursor(t *testing.T) {
	p, root := newWaitProject(t)
	task, err := p.CreateTask(board.Actor{Name: "human"}, board.NewTask{Title: "work", Type: "feature"})
	if err != nil {
		t.Fatal(err)
	}
	if err := p.NoteTask(board.Actor{Name: "developer"}, task.ID, "before the cursor"); err != nil {
		t.Fatal(err)
	}
	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	pastEvent := mustEvents(t, s)[len(mustEvents(t, s))-1].Seq()

	t.Setenv("ACS_AGENT", "coordinator")
	// A stored cursor that is already past the note above, so a plain wait
	// would not see it.
	if err := p.WriteCursor("coordinator", pastEvent); err != nil {
		t.Fatal(err)
	}

	// --every-event: this checks --after itself, not waking classification,
	// and the note lands on a task still in its initial (todo) status,
	// which a note alone does not wake a wait for.
	out, runErr := captureStdout(t, func() error {
		return runWait(root, []string{"--after", "0", "--every-event"})
	})
	if runErr != nil {
		t.Fatalf("runWait err = %v", runErr)
	}
	if !strings.Contains(out, "before the cursor") {
		t.Errorf("output = %q, want --after 0 to reach past the stored cursor", out)
	}

	seq, ok, err := p.ReadCursor("coordinator")
	if err != nil {
		t.Fatal(err)
	}
	if !ok || seq != pastEvent {
		t.Errorf("cursor = %d, %v; want %d, true: the wait must still update the cursor", seq, ok, pastEvent)
	}
}

func TestRunWaitCursorPrintsNoCursorWhenNoneStored(t *testing.T) {
	_, root := newWaitProject(t)
	t.Setenv("ACS_AGENT", "coordinator")
	out, err := captureStdout(t, func() error {
		return runWait(root, []string{"--cursor"})
	})
	if err != nil {
		t.Fatal(err)
	}
	if out != "no cursor\n" {
		t.Errorf("output = %q, want %q", out, "no cursor\n")
	}
}

func TestRunWaitCursorPrintsTheStoredCursorAndWaitingCount(t *testing.T) {
	p, root := newWaitProject(t)
	task, err := p.CreateTask(board.Actor{Name: "human"}, board.NewTask{Title: "work", Type: "feature"})
	if err != nil {
		t.Fatal(err)
	}
	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	cursor := mustEvents(t, s)[len(mustEvents(t, s))-1].Seq()
	if err := p.WriteCursor("coordinator", cursor); err != nil {
		t.Fatal(err)
	}
	if err := p.NoteTask(board.Actor{Name: "developer"}, task.ID, "waiting"); err != nil {
		t.Fatal(err)
	}

	t.Setenv("ACS_AGENT", "coordinator")
	out, err := captureStdout(t, func() error {
		return runWait(root, []string{"--cursor"})
	})
	if err != nil {
		t.Fatal(err)
	}
	want := "cursor: " + strconv.Itoa(cursor) + " (1 event(s) waiting, 0 waking)\n"
	if out != want {
		t.Errorf("output = %q, want %q", out, want)
	}
}

// TestRunWaitResetCursorClearsAsAHuman also covers the "for a human"
// restriction: no ACS_AGENT and no harness make the caller human.
func TestRunWaitResetCursorClearsAsAHuman(t *testing.T) {
	p, root := newWaitProject(t)
	if err := p.WriteCursor("human", 5); err != nil {
		t.Fatal(err)
	}
	t.Setenv("ACS_AGENT", "")
	t.Setenv("CLAUDECODE", "")

	out, err := captureStdout(t, func() error {
		return runWait(root, []string{"--reset-cursor"})
	})
	if err != nil {
		t.Fatal(err)
	}
	if out != "cursor cleared\n" {
		t.Errorf("output = %q", out)
	}
	if _, ok, err := p.ReadCursor("human"); err != nil || ok {
		t.Errorf("ok, err = %v, %v; want false, nil", ok, err)
	}
}

func TestRunWaitResetCursorSetsAsAHuman(t *testing.T) {
	p, root := newWaitProject(t)
	t.Setenv("ACS_AGENT", "")
	t.Setenv("CLAUDECODE", "")

	out, err := captureStdout(t, func() error {
		return runWait(root, []string{"--reset-cursor=99"})
	})
	if err != nil {
		t.Fatal(err)
	}
	if out != "cursor set to 99\n" {
		t.Errorf("output = %q", out)
	}
	if seq, ok, err := p.ReadCursor("human"); err != nil || !ok || seq != 99 {
		t.Errorf("seq, ok, err = %d, %v, %v; want 99, true, nil", seq, ok, err)
	}
}

func TestRunWaitResetCursorRefusesAnAgent(t *testing.T) {
	_, root := newWaitProject(t)
	t.Setenv("ACS_AGENT", "coordinator")
	if err := runWait(root, []string{"--reset-cursor"}); err == nil {
		t.Error("an agent type resetting a cursor must be refused")
	}
}

// TestRunWaitRefusesASecondConcurrentWaitOfTheSameAgentType is the CLI end
// of [board.Project.RecordWait]'s new refusal: two `acs wait` sessions of
// the same agent type could each read and overwrite the shared cursor.
func TestRunWaitRefusesASecondConcurrentWaitOfTheSameAgentType(t *testing.T) {
	p, root := newWaitProject(t)

	t.Setenv("ACS_AGENT", "coordinator")
	t.Setenv("CLAUDECODE", "1")
	t.Setenv("CLAUDE_CODE_SESSION_ID", "s-conc-1")

	done := make(chan struct{})
	go func() {
		captureStdout(t, func() error {
			return runWait(root, []string{"--timeout", "500ms"})
		})
		close(done)
	}()

	waitUntil(t, inProcessDeadline, func() bool {
		live, err := p.LiveWait("s-conc-1")
		return err == nil && live
	})

	t.Setenv("CLAUDE_CODE_SESSION_ID", "s-conc-2")
	err := runWait(root, []string{"--timeout", "20ms"})
	if err == nil {
		t.Fatal("a second concurrent wait of the same agent type must be refused")
	}
	if !strings.Contains(err.Error(), "s-conc-1") {
		t.Errorf("err = %v, want it to name the session that already runs", err)
	}

	<-done
}

func TestExitCode(t *testing.T) {
	cases := []struct {
		name        string
		err         error
		wantCode    int
		wantMessage bool
	}{
		{"success", nil, 0, false},
		{"wait timeout", errWaitTimeout, 3, false},
		{"other error", errors.New("boom"), 1, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			code, message := exitCode(c.err)
			if code != c.wantCode || message != c.wantMessage {
				t.Errorf("exitCode(%v) = %d, %v; want %d, %v", c.err, code, message, c.wantCode, c.wantMessage)
			}
		})
	}
}
