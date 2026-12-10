package board

import (
	"testing"
	"time"

	"github.com/ditrytus/acs/internal/eventlog"
)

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
