package dashboard

import (
	"testing"
	"time"
)

func TestNewHubDefaultsToAOneSecondInterval(t *testing.T) {
	p, _, _ := fixture(t)
	h, err := newHub(p)
	if err != nil {
		t.Fatal(err)
	}
	if h.interval != time.Second {
		t.Errorf("interval = %s, want 1s (the design's own bound: at most 1 second)", h.interval)
	}
}

func TestHubRefreshServesTheCacheUntilTheLogChanges(t *testing.T) {
	p, _, id := fixture(t)
	h, err := newHub(p)
	if err != nil {
		t.Fatal(err)
	}
	st1, from1, err := h.refresh()
	if err != nil {
		t.Fatal(err)
	}
	st2, from2, err := h.refresh()
	if err != nil {
		t.Fatal(err)
	}
	if st1 != st2 {
		t.Error("refresh must return the same cached *State when the log has not changed")
	}
	if from2 != len(st2.Events) {
		t.Errorf("from = %d, want the event count (%d) when nothing is new", from2, len(st2.Events))
	}
	_ = from1

	if err := p.NoteTask(human, id, "a change the hub must notice"); err != nil {
		t.Fatal(err)
	}
	st3, from3, err := h.refresh()
	if err != nil {
		t.Fatal(err)
	}
	if st3 == st2 {
		t.Error("refresh must reload after the log file changes")
	}
	if from3 != len(st2.Events) {
		t.Errorf("from = %d, want the previous event count (%d)", from3, len(st2.Events))
	}
	if len(st3.Events) != from3+1 {
		t.Errorf("the new state must have exactly one more event, got %d more", len(st3.Events)-from3)
	}
}
