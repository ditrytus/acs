package board

import (
	"strings"
	"testing"

	"github.com/ditrytus/acs/internal/eventlog"
)

func TestDescribeATurnStartedWithNoSubjectSaysForTheProject(t *testing.T) {
	var e eventlog.Event
	e.Type = eventlog.TypePrefix + TypeSessionTurnStarted
	e.Actor = "coordinator"
	got := Describe(e)
	if !strings.HasSuffix(got, "coordinator started a turn for the project") {
		t.Errorf("Describe = %q, want it to end for the project", got)
	}
}
