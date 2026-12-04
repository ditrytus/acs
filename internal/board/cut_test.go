package board

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestMoveCountsTheWaitThatItsCheckReports(t *testing.T) {
	t.Parallel()
	p := checkProject(t, `echo 3 >"$ACS_CHECK_WAIT_FILE"`)
	task := mustCreate(t, p, "work")
	cut := NewCut()

	if _, err := p.MoveTask(coordinator, Move{ID: task.ID, To: "done", Cut: cut}); err != nil {
		t.Fatal(err)
	}
	if got := cut.Waited(); got != 3*time.Second {
		t.Errorf("Waited() = %v, want 3s", got)
	}
}

func TestCutStopsTheCheckThatRuns(t *testing.T) {
	t.Parallel()
	started := filepath.Join(t.TempDir(), "pid")
	p := checkProject(t, "echo $$ >"+started+".tmp && mv "+started+".tmp "+started+" && sleep 60")
	task := mustCreate(t, p, "work")
	cut := NewCut()
	moved := make(chan error, 1)
	go func() {
		_, err := p.MoveTask(coordinator, Move{ID: task.ID, To: "done", Cut: cut})
		moved <- err
	}()
	var raw []byte
	for deadline := time.Now().Add(20 * time.Second); raw == nil; time.Sleep(10 * time.Millisecond) {
		raw, _ = os.ReadFile(started)
		if time.Now().After(deadline) {
			t.Fatal("the check did not start")
		}
	}
	pgid, err := strconv.Atoi(strings.TrimSpace(string(raw)))
	if err != nil {
		t.Fatal(err)
	}

	cut.Stop()

	select {
	case err := <-moved:
		if !errors.Is(err, ErrInterrupted) {
			t.Errorf("err = %v, want ErrInterrupted", err)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("the cut did not stop the check")
	}
	if err := syscall.Kill(-pgid, 0); err != syscall.ESRCH {
		t.Errorf("signal 0 to the group of the check = %v, want no such process", err)
	}
}

func TestMoveWithAStoppedCutStartsNoCheck(t *testing.T) {
	t.Parallel()
	p := checkProject(t, "true")
	task := mustCreate(t, p, "work")
	cut := NewCut()
	cut.Stop()

	_, err := p.MoveTask(coordinator, Move{ID: task.ID, To: "done", Cut: cut})

	if !errors.Is(err, ErrInterrupted) {
		t.Fatalf("err = %v, want ErrInterrupted", err)
	}
	if _, err := p.MoveTask(coordinator, Move{ID: task.ID, To: "done"}); err != nil {
		t.Errorf("a later move = %v, want it to run its check", err)
	}
}
