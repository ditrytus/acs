package main

import (
	"os"
	"testing"
	"time"
)

// stopRelay runs [stopOnSignal] for a pass that does not end, and returns the
// channel of its signals and the channel that closes when it gives up.
func stopRelay(t *testing.T, grace time.Duration) (chan os.Signal, chan struct{}) {
	t.Helper()
	sigs, ended, abandoned := make(chan os.Signal, 2), make(chan struct{}), make(chan struct{})
	t.Cleanup(func() { close(ended) })
	go stopOnSignal(sigs, ended, grace, func() { select {} }, func() { close(abandoned) })
	return sigs, abandoned
}

func TestASecondSignalEndsARelayThatDoesNotStop(t *testing.T) {
	sigs, abandoned := stopRelay(t, time.Hour)
	sigs <- os.Interrupt
	sigs <- os.Interrupt
	select {
	case <-abandoned:
	case <-time.After(10 * time.Second):
		t.Fatal("the second signal did not end it")
	}
}

func TestARelayThatDoesNotStopEndsAfterTheGrace(t *testing.T) {
	sigs, abandoned := stopRelay(t, time.Millisecond)
	sigs <- os.Interrupt
	select {
	case <-abandoned:
	case <-time.After(10 * time.Second):
		t.Fatal("it did not end")
	}
}
