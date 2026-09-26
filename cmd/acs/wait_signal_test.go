package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/ditrytus/acs/internal/board"
)

// acsWaitHelperDirEnv, when set in this test binary's own environment,
// tells [TestMain] to act as a plain `acs wait` process in the project at
// that path, instead of running the test suite.
// TestWaitRemovesItsRecordOnSIGTERM needs a real OS process to send a real
// signal to: a runWait call inside the test's own process could never
// receive a signal meant for a whole process, only the process itself can.
const acsWaitHelperDirEnv = "ACS_TEST_WAIT_HELPER_DIR"

func TestMain(m *testing.M) {
	if dir := os.Getenv(acsWaitHelperDirEnv); dir != "" {
		os.Exit(runCommand(dir, []string{"wait"}))
	}
	os.Exit(m.Run())
}

// TestWaitRemovesItsRecordOnSIGTERM covers the exit path a normal return
// from runWait cannot reach: a real `acs wait` process, killed by SIGTERM
// while it blocks in [board.Project.Wait], must still remove its own
// [board.WaitRecord] before it dies —
// TestRunWaitRecordsAndRemovesAWaitRecord already covers the same record's
// removal on a normal return.
func TestWaitRemovesItsRecordOnSIGTERM(t *testing.T) {
	_, root := newWaitProject(t)
	const session = "s-sigterm"
	recordPath := filepath.Join(root, board.PromptDir, board.WaitDir, session+".json")

	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(exe)
	cmd.Env = append(os.Environ(),
		acsWaitHelperDirEnv+"="+root,
		"ACS_AGENT=coordinator",
		"CLAUDECODE=1",
		"CLAUDE_CODE_SESSION_ID="+session,
	)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill() })

	waitUntil(t, func() bool {
		_, err := os.Stat(recordPath)
		return err == nil
	})

	if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}

	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("acs wait did not exit within 5s of SIGTERM")
	}

	if _, err := os.Stat(recordPath); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the wait record still exists after SIGTERM: err = %v", err)
	}
}
