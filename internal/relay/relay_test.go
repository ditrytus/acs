package relay

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ditrytus/acs/internal/board"
	_ "github.com/ditrytus/acs/internal/harness/claudecode" // registers the default harness
)

const profileYAML = `
profile: relay
agents:
  coordinator: {model: opus, watch: true}
task_types: {feature: flow}
triggers:
  merged: {probe: merged.sh}
workflows:
  flow:
    initial: review
    statuses:
      review: {category: active, owner: human, needs: "Review."}
      done:   {category: done, final: true}
    transitions:
      merged: {from: review, to: done, on: merged}
      finish: {from: review, to: done, restrict: human}
`

func project(t *testing.T) *board.Project {
	t.Helper()
	dir := t.TempDir()
	for name, text := range map[string]string{"profile.yaml": profileYAML, "merged.sh": "echo abc; exit 0"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	p, err := board.Init(dir, board.Config{Name: "test", Prefix: "T", Profile: filepath.Join(dir, "profile.yaml"), Checkpoint: board.CheckpointOff, Fixture: true}, func(string) string { return "" })
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// syncBuffer is a buffer that the relay writes while the test reads it.
type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func TestRunMovesATaskAtOnceAndRemovesItsRecord(t *testing.T) {
	p := project(t)
	task, err := p.CreateTask(board.Actor{Name: "human"}, board.NewTask{Title: "work", Type: "feature"})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	out := &syncBuffer{}
	wrote := make(chan struct{}, 1)
	done := make(chan error, 1)
	go func() {
		done <- Run(ctx, p, Options{Out: out, Errors: out, AfterWrite: func(*board.Project) error {
			wrote <- struct{}{}
			return nil
		}})
	}()

	select {
	case <-wrote:
	case <-time.After(20 * time.Second):
		t.Fatalf("no pass wrote: %s", out)
	}
	if _, live, err := p.LiveRelay(); err != nil || !live {
		t.Errorf("LiveRelay = %v, %v while it runs", live, err)
	}
	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if _, live, _ := p.LiveRelay(); live {
		t.Error("the record of the stopped relay stays")
	}
	if !strings.Contains(out.String(), task.ID+": review -> done") {
		t.Errorf("output = %s", out)
	}
	if pass, _, ok, err := p.LastPoll(); err != nil || !ok || pass.By != "acs relay" {
		t.Errorf("LastPoll = %+v, %v, %v", pass, ok, err)
	}
}
