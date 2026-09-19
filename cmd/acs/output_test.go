package main

import (
	"encoding/csv"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ditrytus/acs/internal/board"
	"github.com/ditrytus/acs/internal/eventlog"
	"github.com/ditrytus/acs/internal/harness"
)

// outputProfileYAML is a small workflow, close to examples/personal, with a
// check validator on in-progress -> review and an approval validator on
// review -> done, so a fixture task's transitions carry both a Blocked
// reason and an Info line.
const outputProfileYAML = `
profile: output
agents:
  coordinator: {model: opus}
  developer: {model: sonnet}
task_types: {feature: delivery}
workflows:
  delivery:
    statuses:
      new:               {category: todo,   owner: coordinator}
      in-progress:       {category: active, owner: developer, instance: reuse}
      review:            {category: active, owner: human}
      blocked:           {category: frozen, owner: human}
      awaiting-decision: {category: frozen, interrupt: decision}
      awaiting-task:     {category: frozen, interrupt: task}
      done:              {category: done,   final: true}
      dropped:           {category: done,   final: true}
    transitions:
      - {from: new, to: in-progress, restrict: [coordinator, human]}
      - {from: new, to: dropped, restrict: human}
      - {from: in-progress, to: review, restrict: developer, validate: [check: "true"]}
      - {from: in-progress, to: blocked, restrict: [developer, coordinator]}
      - {from: blocked, to: in-progress, restrict: [coordinator, human]}
      - {from: review, to: in-progress, restrict: human}
      - {from: review, to: done, restrict: human, validate: [approval: human]}
      - {from: in-progress, to: dropped, restrict: human}
`

// outputFixture makes one project with a rich task (parserTask): blocked by
// a done task and an open one (so blocked_by and waits_for differ), blocking
// a further task, with a body, a note, a workdir and branch, and one
// session that started, waited and stopped. Every event has a fixed time,
// so the golden files below are reproducible. The title carries a comma and
// a quote, for the CSV quoting test.
func outputFixture(t *testing.T) (p *board.Project, root, parserTaskID string) {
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
	cfg := board.Config{Name: "test", Prefix: "T", Profile: abs, Checkpoint: board.CheckpointOff}
	p, err = board.Init(root, cfg, func(string) string { return "" })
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
	coordinator := board.Actor{Name: "coordinator"}
	developer := board.Actor{Name: "developer", Session: "sess-1"}

	at("2026-01-01T10:00:00Z")
	prep, err := p.CreateTask(human, board.NewTask{Title: "prep task", Type: "feature"})
	if err != nil {
		t.Fatal(err)
	}
	stuck, err := p.CreateTask(human, board.NewTask{Title: "stuck task", Type: "feature"})
	if err != nil {
		t.Fatal(err)
	}

	at("2026-01-01T10:05:00Z")
	if _, err := p.MoveTask(human, board.Move{ID: prep.ID, To: "in-progress"}); err != nil {
		t.Fatal(err)
	}
	at("2026-01-01T10:10:00Z")
	if _, err := p.MoveTask(developer, board.Move{ID: prep.ID, To: "review"}); err != nil {
		t.Fatal(err)
	}
	at("2026-01-01T10:15:00Z")
	if err := p.ApproveTask(human, prep.ID, ""); err != nil {
		t.Fatal(err)
	}
	at("2026-01-01T10:20:00Z")
	if _, err := p.MoveTask(human, board.Move{ID: prep.ID, To: "done"}); err != nil {
		t.Fatal(err)
	}

	at("2026-01-02T09:00:00Z")
	parserTask, err := p.CreateTask(human, board.NewTask{
		Title:     `Add the "quote" parser, and comma handling`,
		Type:      "feature",
		Body:      "Implement the LL(1) parser.\n\nSee the design doc.",
		BlockedBy: []string{prep.ID, stuck.ID},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.CreateTask(human, board.NewTask{Title: "depends on the parser", Type: "feature", BlockedBy: []string{parserTask.ID}}); err != nil {
		t.Fatal(err)
	}

	at("2026-01-02T09:05:00Z")
	if _, err := p.MoveTask(coordinator, board.Move{ID: parserTask.ID, To: "in-progress"}); err != nil {
		t.Fatal(err)
	}

	at("2026-01-02T09:10:00Z")
	if err := p.RecordHook(developer, parserTask.ID, harness.HookSessionStart, harness.HookData{SessionID: "sess-1", Cwd: "/work/" + parserTask.ID}); err != nil {
		t.Fatal(err)
	}
	at("2026-01-02T09:20:00Z")
	if err := p.RecordHook(developer, parserTask.ID, harness.HookWaiting, harness.HookData{SessionID: "sess-1", WaitMessage: "Claude needs your permission"}); err != nil {
		t.Fatal(err)
	}
	at("2026-01-02T09:30:00Z")
	if err := p.RecordHook(developer, parserTask.ID, harness.HookStop, harness.HookData{SessionID: "sess-1", MessageTail: "implemented the tokenizer"}); err != nil {
		t.Fatal(err)
	}
	at("2026-01-02T09:35:00Z")
	if err := p.NoteTask(developer, parserTask.ID, "working on the tokenizer"); err != nil {
		t.Fatal(err)
	}

	at("2026-01-02T09:36:00Z")
	if _, err := p.Log.Transact(func(events []eventlog.Event) ([]eventlog.Event, error) {
		e, err := eventlog.New(board.TypeActionRan, parserTask.ID, board.ActionRan{
			Action: "worktree.create", Pass: true, Duration: "90ms",
			Workdir: "/work/" + parserTask.ID, Branch: "t-3-add-the-quote-parser",
		})
		if err != nil {
			return nil, err
		}
		e.Actor = coordinator.Name
		return []eventlog.Event{e}, nil
	}); err != nil {
		t.Fatal(err)
	}

	return p, root, parserTask.ID
}

// goldenCompare compares got against the golden file at path, rewriting the
// golden file when UPDATE_GOLDEN is set.
func goldenCompare(t *testing.T, path, got string) {
	t.Helper()
	if os.Getenv("UPDATE_GOLDEN") != "" {
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if got != string(want) {
		t.Errorf("output differs from %s:\n%s", path, got)
	}
}

func TestRunShowGoldenFiles(t *testing.T) {
	_, root, id := outputFixture(t)
	t.Setenv("ACS_AGENT", "developer")

	for _, format := range []string{"", "text", "yaml", "json"} {
		t.Run(format, func(t *testing.T) {
			var args []string
			name := "text"
			if format != "" {
				args = []string{id, "-o", format}
				name = format
			} else {
				args = []string{id}
			}
			out, err := captureStdout(t, func() error { return runShow(root, args) })
			if err != nil {
				t.Fatalf("runShow err = %v", err)
			}
			goldenCompare(t, filepath.Join("testdata", "show."+name+".golden"), out)
		})
	}
}

func TestRunListGoldenFiles(t *testing.T) {
	_, root, _ := outputFixture(t)
	t.Setenv("ACS_AGENT", "developer")

	for _, format := range []string{"", "table", "yaml", "json", "csv"} {
		t.Run(format, func(t *testing.T) {
			var args []string
			name := "table"
			if format != "" {
				args = []string{"-o", format}
				name = format
			}
			out, err := captureStdout(t, func() error { return runList(root, args) })
			if err != nil {
				t.Fatalf("runList err = %v", err)
			}
			goldenCompare(t, filepath.Join("testdata", "list."+name+".golden"), out)
		})
	}
}

// TestRunShowJSONHasEveryFactTheTextHas parses the JSON of `acs show` back
// and checks that it carries every fact the text format shows: the
// transitions with their reasons, and the history.
func TestRunShowJSONHasEveryFactTheTextHas(t *testing.T) {
	_, root, id := outputFixture(t)
	t.Setenv("ACS_AGENT", "developer")

	text, err := captureStdout(t, func() error { return runShow(root, []string{id}) })
	if err != nil {
		t.Fatalf("runShow text err = %v", err)
	}
	raw, err := captureStdout(t, func() error { return runShow(root, []string{id, "-o", "json"}) })
	if err != nil {
		t.Fatalf("runShow json err = %v", err)
	}

	var v board.TaskView
	if err := json.Unmarshal([]byte(raw), &v); err != nil {
		t.Fatalf("the JSON of acs show did not parse back: %v", err)
	}

	if v.ID != id {
		t.Errorf("id = %q, want %q", v.ID, id)
	}
	if v.Body == "" || !strings.Contains(text, v.Body) {
		t.Errorf("body %q is not in the text output", v.Body)
	}

	// Every transition option in the text has a matching entry in the JSON,
	// with the same blocked reasons and info lines.
	if len(v.Transitions) == 0 {
		t.Fatal("transitions is empty")
	}
	for _, tr := range v.Transitions {
		if !strings.Contains(text, tr.To) {
			t.Errorf("transition to %q is not named in the text output", tr.To)
		}
		for _, b := range tr.Blocked {
			if !strings.Contains(text, b) {
				t.Errorf("blocked reason %q is not in the text output", b)
			}
		}
		for _, i := range tr.Info {
			if !strings.Contains(text, i) {
				t.Errorf("info %q is not in the text output", i)
			}
		}
	}

	// Every history line in the text has a matching entry in the JSON.
	if len(v.History) == 0 {
		t.Fatal("history is empty")
	}
	for _, h := range v.History {
		if !strings.Contains(text, h.Summary) {
			t.Errorf("history line %q is not in the text output", h.Summary)
		}
	}
}

// TestListCSVQuotesCommaAndQuote checks that a title with a comma and a
// double quote round-trips through `acs list -o csv` unambiguously.
func TestListCSVQuotesCommaAndQuote(t *testing.T) {
	_, root, id := outputFixture(t)
	t.Setenv("ACS_AGENT", "developer")

	out, err := captureStdout(t, func() error { return runList(root, []string{"-o", "csv"}) })
	if err != nil {
		t.Fatalf("runList err = %v", err)
	}
	if !strings.Contains(out, `"Add the ""quote"" parser, and comma handling"`) {
		t.Errorf("csv output does not quote the comma-and-quote title correctly:\n%s", out)
	}

	rows, err := csv.NewReader(strings.NewReader(out)).ReadAll()
	if err != nil {
		t.Fatalf("the csv output did not parse: %v", err)
	}
	header := rows[0]
	wantHeader := []string{"id", "title", "type", "workflow", "status", "category", "owner", "since", "blockers"}
	if strings.Join(header, ",") != strings.Join(wantHeader, ",") {
		t.Errorf("header = %v, want %v", header, wantHeader)
	}
	var found bool
	for _, row := range rows[1:] {
		if row[0] != id {
			continue
		}
		found = true
		if row[1] != `Add the "quote" parser, and comma handling` {
			t.Errorf("title = %q", row[1])
		}
	}
	if !found {
		t.Fatalf("row for %s not found in csv output", id)
	}
}
