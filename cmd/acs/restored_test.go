package main

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// restoredSession starts a harness session of the coordinator with its
// variables, so that its record and index entry exist, then takes the
// variables away and moves to a directory outside every board, as a
// terminal restore leaves it. It returns the board root.
func restoredSession(t *testing.T) (root, other string) {
	t.Helper()
	clearHookEnv(t)
	_, other = newWaitProject(t)
	state := t.TempDir()
	t.Setenv("XDG_STATE_HOME", state)
	_, root = newWaitProject(t)

	t.Setenv("ACS_BOARD", root)
	t.Setenv("ACS_AGENT", "coordinator")
	t.Setenv("ACS_TASK", "T-1")
	t.Setenv("CLAUDECODE", "1")
	t.Setenv("CLAUDE_CODE_SESSION_ID", "s-restored")
	stdin := `{"session_id":"s-restored","cwd":"` + root + `","hook_event_name":"SessionStart","source":"startup"}`
	if _, err := doHook("", "session-start", []byte(stdin)); err != nil {
		t.Fatal(err)
	}
	index := filepath.Join(state, "acs", "sessions")
	if err := os.MkdirAll(index, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(index, "s-restored"), []byte(root+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	t.Setenv("ACS_BOARD", "")
	t.Setenv("ACS_AGENT", "")
	t.Setenv("ACS_TASK", "")
	t.Chdir(t.TempDir())
	return root, other
}

func TestWhoamiInARestoredSessionFindsBoardAgentAndTask(t *testing.T) {
	restoredSession(t)
	out, _ := captureStdout(t, func() error {
		if code := runCommand("", []string{"whoami"}); code != 0 {
			t.Errorf("exit code = %d, want 0", code)
		}
		return nil
	})
	for _, want := range []string{"coordinator", "T-1", "the session's record"} {
		if !strings.Contains(out, want) {
			t.Errorf("stdout = %q, want it to contain %q", out, want)
		}
	}
}

func TestAVariableOrDirectoryWinsOverTheIndex(t *testing.T) {
	root, other := restoredSession(t)

	out, _ := captureStdout(t, func() error {
		runCommand(other, []string{"whoami"})
		return nil
	})
	if out != "" {
		t.Errorf("-C: stdout = %q, want a refusal: the other board has no record of the session", out)
	}

	t.Setenv("ACS_BOARD", other)
	t.Setenv("ACS_AGENT", "coordinator")
	t.Setenv("ACS_TASK", "T-9")
	out, _ = captureStdout(t, func() error {
		runCommand("", []string{"whoami"})
		return nil
	})
	if strings.Contains(out, "record") || strings.Contains(out, root) {
		t.Errorf("variables: stdout = %q, want no use of the record", out)
	}
}

func TestACommandThatNeedsNoBoardReadsNoIndex(t *testing.T) {
	restoredSession(t)
	entry := filepath.Join(os.Getenv("XDG_STATE_HOME"), "acs", "sessions", "s-restored")
	if err := os.Remove(entry); err != nil {
		t.Fatal(err)
	}
	// Reading a FIFO with no writer blocks for ever.
	if err := syscall.Mkfifo(entry, 0o600); err != nil {
		t.Fatal(err)
	}
	done := make(chan int, 1)
	go func() {
		captureStdout(t, func() error { done <- runCommand("", []string{"version"}); return nil })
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
