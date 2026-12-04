package board

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// startStoppable runs script with s and returns, once the script wrote it, the
// process group of the command and the channel of its error.
func startStoppable(t *testing.T, s *stopper, script string) (int, <-chan error) {
	t.Helper()
	pidFile := filepath.Join(t.TempDir(), "pid")
	cmd := exec.CommandContext(context.Background(), "sh", "-c", script+"\necho $$ >'"+pidFile+".new'; mv '"+pidFile+".new' '"+pidFile+"'; sleep 60")
	done := make(chan error, 1)
	go func() { done <- s.runStoppable(cmd) }()
	for deadline := time.Now().Add(20 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		if data, err := os.ReadFile(pidFile); err == nil {
			pgid, err := strconv.Atoi(strings.TrimSpace(string(data)))
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = syscall.Kill(-pgid, syscall.SIGKILL) })
			return pgid, done
		}
	}
	t.Fatal("the command never started")
	return 0, nil
}

func wantStopped(t *testing.T, pgid int, done <-chan error) {
	t.Helper()
	select {
	case err := <-done:
		if !errors.Is(err, ErrInterrupted) {
			t.Errorf("error = %v, want ErrInterrupted", err)
		}
	case <-time.After(checkKillDelay + 20*time.Second):
		t.Fatal("the command did not end")
	}
	deadline := time.Now().Add(5 * time.Second)
	for syscall.Kill(-pgid, 0) == nil {
		if time.Now().After(deadline) {
			t.Fatal("a process of the group is left")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// A signal reaches every watch of the process, so this test is not parallel:
// no other test then runs a command.
func TestStopperStopsTheGroupOnASignal(t *testing.T) {
	if signal.Ignored(syscall.SIGHUP) {
		t.Skip("SIGHUP is ignored in this process")
	}
	s := newStopper()
	pgid, done := startStoppable(t, s, "")
	if err := syscall.Kill(os.Getpid(), syscall.SIGHUP); err != nil {
		t.Fatal(err)
	}
	wantStopped(t, pgid, done)
	if s.by != syscall.SIGHUP {
		t.Errorf("stopped by %v, want SIGHUP", s.by)
	}
}

func TestStopperKillsAGroupThatIgnoresTheRequest(t *testing.T) {
	t.Parallel()
	s := newStopper()
	pgid, done := startStoppable(t, s, "trap '' TERM")
	start := time.Now()
	s.interrupt(nil)
	wantStopped(t, pgid, done)
	if took := time.Since(start); took < checkKillDelay {
		t.Errorf("killed after %s, want at least %s", took, checkKillDelay)
	}
}

func TestStopperStopsCommandsThatRunAtOnce(t *testing.T) {
	t.Parallel()
	s := newStopper()
	groups := map[int]<-chan error{}
	for range maxProbesAtOnce {
		pgid, done := startStoppable(t, s, "")
		groups[pgid] = done
	}
	s.stopAll()
	for pgid, done := range groups {
		if syscall.Kill(-pgid, 0) == nil {
			t.Errorf("group %d is left after stopAll returned", pgid)
		}
		wantStopped(t, pgid, done)
	}
}

func TestStopperStartsNoCommandAfterAStop(t *testing.T) {
	t.Parallel()
	s := newStopper()
	s.interrupt(nil)
	ran := filepath.Join(t.TempDir(), "ran")
	err := s.runStoppable(exec.CommandContext(context.Background(), "touch", ran))
	if !errors.Is(err, ErrInterrupted) {
		t.Errorf("error = %v, want ErrInterrupted", err)
	}
	if _, err := os.Stat(ran); !errors.Is(err, os.ErrNotExist) {
		t.Error("the command ran")
	}
}
