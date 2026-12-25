package main

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/ditrytus/acs/internal/board"
)

// newNamedProject makes a fixture board that is called name.
func newNamedProject(t *testing.T, name string) (*board.Project, string) {
	t.Helper()
	profile, err := filepath.Abs("../../examples/personal/profile.yaml")
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	cfg := board.Config{Name: name, Prefix: "T", Profile: profile, Checkpoint: board.CheckpointOff, Fixture: true}
	p, err := board.Init(root, cfg, func(string) string { return "" })
	if err != nil {
		t.Fatal(err)
	}
	return p, root
}

// restored is a board, a second board that has no record of the session,
// and the id of a session that the terminal restored.
type restored struct {
	p       *board.Project
	root    string
	other   string
	session string
}

// restoredSession starts a harness session of agent on task with its
// variables, so that the hook writes its record and its index entry. It then
// takes the variables away and moves to a directory that holds a copy of
// acs.yaml and no log, as a task worktree does after a restart.
func restoredSession(t *testing.T, agent, task string) restored {
	t.Helper()
	clearHookEnv(t)
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	t.Setenv("ACS_BACKEND", "none")
	p, root := newNamedProject(t, "alpha")
	_, other := newNamedProject(t, "beta")
	const session = "s-restored"

	t.Setenv("ACS_BOARD", root)
	t.Setenv("ACS_AGENT", agent)
	t.Setenv("ACS_TASK", task)
	t.Setenv("CLAUDECODE", "1")
	t.Setenv("CLAUDE_CODE_SESSION_ID", session)
	stdin := `{"session_id":"` + session + `","cwd":"` + root + `","hook_event_name":"SessionStart","source":"startup"}`
	if _, err := doHook("", "session-start", []byte(stdin)); err != nil {
		t.Fatal(err)
	}

	t.Setenv("ACS_BOARD", "")
	t.Setenv("ACS_AGENT", "")
	t.Setenv("ACS_TASK", "")
	worktree := t.TempDir()
	config, err := os.ReadFile(filepath.Join(root, "acs.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(worktree, "acs.yaml"), config, 0o644); err != nil {
		t.Fatal(err)
	}
	t.Chdir(worktree)
	return restored{p: p, root: root, other: other, session: session}
}

// run1 runs one command with dir as its -C value ("" for none) and returns
// its exit code, stdout and stderr.
func run1(t *testing.T, dir string, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	stderr, _ = captureStderr(t, func() error {
		stdout, _ = captureStdout(t, func() error {
			code = runCommand(dir, args)
			return nil
		})
		return nil
	})
	return code, stdout, stderr
}

func TestWhoamiInARestoredSessionFindsBoardAgentAndTask(t *testing.T) {
	restoredSession(t, "coordinator", "T-1")
	code, out, errOut := run1(t, "", "whoami")
	if code != 0 {
		t.Fatalf("exit code = %d, stderr = %q, want 0", code, errOut)
	}
	for _, want := range []string{"coordinator", "task T-1", "project alpha", "agent and task from the session's record"} {
		if !strings.Contains(out, want) {
			t.Errorf("stdout = %q, want it to contain %q", out, want)
		}
	}
}

func TestWhoamiWithOnlyTheAgentSetNamesTheRecordsTask(t *testing.T) {
	restoredSession(t, "coordinator", "T-1")
	t.Setenv("ACS_AGENT", "coordinator")
	code, out, errOut := run1(t, "", "whoami")
	if code != 0 {
		t.Fatalf("exit code = %d, stderr = %q, want 0", code, errOut)
	}
	for _, want := range []string{"coordinator", "task T-1", "project alpha", "(task from the session's record)"} {
		if !strings.Contains(out, want) {
			t.Errorf("stdout = %q, want it to contain %q", out, want)
		}
	}
}

func TestACTaskVariableWinsOverTheRecordsTask(t *testing.T) {
	restoredSession(t, "coordinator", "T-1")
	t.Setenv("ACS_TASK", "B-9")
	code, out, _ := run1(t, "", "whoami")
	if code != 0 || !strings.Contains(out, "task B-9") || strings.Contains(out, "T-1") || !strings.Contains(out, "task from ACS_TASK") {
		t.Errorf("exit code = %d, stdout = %q, want the task B-9 from ACS_TASK", code, out)
	}
}

func TestAVariableOrADirectoryWinsOverTheIndex(t *testing.T) {
	r := restoredSession(t, "coordinator", "T-1")

	if code, out, _ := run1(t, r.other, "whoami"); code == 0 || out != "" {
		t.Errorf("-C: exit code = %d, stdout = %q, want a refusal: the other board has no record of the session", code, out)
	}
	if code, out, _ := run1(t, r.other, "list"); code != 0 || strings.Contains(out, "alpha") {
		t.Errorf("-C list: exit code = %d, stdout = %q, want the other board's list", code, out)
	}

	t.Setenv("ACS_BOARD", r.other)
	t.Setenv("ACS_AGENT", "coordinator")
	code, out, errOut := run1(t, "", "whoami")
	if code != 0 || !strings.Contains(out, "project beta") || strings.Contains(out, "record") {
		t.Errorf("ACS_BOARD: exit code = %d, stdout = %q, stderr = %q, want coordinator on project beta", code, out, errOut)
	}
	t.Setenv("ACS_AGENT", "")
	if code, _, _ := run1(t, "", "whoami"); code == 0 {
		t.Error("ACS_BOARD without ACS_AGENT: exit code 0, want a refusal: the board has no record of the session")
	}
}

func TestARestoredSessionWithNoRecordIsNeverTheHuman(t *testing.T) {
	restoredSession(t, "coordinator", "T-1")
	t.Setenv("CLAUDE_CODE_SESSION_ID", "s-unknown")
	index := filepath.Join(os.Getenv("XDG_STATE_HOME"), "acs", "sessions")
	root, err := os.ReadFile(filepath.Join(index, "s-restored"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(index, "s-unknown"), root, 0o644); err != nil {
		t.Fatal(err)
	}
	code, out, errOut := run1(t, "", "whoami")
	if code == 0 || out != "" || !strings.Contains(errOut, "ACS_AGENT is not set") {
		t.Errorf("exit code = %d, stdout = %q, stderr = %q, want the refusal for a session with no record", code, out, errOut)
	}
}

func TestShowAndListInARestoredSessionKnowTheActor(t *testing.T) {
	r := restoredSession(t, "coordinator", "T-1")
	task, err := r.p.CreateTask(board.Actor{Name: "human"}, board.NewTask{Title: "work", Type: "feature"})
	if err != nil {
		t.Fatal(err)
	}
	if code, out, errOut := run1(t, "", "show", task.ID); code != 0 || !strings.Contains(out, "transitions for coordinator") {
		t.Errorf("show: exit code = %d, stdout = %q, stderr = %q, want the transitions for the coordinator", code, out, errOut)
	}
	if code, out, errOut := run1(t, "", "list", "-o", "json"); code != 0 || !strings.Contains(out, `"transitions"`) {
		t.Errorf("list: exit code = %d, stdout = %q, stderr = %q, want the transitions in the list", code, out, errOut)
	}
}

func TestShowWithNoIDTakesTheTaskOfTheRecord(t *testing.T) {
	r := restoredSession(t, "developer", "T-1")
	human := board.Actor{Name: "human"}
	for _, title := range []string{"first", "second"} {
		if _, err := r.p.CreateTask(human, board.NewTask{Title: title, Type: "feature"}); err != nil {
			t.Fatal(err)
		}
	}
	if code, out, errOut := run1(t, "", "show"); code != 0 || !strings.Contains(out, "T-1  first") {
		t.Errorf("record: exit code = %d, stdout = %q, stderr = %q, want task T-1", code, out, errOut)
	}
	t.Setenv("ACS_TASK", "T-2")
	if code, out, errOut := run1(t, "", "show"); code != 0 || !strings.Contains(out, "T-2  second") {
		t.Errorf("ACS_TASK: exit code = %d, stdout = %q, stderr = %q, want task T-2", code, out, errOut)
	}
	if code, out, _ := run1(t, "", "show", "T-2"); code != 0 || !strings.Contains(out, "T-2  second") {
		t.Errorf("ID: exit code = %d, stdout = %q, want task T-2", code, out)
	}
}

func TestShowWithNoIDAndNoTaskFailsWithTheUsage(t *testing.T) {
	clearHookEnv(t)
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	_, root := newNamedProject(t, "alpha")
	t.Setenv("ACS_BOARD", root)
	t.Setenv("ACS_AGENT", "coordinator")
	code, out, errOut := run1(t, "", "show")
	if code == 0 || out != "" || !strings.Contains(errOut, "usage: acs show [ID]") {
		t.Errorf("exit code = %d, stdout = %q, stderr = %q, want the usage line", code, out, errOut)
	}
}

func TestWithdrawInARestoredSessionTakesTheTaskOfTheRecord(t *testing.T) {
	r := restoredSession(t, "developer", "T-2")
	human, developer := board.Actor{Name: "human"}, board.Actor{Name: "developer"}
	task, err := r.p.CreateTask(human, board.NewTask{Title: "work", Type: "feature"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.p.MoveTask(human, board.Move{ID: task.ID, To: "in-progress"}); err != nil {
		t.Fatal(err)
	}
	if err := assumeTask(r.p, developer, "", task.ID, "a default"); err != nil {
		t.Fatal(err)
	}
	state, err := r.p.State()
	if err != nil {
		t.Fatal(err)
	}
	var seq string
	for _, e := range mustEvents(t, state) {
		if e.ShortType() == board.TypeItemOpened {
			seq = e.Sequence
		}
	}
	code, _, errOut := run1(t, "", "withdraw", task.ID, seq, "no longer holds")
	if code == 0 || !strings.Contains(errOut, "developer on T-2") {
		t.Errorf("exit code = %d, stderr = %q, want a refusal that names the record's task T-2", code, errOut)
	}
	t.Setenv("ACS_TASK", task.ID)
	if code, _, errOut := run1(t, "", "withdraw", task.ID, seq, "no longer holds"); code != 0 {
		t.Errorf("with ACS_TASK: exit code = %d, stderr = %q, want 0", code, errOut)
	}
}

func TestACommandThatNeedsNoBoardReadsNoIndex(t *testing.T) {
	restoredSession(t, "coordinator", "T-1")
	entry := filepath.Join(os.Getenv("XDG_STATE_HOME"), "acs", "sessions", "s-restored")
	if err := os.Remove(entry); err != nil {
		t.Fatal(err)
	}
	// Reading a FIFO that has no writer blocks for ever.
	if err := syscall.Mkfifo(entry, 0o600); err != nil {
		t.Fatal(err)
	}
	done := make(chan int, 1)
	go func() {
		code, _, _ := run1(t, "", "version")
		done <- code
	}()
	select {
	case code := <-done:
		if code != 0 {
			t.Errorf("exit code = %d, want 0", code)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("acs version read the session index")
	}
}
