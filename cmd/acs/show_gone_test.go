package main

import (
	"testing"

	"github.com/ditrytus/acs/internal/board"
)

// TestSessionGoneSuffixLeavesAClosedSessionAlone covers the Terminal
// backend, whose ref is the session's name: a closed session and the one
// spawned after it share it.
func TestSessionGoneSuffixLeavesAClosedSessionAlone(t *testing.T) {
	closed := board.Session{Agent: "developer", Backend: "terminal", Ref: "terminal:t-developer", Closed: true}
	open := board.Session{Agent: "developer", Backend: "terminal", Ref: "terminal:t-developer"}
	views := []board.SessionView{{Agent: "developer", Backend: "terminal", Ref: "terminal:t-developer", State: "started", ProcessGone: true}}

	if got := sessionGoneSuffix(views, closed); got != "" {
		t.Errorf("suffix of the closed session = %q, want none", got)
	}
	if got := sessionGoneSuffix(views, open); got != ", its process is gone" {
		t.Errorf("suffix of the open session = %q", got)
	}
}
