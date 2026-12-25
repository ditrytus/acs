package board

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"github.com/ditrytus/acs/internal/eventlog"
)

const keptStateProfileYAML = `
profile: kept-state-test
agents:
  coordinator: {model: opus, scope: project}
  developer: {model: sonnet}
  reviewer: {model: sonnet}
task_types: {feature: delivery}
workflows:
  delivery:
    statuses:
      new:         {category: todo,   owner: coordinator}
      in-progress: {category: active, owner: developer, instance: reuse}
      in-review:   {category: active, owner: reviewer, instance: new}
      asking:      {category: frozen, owner: coordinator, interrupt: decision}
      done:        {category: done,   final: true}
    transitions:
      - {from: new, to: in-progress, restrict: coordinator, actions: [agent.spawn]}
      - {from: in-progress, to: in-review, restrict: developer, actions: [agents.close, agent.spawn]}
      - {from: in-review, to: done, restrict: reviewer}
`

func keptStateProject(t *testing.T) *Project {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "profile.yaml")
	if err := os.WriteFile(path, []byte(keptStateProfileYAML), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "agents"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, agent := range []string{"coordinator", "developer", "reviewer"} {
		if err := os.WriteFile(filepath.Join(dir, "agents", agent+".md"), []byte(agent+" prose\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	root := t.TempDir()
	cfg := Config{Name: "test", Prefix: "T", Profile: path, Checkpoint: CheckpointOff, Fixture: true, Workdir: t.TempDir()}
	p, err := Init(root, cfg, func(string) string { return "" })
	if err != nil {
		t.Fatal(err)
	}
	p.spawnBackend = NewNoneBackend()
	p.KeepState()
	return p
}

// TestTheStateAWriteKeepsIsTheFoldOfTheLog proves that, for each writer, the
// state with the appended events applied equals a fold of the whole log, so
// a render of it gives the same board.
func TestTheStateAWriteKeepsIsTheFoldOfTheLog(t *testing.T) {
	t.Parallel()
	p := keptStateProject(t)
	human, coordinator := Actor{Name: "human"}, Actor{Name: "coordinator"}
	developer, reviewer := Actor{Name: "developer"}, Actor{Name: "reviewer"}

	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	same := func(write string) {
		t.Helper()
		kept, err := p.latest()
		must(err)
		fresh, err := p.read()
		must(err)
		if !reflect.DeepEqual(kept, fresh) {
			t.Fatalf("after %s, the kept state is not the fold of the log:\n%+v\n%+v", write, kept.Tasks["T-1"], fresh.Tasks["T-1"])
		}
		must(p.Render())
		got, err := os.ReadFile(p.BoardPath())
		must(err)
		if string(got) != unwrap(p.RenderState(fresh)) {
			t.Fatalf("after %s, the board file differs from a render of the log", write)
		}
	}
	openAssumption := func() int {
		t.Helper()
		s, err := p.State()
		must(err)
		return s.Tasks["T-1"].OpenItems()[0].Seq
	}

	_, err := p.CreateTask(human, NewTask{Title: "work <&>", Type: "feature", Labels: map[string]string{"a": "b"}})
	must(err)
	same("create")
	_, err = p.EditTask(human, Edit{ID: "T-1", SetBody: true, Body: "the body"})
	must(err)
	same("edit")
	_, err = p.MoveTask(coordinator, Move{ID: "T-1", To: "in-progress"})
	must(err)
	same("move with a spawn")
	must(p.NoteTask(developer, "T-1", "seen"))
	same("note")
	must(p.LinkTask(developer, "T-1", "pr", "https://example.com/1"))
	same("link")
	must(p.ApproveTask(developer, "T-1", ""))
	same("approve")
	must(assumeTask(p, developer, "", "T-1", "first"))
	same("assume")
	must(ackTask(p, human, "T-1", []int{openAssumption()}))
	same("ack")
	must(assumeTask(p, developer, "", "T-1", "second"))
	must(rejectAssumption(p, human, "T-1", openAssumption(), "no"))
	same("reject")
	_, err = p.AskTask(developer, Ask{ID: "T-1", Text: "which?"})
	must(err)
	same("ask")
	_, err = p.AnswerTask(coordinator, Answer{ID: "T-1", Text: "that"})
	must(err)
	same("answer")
	_, err = p.MoveTask(developer, Move{ID: "T-1", To: "in-review"})
	must(err)
	same("move to another role")
	_, err = p.MoveTask(reviewer, Move{ID: "T-1", To: "done"})
	must(err)
	same("move to done")
	_, err = p.Adopt(human, "v1.2.3")
	must(err)
	same("adopt")
}

func TestAKeptStateIsReadAgainAfterAnotherProcessWrites(t *testing.T) {
	// Not parallel: it reads the process-wide decode counter of the eventlog.
	p := keptStateProject(t)
	_, err := p.CreateTask(Actor{Name: "human"}, NewTask{Title: "work", Type: "feature"})
	if err != nil {
		t.Fatal(err)
	}
	other, err := Load(p.Root)
	if err != nil {
		t.Fatal(err)
	}
	if err := other.NoteTask(Actor{Name: "human"}, "T-1", "from outside"); err != nil {
		t.Fatal(err)
	}

	before := eventlog.Decodes()
	if err := p.Render(); err != nil {
		t.Fatal(err)
	}
	if got := eventlog.Decodes() - before; got != 1 {
		t.Errorf("the render decoded the log %d times, want 1", got)
	}
	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	if got := s.Tasks["T-1"].LastNote; got != "from outside" {
		t.Errorf("last note = %q, want the note of the other process", got)
	}
}

// TestAMoveDoesNotChangeAStateThatTheProjectHandedOut proves that the actions
// of a move, which see what the earlier ones did, do it on a copy: a later
// read of the same command must not get a session closed twice.
func TestAMoveDoesNotChangeAStateThatTheProjectHandedOut(t *testing.T) {
	t.Parallel()
	p := keptStateProject(t)
	_, err := p.CreateTask(Actor{Name: "human"}, NewTask{Title: "work", Type: "feature"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.MoveTask(Actor{Name: "coordinator"}, Move{ID: "T-1", To: "in-progress"}); err != nil {
		t.Fatal(err)
	}

	held, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	before, err := p.read()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.MoveTask(Actor{Name: "developer"}, Move{ID: "T-1", To: "in-review"}); err != nil {
		t.Fatal(err)
	}
	after, err := p.read()
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(after.Tasks["T-1"].Sessions, func(s Session) bool { return s.Closed }) {
		t.Fatal("the move closed no session, so it tests nothing")
	}
	if !reflect.DeepEqual(held, before) {
		t.Errorf("the move changed the state that State returned before it:\n%+v\nwant\n%+v", held.Tasks["T-1"], before.Tasks["T-1"])
	}
}
