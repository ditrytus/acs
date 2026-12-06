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
	cfg := board.Config{Name: "test", Prefix: "T", Profile: abs, Checkpoint: board.CheckpointOff, Fixture: true}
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
	wantHeader := []string{"id", "priority", "title", "type", "workflow", "status", "category", "owner", "since", "blockers"}
	if strings.Join(header, ",") != strings.Join(wantHeader, ",") {
		t.Errorf("header = %v, want %v", header, wantHeader)
	}
	var found bool
	for _, row := range rows[1:] {
		if row[0] != id {
			continue
		}
		found = true
		if row[2] != `Add the "quote" parser, and comma handling` {
			t.Errorf("title = %q", row[2])
		}
	}
	if !found {
		t.Fatalf("row for %s not found in csv output", id)
	}
}

// mustListJSON runs `acs list -o json` with args and parses the result back,
// the same way a script would.
func mustListJSON(t *testing.T, root string, args []string) []board.TaskView {
	t.Helper()
	out, err := captureStdout(t, func() error { return runList(root, append([]string{"-o", "json"}, args...)) })
	if err != nil {
		t.Fatalf("runList err = %v", err)
	}
	var views []board.TaskView
	if err := json.Unmarshal([]byte(out), &views); err != nil {
		t.Fatalf("runList -o json did not parse: %v\n%s", err, out)
	}
	return views
}

// viewByTitle returns the view whose title is title, so a test can find a
// task from [outputFixture] without depending on its assigned ID.
func viewByTitle(views []board.TaskView, title string) board.TaskView {
	for _, v := range views {
		if v.Title == title {
			return v
		}
	}
	return board.TaskView{}
}

func containsID(views []board.TaskView, id string) bool {
	for _, v := range views {
		if v.ID == id {
			return true
		}
	}
	return false
}

// TestRunListWhereFiltersEveryFormat checks that --where applies before the
// format: table, yaml, json and csv all narrow to the same tasks.
func TestRunListWhereFiltersEveryFormat(t *testing.T) {
	_, root, parserID := outputFixture(t)
	t.Setenv("ACS_AGENT", "developer")

	for _, format := range []string{"table", "yaml", "json", "csv"} {
		t.Run(format, func(t *testing.T) {
			out, err := captureStdout(t, func() error {
				return runList(root, []string{"-o", format, "--where", "status=in-progress"})
			})
			if err != nil {
				t.Fatalf("runList err = %v", err)
			}
			if !strings.Contains(out, parserID) {
				t.Errorf("%s output does not contain %s:\n%s", format, parserID, out)
			}
			if strings.Contains(out, "stuck task") {
				t.Errorf("%s output must not contain a task with a different status:\n%s", format, out)
			}
		})
	}
}

// TestRunListStatusShortcutSameAsWhere checks that --status is the same as
// --where status=VALUE.
func TestRunListStatusShortcutSameAsWhere(t *testing.T) {
	_, root, _ := outputFixture(t)
	t.Setenv("ACS_AGENT", "developer")

	where := mustListJSON(t, root, []string{"--where", "status=in-progress"})
	short := mustListJSON(t, root, []string{"--status", "in-progress"})
	if len(where) != len(short) || len(where) == 0 {
		t.Fatalf("--status and --where status= gave different results: %d vs %d", len(short), len(where))
	}
	for i := range where {
		if where[i].ID != short[i].ID {
			t.Errorf("result %d: %s vs %s", i, where[i].ID, short[i].ID)
		}
	}
}

// TestRunListWhereCombinesWithAND checks that two --where flags both must
// match: a second, narrower filter excludes a task that the first alone
// would have kept.
func TestRunListWhereCombinesWithAND(t *testing.T) {
	_, root, parserID := outputFixture(t)
	t.Setenv("ACS_AGENT", "developer")

	all := mustListJSON(t, root, nil)
	depends := viewByTitle(all, "depends on the parser")
	stuck := viewByTitle(all, "stuck task")

	narrowed := mustListJSON(t, root, []string{"--where", "status=new", "--where", "blocked_by=" + parserID})
	if !containsID(narrowed, depends.ID) {
		t.Errorf("status=new AND blocked_by=%s must keep %s", parserID, depends.ID)
	}
	if containsID(narrowed, stuck.ID) {
		t.Errorf("status=new AND blocked_by=%s must drop %s, which has no blockers", parserID, stuck.ID)
	}
}

// TestRunListWhereValueCommaIsOR checks that a comma inside a --where value
// is an OR across the listed values.
func TestRunListWhereValueCommaIsOR(t *testing.T) {
	_, root, parserID := outputFixture(t)
	t.Setenv("ACS_AGENT", "developer")

	views := mustListJSON(t, root, []string{"--where", "status=done,new"})
	if containsID(views, parserID) {
		t.Errorf("status=done,new must not keep the in-progress task %s", parserID)
	}
	all := mustListJSON(t, root, nil)
	for _, v := range all {
		if v.ID == parserID {
			continue
		}
		if !containsID(views, v.ID) {
			t.Errorf("status=done,new must keep %s (status %s)", v.ID, v.Status)
		}
	}
}

// TestRunListWhereOpenBlockers checks the derived open_blockers key: true
// for a task with at least one blocker that is not done yet.
func TestRunListWhereOpenBlockers(t *testing.T) {
	_, root, parserID := outputFixture(t)
	t.Setenv("ACS_AGENT", "developer")

	all := mustListJSON(t, root, nil)
	depends := viewByTitle(all, "depends on the parser")
	prep := viewByTitle(all, "prep task")
	stuck := viewByTitle(all, "stuck task")

	open := mustListJSON(t, root, []string{"--where", "open_blockers=true"})
	if !containsID(open, parserID) || !containsID(open, depends.ID) {
		t.Errorf("open_blockers=true must keep %s and %s: %v", parserID, depends.ID, open)
	}
	if containsID(open, prep.ID) || containsID(open, stuck.ID) {
		t.Errorf("open_blockers=true must drop %s and %s, which have no blockers: %v", prep.ID, stuck.ID, open)
	}
}

// TestRunListWhereHasLink checks has_link end to end, against a link that
// acs link records.
func TestRunListWhereHasLink(t *testing.T) {
	p, root, parserID := outputFixture(t)
	t.Setenv("ACS_AGENT", "developer")
	if err := p.LinkTask(board.Actor{Name: "developer"}, parserID, "pr", "https://example.com/pr/1"); err != nil {
		t.Fatal(err)
	}

	all := mustListJSON(t, root, nil)
	linked := mustListJSON(t, root, []string{"--where", "has_link=pr"})
	unlinked := mustListJSON(t, root, []string{"--where", "has_link!=pr"})
	if !containsID(linked, parserID) || len(linked) != 1 {
		t.Errorf("has_link=pr must keep only %s: %v", parserID, linked)
	}
	if containsID(unlinked, parserID) || len(unlinked) != len(all)-1 {
		t.Errorf("has_link!=pr must drop %s and keep the rest: %v", parserID, unlinked)
	}
}

// TestRunListWhereUnknownKeyIsAnError checks that an unrecognized --where
// key is refused, naming the known keys.
func TestRunListWhereUnknownKeyIsAnError(t *testing.T) {
	_, root, _ := outputFixture(t)
	t.Setenv("ACS_AGENT", "developer")

	_, err := captureStdout(t, func() error { return runList(root, []string{"--where", "nope=1"}) })
	if err == nil || !strings.Contains(err.Error(), "unknown key") {
		t.Fatalf("runList err = %v, want an unknown key error", err)
	}
}

// TestRunListWhereEmptyResultPerFormat checks the empty-result shape of
// each format: an empty list for yaml, json and csv (csv: the header row
// only), and "no tasks match" for the table. The exit code is 0 either way.
func TestRunListWhereEmptyResultPerFormat(t *testing.T) {
	_, root, _ := outputFixture(t)
	t.Setenv("ACS_AGENT", "developer")

	cases := map[string]string{
		"table": "no tasks match\n",
		"yaml":  "[]\n",
		"json":  "[]\n",
	}
	for format, want := range cases {
		t.Run(format, func(t *testing.T) {
			out, err := captureStdout(t, func() error {
				return runList(root, []string{"-o", format, "--where", "status=blocked"})
			})
			if err != nil {
				t.Fatalf("runList err = %v", err)
			}
			if out != want {
				t.Errorf("output = %q, want %q", out, want)
			}
		})
	}

	out, err := captureStdout(t, func() error {
		return runList(root, []string{"-o", "csv", "--where", "status=blocked"})
	})
	if err != nil {
		t.Fatalf("runList err = %v", err)
	}
	rows, err := csv.NewReader(strings.NewReader(out)).ReadAll()
	if err != nil {
		t.Fatalf("csv did not parse: %v", err)
	}
	if len(rows) != 1 {
		t.Errorf("csv rows = %v, want the header row only", rows)
	}
}

func TestShowSaysWhatTheSessionWaitsForOnce(t *testing.T) {
	p, _, parserID := outputFixture(t)
	developer := board.Actor{Name: "developer", Session: "sess-2"}
	p.Log.Now = func() time.Time { return time.Date(2026, 1, 3, 9, 0, 0, 0, time.UTC) }
	if err := p.RecordHook(developer, parserID, harness.HookPermissionRequest, harness.HookData{SessionID: "sess-2", ToolName: "Bash", WaitKind: harness.WaitPermission}); err != nil {
		t.Fatal(err)
	}

	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	task, _ := s.Task(parserID)
	got, err := showSessionsSection(p, s, task, painter(false))
	if err != nil {
		t.Fatal(err)
	}
	if want := "waits for a permission to use Bash in its window, since 2026-01-03 09:00Z\n"; !strings.Contains(got, want) {
		t.Errorf("show =\n%s\nwant the line %q", got, want)
	}
}
