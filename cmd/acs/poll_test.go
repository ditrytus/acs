package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/ditrytus/acs/internal/board"
)

// pollProfileYAML is a minimal workflow with one `on:` transition, for the
// CLI-level acs poll and acs wait --poll tests.
const pollProfileYAML = `
profile: poll
task_types: {feature: delivery}
triggers:
  fire: {probe: fire.sh}
workflows:
  delivery:
    statuses:
      review: {category: active, owner: human}
      done:   {category: done, final: true}
    transitions:
      - {from: review, to: done, on: fire}
`

// newPollProject makes a project whose profile declares the "fire" trigger,
// with body as its probe's command.
func newPollProject(t *testing.T, body string) (*board.Project, string) {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "fire.sh"), []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	profilePath := filepath.Join(dir, "profile.yaml")
	if err := os.WriteFile(profilePath, []byte(pollProfileYAML), 0o644); err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	cfg := board.Config{Name: "test", Prefix: "T", Profile: profilePath, Checkpoint: board.CheckpointOff, Fixture: true}
	p, err := board.Init(root, cfg, func(string) string { return "" })
	if err != nil {
		t.Fatal(err)
	}
	return p, root
}

func TestRunPollPrintsAMoveAndPersistsIt(t *testing.T) {
	p, root := newPollProject(t, "echo abc123; exit 0")
	task, err := p.CreateTask(board.Actor{Name: "human"}, board.NewTask{Title: "work", Type: "feature"})
	if err != nil {
		t.Fatal(err)
	}

	out, runErr := captureStdout(t, func() error { return runPoll(root, nil) })
	if runErr != nil {
		t.Fatalf("runPoll err = %v", runErr)
	}
	if !strings.Contains(out, task.ID) || !strings.Contains(out, "review -> done") || !strings.Contains(out, "fire") || !strings.Contains(out, "abc123") {
		t.Errorf("output = %q", out)
	}

	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	if s.Tasks[task.ID].Status != "done" {
		t.Errorf("status = %s, want done", s.Tasks[task.ID].Status)
	}
}

func TestRunPollReportsAProbeErrorOnStderrAndExitsClean(t *testing.T) {
	p, root := newPollProject(t, "echo boom >&2; exit 2")
	task, err := p.CreateTask(board.Actor{Name: "human"}, board.NewTask{Title: "work", Type: "feature"})
	if err != nil {
		t.Fatal(err)
	}

	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	origStderr := os.Stderr
	os.Stderr = w
	runErr := runPoll(root, nil)
	w.Close()
	os.Stderr = origStderr
	var buf bytes.Buffer
	io.Copy(&buf, r)
	stderr := buf.String()

	if runErr != nil {
		t.Fatalf("runPoll err = %v, want a probe error reported on stderr, not a command failure", runErr)
	}
	if !strings.Contains(stderr, "exit code 2") || !strings.Contains(stderr, "boom") {
		t.Errorf("stderr = %q", stderr)
	}
	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	if s.Tasks[task.ID].Status != "review" {
		t.Error("a probe error must not move the task")
	}
}

func TestRunWaitRefusesAPollBelowTheMinimum(t *testing.T) {
	_, root := newWaitProject(t)
	t.Setenv("ACS_AGENT", "developer")
	if err := runWait(root, []string{"--poll", "10s"}); err == nil {
		t.Error("--poll below the 30s minimum must be refused")
	}
}

// TestRunWaitPollEndsTheWaitOnATriggerMove uses the real minimum --poll
// duration: [Project.Wait] runs the first trigger poll pass right away, so
// the wait ends as soon as that pass moves the task, well before a whole
// interval of minWaitPoll elapses.
func TestRunWaitPollEndsTheWaitOnATriggerMove(t *testing.T) {
	p, root := newPollProject(t, "echo abc123; exit 0")
	task, err := p.CreateTask(board.Actor{Name: "human"}, board.NewTask{Title: "work", Type: "feature"})
	if err != nil {
		t.Fatal(err)
	}
	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	after := mustEvents(t, s)[len(mustEvents(t, s))-1].Seq()

	t.Setenv("ACS_AGENT", "coordinator")
	type result struct {
		out string
		err error
	}
	done := make(chan result, 1)
	go func() {
		out, err := captureStdout(t, func() error {
			return runWait(root, []string{"--after", strconv.Itoa(after), "--poll", minWaitPoll.String(), "--settle", "0"})
		})
		done <- result{out, err}
	}()

	select {
	case r := <-done:
		if r.err != nil {
			t.Fatalf("runWait err = %v", r.err)
		}
		if !strings.Contains(r.out, task.ID) {
			t.Errorf("output = %q, want it to name %s", r.out, task.ID)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("acs wait --poll did not end when the trigger poll pass moved the task")
	}
}
