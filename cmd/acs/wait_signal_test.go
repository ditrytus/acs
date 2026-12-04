package main

import (
	"errors"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"sync/atomic"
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

	waitUntil(t, processDeadline, func() bool {
		_, err := os.Stat(recordPath)
		return err == nil
	})

	if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}

	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	waitUntil(t, processDeadline, func() bool {
		select {
		case <-done:
			return true
		default:
			return false
		}
	})

	// The removal can land a few milliseconds after the exit above is
	// observed, so this polls rather than checking once.
	waitUntil(t, inProcessDeadline, func() bool {
		_, err := os.Stat(recordPath)
		return errors.Is(err, os.ErrNotExist)
	})
}

// TestRemoveRecordOnSignalRemovesNothingBeforeAnyRecordExists is a check
// of one half of the reorder ACS-132 made in runWait: arm the signal
// handler before RecordWait writes a record.
//
// A signal that arrives before withRecord ever runs finds nothing
// written, and removes nothing. This test sends a real SIGTERM to this
// process. That is safe here only because
// [removeRecordOnSignalWithExit] lets the test give a fake exit function
// in place of os.Exit. TestWaitRemovesItsRecordOnSIGTERM above needs a
// full subprocess for the same reason: the production path has no fake
// exit function to use.
func TestRemoveRecordOnSignalRemovesNothingBeforeAnyRecordExists(t *testing.T) {
	exitCode := make(chan int, 1)
	_, disarm := removeRecordOnSignalWithExit(func(code int) { exitCode <- code })
	defer disarm()

	if err := syscall.Kill(os.Getpid(), syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}

	select {
	case code := <-exitCode:
		if code != 1 {
			t.Errorf("exit code = %d, want 1", code)
		}
	case <-time.After(inProcessDeadline):
		t.Fatal("the handler never ran")
	}
}

// TestRemoveRecordOnSignalWaitsForARecordStillBeingWritten is a check of
// the other, harder half of the same design. A signal can arrive the
// instant a record exists, while the write of withRecord still runs and
// before it returns a remove function. The handler must then wait for
// that remove function, not race ahead and find nothing bound.
//
// An earlier version of removeRecordOnSignal bound its remove function
// only after write returned, with no lock shared between the two steps.
// That version failed this test under load. Its own signal goroutine
// could reach os.Exit before the next step of the write ran.
func TestRemoveRecordOnSignalWaitsForARecordStillBeingWritten(t *testing.T) {
	exitCode := make(chan int, 1)
	withRecord, disarm := removeRecordOnSignalWithExit(func(code int) { exitCode <- code })
	defer disarm()

	var removed atomic.Bool
	writing := make(chan struct{})
	go func() {
		<-writing
		if err := syscall.Kill(os.Getpid(), syscall.SIGTERM); err != nil {
			t.Error(err)
		}
	}()

	_, err := withRecord(func() (func(), error) {
		close(writing)
		time.Sleep(50 * time.Millisecond)
		return func() { removed.Store(true) }, nil
	})
	if err != nil {
		t.Fatal(err)
	}

	select {
	case <-exitCode:
	case <-time.After(inProcessDeadline):
		t.Fatal("the handler never ran")
	}
	if !removed.Load() {
		t.Error("a signal landing mid-write removed nothing")
	}
}

func TestRemoveRecordOnSignalRemovesTheRecordOnSIGHUP(t *testing.T) {
	if signal.Ignored(syscall.SIGHUP) {
		t.Skip("SIGHUP is ignored in this process")
	}
	// This test watches SIGHUP too, so that a handler that does not take SIGHUP
	// fails the test and does not end the test binary.
	own := make(chan os.Signal, 1)
	signal.Notify(own, syscall.SIGHUP)
	defer signal.Stop(own)
	exitCode := make(chan int, 1)
	withRecord, disarm := removeRecordOnSignalWithExit(func(code int) { exitCode <- code })
	defer disarm()
	var removed atomic.Bool
	if _, err := withRecord(func() (func(), error) { return func() { removed.Store(true) }, nil }); err != nil {
		t.Fatal(err)
	}

	if err := syscall.Kill(os.Getpid(), syscall.SIGHUP); err != nil {
		t.Fatal(err)
	}

	select {
	case <-exitCode:
	case <-time.After(inProcessDeadline):
		t.Fatal("the handler never ran")
	}
	if !removed.Load() {
		t.Error("the hang-up removed no record")
	}
}
