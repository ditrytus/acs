package dashboard

import (
	"testing"

	"github.com/ditrytus/acs/internal/eventlog"
)

// eventsGate is what a state and a task give: the raw events, or an error.
type eventsGate interface {
	Events() ([]eventlog.Event, error)
}

func mustEvents(t testing.TB, g eventsGate) []eventlog.Event {
	t.Helper()
	events, err := g.Events()
	if err != nil {
		t.Fatal(err)
	}
	return events
}
