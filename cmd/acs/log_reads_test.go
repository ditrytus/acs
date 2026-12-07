package main

import (
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/ditrytus/acs/internal/board"
	"github.com/ditrytus/acs/internal/eventlog"
)

const logReadsProfileYAML = `
profile: log-reads-test
agents:
  coordinator: {model: opus, scope: project}
  developer: {model: sonnet}
task_types: {feature: delivery}
workflows:
  delivery:
    statuses:
      new:         {category: todo,   owner: coordinator}
      in-progress: {category: active, owner: developer, instance: reuse}
      asking:      {category: frozen, owner: coordinator, interrupt: decision}
      done:        {category: done,   final: true}
    transitions:
      - {from: new, to: in-progress, restrict: coordinator}
      - {from: in-progress, to: done, restrict: developer}
`

// logReadsProject makes a project in a git repository that keeps local
// checkpoints, with task T-1 in progress and a live developer session, and
// returns its root.
func logReadsProject(t *testing.T) string {
	t.Helper()
	clearHookEnv(t)
	dir := t.TempDir()
	path := filepath.Join(dir, "profile.yaml")
	writeStaleCLIText(t, path, logReadsProfileYAML)
	writeStaleCLIText(t, filepath.Join(dir, "agents", "developer.md"), "developer prose\n")
	writeStaleCLIText(t, filepath.Join(dir, "agents", "coordinator.md"), "coordinator prose\n")

	root := t.TempDir()
	if out, err := exec.Command("git", "-C", root, "init", "-q").CombinedOutput(); err != nil {
		t.Fatalf("git init: %v: %s", err, out)
	}
	for _, kv := range [][2]string{
		{"GIT_AUTHOR_NAME", "t"}, {"GIT_AUTHOR_EMAIL", "t@example.com"},
		{"GIT_COMMITTER_NAME", "t"}, {"GIT_COMMITTER_EMAIL", "t@example.com"},
	} {
		t.Setenv(kv[0], kv[1])
	}
	cfg := board.Config{Name: "test", Prefix: "T", Profile: path, Checkpoint: board.CheckpointLocal, Fixture: true}
	p, err := board.Init(root, cfg, func(string) string { return "" })
	if err != nil {
		t.Fatal(err)
	}
	task, err := p.CreateTask(board.Actor{Name: "human"}, board.NewTask{Title: "work", Type: "feature"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.MoveTask(board.Actor{Name: "coordinator"}, board.Move{ID: task.ID, To: "in-progress"}); err != nil {
		t.Fatal(err)
	}
	s := stateOf(t, root)
	if _, err := p.Spawn(t.Context(), board.Actor{Name: "developer"}, board.NewNoneBackend(), s.Tasks[task.ID], t.TempDir(), "", false); err != nil {
		t.Fatal(err)
	}
	t.Setenv("ACS_BOARD", root)
	t.Setenv("ACS_BACKEND", "none")
	return root
}

// asSession makes the following commands those of a session of agent whose
// prompt hash is out of date, so that both notices read the state.
func asSession(t *testing.T, agent string) {
	t.Helper()
	t.Setenv("ACS_AGENT", agent)
	t.Setenv("ACS_TASK", "T-1")
	t.Setenv("ACS_PROMPT_HASH", "out-of-date")
	t.Setenv("ACS_PROMPT_FILE", filepath.Join(t.TempDir(), "prompt.md"))
}

// asHuman makes the following commands those of the human.
func asHuman(t *testing.T) {
	t.Helper()
	for _, name := range []string{"ACS_AGENT", "ACS_TASK", "ACS_PROMPT_HASH", "ACS_PROMPT_FILE", "CLAUDECODE"} {
		t.Setenv(name, "")
	}
}

// countOf runs the command args, which must succeed, and returns how much it
// added to counter.
func countOf(t *testing.T, root string, counter func() int64, args ...string) int64 {
	t.Helper()
	var code int
	before := counter()
	stderr, _ := captureStderr(t, func() error {
		captureStdout(t, func() error {
			code = runCommand(root, args)
			return nil
		})
		return nil
	})
	if code != 0 {
		t.Fatalf("acs %v: exit code = %d: %s", args, code, stderr)
	}
	return counter() - before
}

func TestAWriteWithNoCheckpointDecodesTheLogOnce(t *testing.T) {
	root := logReadsProject(t)
	check := func(args ...string) {
		t.Helper()
		if got := countOf(t, root, eventlog.Decodes, args...); got != 1 {
			t.Errorf("acs %s decoded the whole log %d times, want 1", args[0], got)
		}
	}

	asSession(t, "developer")
	check("note", "T-1", "seen")
	check("link", "T-1", "pr", "https://example.com/1")
	check("approve", "T-1")
	check("assume", "T-1", "first")
	check("assume", "T-1", "second")
	s := stateOf(t, root)
	open := s.Tasks["T-1"].OpenAssumptions()

	asHuman(t)
	check("ack", "T-1", strconv.Itoa(open[0].Seq))
	check("reject", "T-1", strconv.Itoa(open[1].Seq), "no")
}

func TestAWriteWithACheckpointDecodesTheLogAFixedNumberOfTimes(t *testing.T) {
	root := logReadsProject(t)
	// The first checkpoint of a project has no previous one, so it validates
	// the whole log, which counts as one read. Each later checkpoint validates
	// only the lines after the last one, so want is the reads of the command.
	check := func(want int64, args ...string) {
		t.Helper()
		if got := countOf(t, root, eventlog.Decodes, args...); got != want {
			t.Errorf("acs %s decoded the whole log %d times, want %d", args[0], got, want)
		}
	}

	asSession(t, "developer")
	check(2, "create", "another")
	check(1, "edit", "T-1", "--title", "better work")
	check(1, "ask", "T-1", "which one?")
	asSession(t, "coordinator")
	check(2, "answer", "T-1", "that one")
	asSession(t, "developer")
	check(2, "move", "T-1", "done")
}

// stateOf returns the state of the board at root.
func stateOf(t *testing.T, root string) *board.State {
	t.Helper()
	p, err := board.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	return s
}
