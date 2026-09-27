package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/ditrytus/acs/internal/board"
)

// mermaidFixture makes a project for the `acs list -o mermaid` golden-file
// tests, reusing outputProfileYAML:
//
//   - base: done, and still blocks built, which is open. Kept by default.
//   - gone: dropped, and blocks nothing. Left out by default, shown with
//     --all.
//   - built: open, blocked by base. Gives the default solid edge.
//   - quoted: open, with a title over 40 characters, a quote and brackets,
//     to test cutting and escaping. Blocks nothing and is blocked by
//     nothing, so it is an isolated node.
//   - needed, waiting: waiting is in a task-kind interrupt on needed
//     (`acs ask --blocked-by`), for the dotted edge.
func mermaidFixture(t *testing.T) (root string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "profile.yaml")
	if err := os.WriteFile(path, []byte(outputProfileYAML), 0o644); err != nil {
		t.Fatal(err)
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		t.Fatal(err)
	}
	root = t.TempDir()
	cfg := board.Config{Name: "test", Prefix: "T", Profile: abs, Checkpoint: board.CheckpointOff, Fixture: true}
	p, err := board.Init(root, cfg, func(string) string { return "" })
	if err != nil {
		t.Fatal(err)
	}

	at := func(s string) {
		ts, err := time.Parse(time.RFC3339, s)
		if err != nil {
			t.Fatal(err)
		}
		p.Log.Now = func() time.Time { return ts }
	}

	human := board.Actor{Name: "human"}
	developer := board.Actor{Name: "developer"}

	at("2026-02-01T09:00:00Z")
	base, err := p.CreateTask(human, board.NewTask{Title: "Ship the base that others build on", Type: "feature"})
	if err != nil {
		t.Fatal(err)
	}
	gone, err := p.CreateTask(human, board.NewTask{Title: "Drop this idea entirely", Type: "feature"})
	if err != nil {
		t.Fatal(err)
	}

	at("2026-02-01T09:05:00Z")
	if _, err := p.MoveTask(human, board.Move{ID: base.ID, To: "in-progress"}); err != nil {
		t.Fatal(err)
	}
	if _, err := p.MoveTask(human, board.Move{ID: gone.ID, To: "dropped"}); err != nil {
		t.Fatal(err)
	}
	at("2026-02-01T09:10:00Z")
	if _, err := p.MoveTask(developer, board.Move{ID: base.ID, To: "review"}); err != nil {
		t.Fatal(err)
	}
	at("2026-02-01T09:15:00Z")
	if err := p.ApproveTask(human, base.ID, ""); err != nil {
		t.Fatal(err)
	}
	at("2026-02-01T09:20:00Z")
	if _, err := p.MoveTask(human, board.Move{ID: base.ID, To: "done"}); err != nil {
		t.Fatal(err)
	}

	at("2026-02-01T09:25:00Z")
	if _, err := p.CreateTask(human, board.NewTask{
		Title: "Build on the shipped base", Type: "feature", BlockedBy: []string{base.ID},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := p.CreateTask(human, board.NewTask{
		Title: `Support the "wiki" export [and import] pipeline`, Type: "feature",
	}); err != nil {
		t.Fatal(err)
	}
	needed, err := p.CreateTask(human, board.NewTask{Title: "Needed before the wait can continue", Type: "feature"})
	if err != nil {
		t.Fatal(err)
	}
	waiting, err := p.CreateTask(human, board.NewTask{Title: "Wait for the other task to finish", Type: "feature"})
	if err != nil {
		t.Fatal(err)
	}

	at("2026-02-01T09:30:00Z")
	if _, err := p.MoveTask(human, board.Move{ID: waiting.ID, To: "in-progress"}); err != nil {
		t.Fatal(err)
	}
	at("2026-02-01T09:35:00Z")
	if _, err := p.AskTask(developer, board.Ask{ID: waiting.ID, BlockedBy: needed.ID}); err != nil {
		t.Fatal(err)
	}

	return root
}

func TestRunListMermaidGoldenFiles(t *testing.T) {
	root := mermaidFixture(t)
	t.Setenv("ACS_AGENT", "developer")

	for _, tc := range []struct {
		name string
		args []string
	}{
		{"default", []string{"-o", "mermaid"}},
		{"all", []string{"-o", "mermaid", "--all"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out, err := captureStdout(t, func() error { return runList(root, tc.args) })
			if err != nil {
				t.Fatalf("runList err = %v", err)
			}
			goldenCompare(t, filepath.Join("testdata", "list.mermaid."+tc.name+".golden"), out)
		})
	}
}
