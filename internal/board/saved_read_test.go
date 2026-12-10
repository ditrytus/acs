package board

import (
	"fmt"
	"testing"
	"time"

	"github.com/ditrytus/acs/internal/eventlog"
)

// It cannot run in parallel: its project sets variables of the process.
func TestAnAskForRawEventsUnderTheLockOfAWriteDoesNotWaitForThatLock(t *testing.T) {
	p, _ := taskInSavedState(t)
	p.fromSaved = true

	done := make(chan error, 1)
	var all, recent int
	go func() {
		_, err := p.transact(func(s *State) ([]eventlog.Event, error) {
			last, err := s.RecentEvents(1)
			if err != nil {
				return nil, err
			}
			events, err := s.Events()
			all, recent = len(events), len(last)
			return nil, err
		})
		done <- err
	}()

	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the write waits for its own lock")
	}
	if want := logCount(t, p); all != want || recent != 1 {
		t.Errorf("the write got %d events and %d recent ones, want %d and 1", all, recent, want)
	}
}

// It cannot run in parallel: it sets the variables that let this build write a
// saved state.
func TestTheCheckFindsAWrongFileThatIsFarBehindAfterItReadsTheState(t *testing.T) {
	p, id := taskInSavedState(t)
	t.Setenv(savedStateEnv, "")
	for i := range savedStateLag + 1 {
		note(t, p, id, fmt.Sprintf("a later note %d", i))
	}
	t.Setenv(savedStateEnv, "1")
	changeTitle(t, p, id)

	check, err := LoadForCheck(p.Root)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := check.State(); err != nil {
		t.Fatal(err)
	}
	rep, err := check.CheckSavedState()
	if err != nil {
		t.Fatal(err)
	}
	if rep.Err == nil {
		t.Error("the check does not report the wrong saved state: the read wrote over it")
	}
}
