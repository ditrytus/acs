package dashboard

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/ditrytus/acs/internal/board"
	"github.com/ditrytus/acs/internal/eventlog"
	"github.com/ditrytus/acs/internal/harness"
)

// fixtureProfileYAML is a small workflow with everything the handler tests
// need to exercise: a check validator, an approval validator, a decision
// interrupt, blockers and a work-in-progress limit.
const fixtureProfileYAML = `
profile: dashboard
agents:
  coordinator: {model: opus}
  developer:   {model: sonnet, limit: 3}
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
      start:      {from: new, to: in-progress, restrict: [coordinator, human]}
      drop:       {from: new, to: dropped, restrict: human}
      hand-over:  {from: in-progress, to: review, restrict: developer}
      block:      {from: in-progress, to: blocked, restrict: [developer, coordinator], validate: [check: "true"]}
      unblock:    {from: blocked, to: in-progress, restrict: [coordinator, human]}
      accept:     {from: review, to: done, restrict: human, validate: [approval: human]}
      send-back:  {from: review, to: in-progress, restrict: human}
      abandon:    {from: in-progress, to: dropped, restrict: human}
`

// writeFixtureAgentProse writes the developer.md that [fixtureProfileYAML]'s
// own developer agent type needs for a real prompt composition: agent.spawn
// (ACS-140) now runs on every return from an interrupt, so even a test that
// never spawns a session on purpose can reach it, through /answer.
func writeFixtureAgentProse(t *testing.T, dir string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(dir, "agents"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "agents", "developer.md"), []byte("developer prose\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

// fixture builds one project used by every handler test: a rich task in
// review (parserID) — blocked by a done task and an open one, with a body,
// a note, a workdir and branch, a link, a session that started, waited and
// stopped, an approval, and an open assumption — and a second task waiting
// in a decision interrupt, so /api/needs-you and the open_question field
// both have something to show. Every event has a fixed time, so the golden
// files are reproducible.
func fixture(t *testing.T) (p *board.Project, root, parserID string) {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "profile.yaml")
	if err := os.WriteFile(path, []byte(fixtureProfileYAML), 0o644); err != nil {
		t.Fatal(err)
	}
	writeFixtureAgentProse(t, dir)
	// developer's in-progress is instance: reuse, and ACS-140 now runs
	// agent.spawn on every return from an interrupt; ACS_BACKEND=none keeps
	// that a trial, never a real window.
	t.Setenv("ACS_BACKEND", "none")
	abs, err := filepath.Abs(path)
	if err != nil {
		t.Fatal(err)
	}
	root = t.TempDir()
	cfg := board.Config{Name: "dashtest", Prefix: "D", Profile: abs, Checkpoint: board.CheckpointOff, Fixture: true}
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

	priority := 1
	at("2026-01-02T09:00:00Z")
	parserTask, err := p.CreateTask(human, board.NewTask{
		Title:     `Add the "quote" parser, and comma handling`,
		Type:      "feature",
		Body:      "Implement the LL(1) parser.\n\nSee the design doc.",
		BlockedBy: []string{prep.ID, stuck.ID},
		Priority:  &priority,
	})
	if err != nil {
		t.Fatal(err)
	}

	at("2026-01-02T09:05:00Z")
	if _, err := p.MoveTask(coordinator, board.Move{ID: parserTask.ID, To: "in-progress"}); err != nil {
		t.Fatal(err)
	}

	at("2026-01-02T09:10:00Z")
	if err := p.RecordHook(developer, parserTask.ID, harness.HookSessionStart, harness.HookData{SessionID: "sess-1", Cwd: root}); err != nil {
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
			Workdir: root, Branch: "d-3-add-the-quote-parser",
		})
		if err != nil {
			return nil, err
		}
		e.Actor = coordinator.Name
		return []eventlog.Event{e}, nil
	}); err != nil {
		t.Fatal(err)
	}

	at("2026-01-02T09:40:00Z")
	if err := assumeTask(p, developer, "", parserTask.ID, "assuming ASCII input, because the spec does not say otherwise"); err != nil {
		t.Fatal(err)
	}

	at("2026-01-02T09:45:00Z")
	if err := p.LinkTask(developer, parserTask.ID, "pr", "https://example.com/pr/1"); err != nil {
		t.Fatal(err)
	}

	at("2026-01-02T09:50:00Z")
	if _, err := p.MoveTask(developer, board.Move{ID: parserTask.ID, To: "review"}); err != nil {
		t.Fatal(err)
	}

	at("2026-01-02T10:00:00Z")
	ask, err := p.CreateTask(human, board.NewTask{Title: "pick the auth library", Type: "feature"})
	if err != nil {
		t.Fatal(err)
	}
	at("2026-01-02T10:05:00Z")
	if _, err := p.MoveTask(coordinator, board.Move{ID: ask.ID, To: "in-progress"}); err != nil {
		t.Fatal(err)
	}
	at("2026-01-02T10:10:00Z")
	if _, err := p.AskTask(developer, board.Ask{ID: ask.ID, Text: "Use library A or library B?"}); err != nil {
		t.Fatal(err)
	}

	return p, root, parserTask.ID
}
