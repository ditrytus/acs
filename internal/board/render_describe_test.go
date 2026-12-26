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

func TestDescribeInTask(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name, typ, subject, actor, session string
		data                               any
		want                               string
	}{
		{"on and the ID", TypeTaskNoted, "T-1", "developer", "", TaskNoted{Text: "T-1 and **T-1**"}, "noted: T-1 and **T-1**"},
		{"the ID with no on", TypeTaskMoved, "T-1", "developer", "", TaskMoved{From: "new", To: "done"}, "moved new → done"},
		{"a deferred return", TypeTaskReturnDeferred, "T-1", "coordinator", "", TaskReturnDeferred{From: "waiting", To: "review", Reason: "the return of **T-1**"}, "deferred the return of the task, waiting → review: the return of **T-1**"},
		{"a move whose note names the task", TypeTaskMoved, "T-1", "developer", "", TaskMoved{From: "a", To: "b", Note: "blocked on **T-1** too"}, "moved a → b: blocked on **T-1** too"},
		{"an answer that names the task", TypeTaskAnswered, "T-1", "human", "", TaskAnswered{From: "b", To: "a", Answer: "it depends on **T-1**"}, "answered b → a: it depends on **T-1**"},
		{"an approval that names the task", TypeApprovalGiven, "T-1", "human", "", ApprovalGiven{Note: "fine on **T-1**"}, "approved: fine on **T-1**"},
		{"a title that names the task", TypeTaskCreated, "T-1", "human", "", TaskCreated{ID: "T-1", Title: "Work on **T-1**"}, "created Work on **T-1**"},
		{"a queued prompt", TypeSessionPromptQueued, "T-1", "developer", "", SessionPromptQueued{Text: "go"}, "a prompt was queued: go"},
		{"a turn with an error", TypeSessionStopped, "T-1", "developer", "", SessionStopped{Reason: StopError}, "turn ended with an error"},
		{"an interrupted turn", TypeSessionStopped, "T-1", "developer", "", SessionStopped{Reason: StopInterrupted}, "turn was interrupted"},
		{"a human with a session", TypeTaskNoted, "T-1", "human", "0123456789abcdef", TaskNoted{Text: "hello"}, "noted: hello"},
		{"a delivery", TypeItemDelivered, "T-1", "system", "", ItemDelivered{Item: 7, Role: "developer", Result: resultDelivered}, "delivered the pointer to #7 to the developer"},
		{"a skipped delivery", TypeItemDelivered, "T-1", "system", "", ItemDelivered{Item: 7, To: "opener", Result: resultSkipped + "gone"}, "sent no pointer to #7 to the opener (gone)"},
		{"a failed delivery", TypeItemDelivered, "T-1", "system", "", ItemDelivered{Item: 7, Role: "developer", Result: "no window"}, "could not deliver the pointer to #7 to the developer: no window"},
		{"no subject", TypeSessionStarted, "", "coordinator", "", SessionStarted{}, "started a session for the project"},
	}
	for _, c := range cases {
		e, err := eventlog.New(c.typ, c.subject, c.data)
		if err != nil {
			t.Fatal(err)
		}
		e.Actor, e.ActorSession = c.actor, c.session
		if got := DescribeInTask(e); !strings.HasPrefix(got, c.want) {
			t.Errorf("%s: DescribeInTask = %q, want %q", c.name, got, c.want)
		}
	}
}
