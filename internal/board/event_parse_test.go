package board

import (
	"path/filepath"
	"testing"

	"github.com/ditrytus/acs/internal/eventlog"
)

// everyEvent returns events of each type, in an order that folds.
func everyEvent(t *testing.T) []eventlog.Event {
	t.Helper()
	priority := 2
	add := []struct {
		typ, subject, actor, session string
		data                         any
	}{
		{TypeProjectCreated, "", "human", "", ProjectCreated{Name: "t", Profile: "p"}},
		{TypeProjectAdopted, "", "human", "", ProjectAdopted{Version: "v"}},
		{TypeTaskCreated, "T-1", "human", "", TaskCreated{ID: "T-1", Title: "a", Type: "feature", Workflow: "delivery", Status: "new", BlockedBy: []string{"T-0"}, Priority: &priority}},
		{TypeTaskEdited, "T-1", "human", "", TaskEdited{Title: &TaskEditText{From: "a", To: "b"}}},
		{TypeTaskNoted, "T-1", "human", "", TaskNoted{Text: "n"}},
		{TypeTaskLabeled, "T-1", "human", "", TaskLabeled{Labels: map[string]string{"k": "v"}}},
		{TypeTaskLinked, "T-1", "human", "", TaskLinked{Kind: "pr", URL: "https://example.com/1"}},
		{TypeTaskMoved, "T-1", "human", "", TaskMoved{From: "new", To: "in-development", Transition: "start"}},
		{TypeTaskAsked, "T-1", "developer", "", TaskAsked{Kind: "decision", From: "in-development", To: "waiting", Question: "q"}},
		{TypeTaskReturnDeferred, "T-1", "developer", "", TaskReturnDeferred{From: "waiting", To: "in-development", Reason: "r"}},
		{TypeTaskAnswered, "T-1", "human", "", TaskAnswered{From: "waiting", To: "in-development", Answer: "y"}},
		{TypeTaskAssumed, "T-1", "developer", "", TaskAssumed{Text: "x"}},
		{TypeTaskAssumptionAcked, "T-1", "human", "", TaskAssumptionAcked{Sequences: []int{12}}},
		{TypeTaskAssumptionRejected, "T-1", "human", "", TaskAssumptionRejected{Sequence: 12, Note: "no"}},
		{TypeTaskAssumptionWithdrawn, "T-1", "developer", "", TaskAssumptionWithdrawn{Sequence: 12, Note: "gone"}},
		{TypeItemOpened, "T-1", "developer", "", ItemOpened{Type: assumptionType, Args: map[string]string{"text": "x"}}},
		{TypeItemClosed, "T-1", "human", "", ItemClosed{Item: 12, Outcome: outcomeReject, Note: "no"}},
		{TypeApprovalGiven, "T-1", "reviewer", "", ApprovalGiven{}},
		{TypeCheckRan, "T-1", "developer", "", CheckRan{Output: "ok"}},
		{TypeActionRan, "T-1", "developer", "", ActionRan{Action: "a"}},
		{TypeSessionSpawned, "T-1", "coordinator", "", SessionSpawned{Agent: "developer", Backend: "none", Ref: "r"}},
		{TypeSessionStarted, "T-1", "developer", "s", SessionStarted{SessionID: "s"}},
		{TypeSessionTurnStarted, "T-1", "developer", "s", SessionTurnStarted{SessionID: "s", Text: "go"}},
		{TypeSessionPromptQueued, "T-1", "developer", "s", SessionPromptQueued{SessionID: "s"}},
		{TypeSessionWaiting, "T-1", "developer", "s", SessionWaiting{SessionID: "s", Message: "m"}},
		{TypeSessionCommandRefused, "T-1", "developer", "s", SessionCommandRefused{}},
		{TypeSessionStopped, "T-1", "developer", "s", SessionStopped{SessionID: "s", MessageTail: "done"}},
		{TypeSessionEnded, "T-1", "developer", "s", SessionEnded{SessionID: "s"}},
		{TypeSessionPromptAcked, "T-1", "developer", "", SessionPromptAcked{Agent: "developer"}},
		{TypeSessionClosed, "T-1", "coordinator", "", SessionClosed{Backend: "none", Ref: "r", Result: "closed"}},
		{TypeSessionUnwatched, "T-1", "coordinator", "", SessionUnwatched{}},
		{TypeSessionStarted, "", "coordinator", "p", SessionStarted{SessionID: "p"}},
	}
	var events []eventlog.Event
	for _, a := range add {
		e, err := eventlog.New(a.typ, a.subject, a.data)
		if err != nil {
			t.Fatal(err)
		}
		e.Actor, e.ActorSession = a.actor, a.session
		events = append(events, e)
	}
	return events
}

// This test is not parallel: it reads a counter of the whole process.
func TestAReadAndItsViewsParseEachEventsDataOnce(t *testing.T) {
	log := eventlog.Open(filepath.Join(t.TempDir(), "BOARD.log"))
	if err := log.Create(); err != nil {
		t.Fatal(err)
	}
	add := everyEvent(t)
	if _, err := log.Transact(func([]eventlog.Event) ([]eventlog.Event, error) { return add, nil }); err != nil {
		t.Fatal(err)
	}

	before := eventlog.DataParses()
	events, err := log.ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := foldWith(legacyAssumptions, events); err != nil {
		t.Fatal(err)
	}
	if got := eventlog.DataParses() - before; got != int64(len(events)) {
		t.Errorf("a read and a fold of %d events parsed data %d times", len(events), got)
	}

	historyViews(events)
	for _, e := range events {
		DescribeFull(e)
	}
	if got := eventlog.DataParses() - before; got != int64(len(events)) {
		t.Errorf("a read, a fold and the descriptions of %d events parsed data %d times", len(events), got)
	}
}
