package board

import (
	"strings"
	"testing"

	"github.com/ditrytus/acs/internal/eventlog"
)

func TestDescribeASessionEventWithNoSubjectSaysForTheProject(t *testing.T) {
	t.Parallel()
	cases := map[string]string{
		TypeSessionStarted:      "coordinator started a session for the project",
		TypeSessionTurnStarted:  "coordinator started a turn for the project",
		TypeSessionPromptQueued: "a prompt was queued for coordinator for the project",
		TypeSessionStopped:      "coordinator finished a turn for the project",
		TypeSessionEnded:        "coordinator ended a session for the project",
		TypeSessionWaiting:      "coordinator waits for input for the project, in its own window",
	}
	for typ, want := range cases {
		got := Describe(eventlog.Event{Type: eventlog.TypePrefix + typ, Actor: "coordinator"})
		if !strings.HasSuffix(got, want) {
			t.Errorf("Describe(%s) = %q, want it to end %q", typ, got, want)
		}
	}
}
