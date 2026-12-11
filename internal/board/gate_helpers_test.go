package board

import (
	"testing"
	"time"

	"github.com/ditrytus/acs/internal/eventlog"
)

// unwrap returns v, and panics when err is not nil: the test fails with the error.
func unwrap[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

// mustStale returns the two results of [Project.Stale] that tests use.
func mustStale(t testing.TB, p *Project, s *State, now time.Time) ([]StaleView, time.Time) {
	t.Helper()
	return p.Stale(s, now)
}

type eventsGate interface {
	Events() ([]eventlog.Event, error)
}

func mustEvents(t testing.TB, g eventsGate) []eventlog.Event {
	t.Helper()
	return unwrap(g.Events())
}
