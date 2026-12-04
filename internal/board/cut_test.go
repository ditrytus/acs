package board

import (
	"errors"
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
