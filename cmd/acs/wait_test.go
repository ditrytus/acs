package main

import (
	"bytes"
	"errors"
	"fmt"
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
	cfg := board.Config{Name: "test", Prefix: "T", Profile: abs, Checkpoint: board.CheckpointOff}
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
	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	after := s.Events[len(s.Events)-1].Seq()
	if err := p.NoteTask(board.Actor{Name: "coordinator"}, task.ID, "go ahead"); err != nil {
		t.Fatal(err)
	}

	t.Setenv("ACS_AGENT", "developer")
	out, runErr := captureStdout(t, func() error {
		return runWait(root, []string{"--after", strconv.Itoa(after)})
	})
	if runErr != nil {
		t.Fatalf("runWait err = %v", runErr)
	}
	if !strings.Contains(out, "go ahead") {
		t.Errorf("output = %q, want the coordinator's note", out)
	}
	want := fmt.Sprintf("next: acs wait --after %d\n", after+1)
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
	after := s.Events[len(s.Events)-1].Seq()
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
	if out != "next: acs wait --after "+strconv.Itoa(after+1)+"\n" {
		t.Errorf("output = %q", out)
	}
}

func TestRunWaitTimesOutAndPrintsOnlyTheNextLine(t *testing.T) {
	p, root := newWaitProject(t)
	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	want := fmt.Sprintf("next: acs wait --after %d\n", s.Events[len(s.Events)-1].Seq())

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

	waitUntil(t, func() bool {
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

// waitUntil polls cond until it is true, failing the test if it never is.
func waitUntil(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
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
