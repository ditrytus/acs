package otel

import (
	"testing"

	"github.com/ditrytus/acs/internal/board"
)

func TestTheItemEventsAreOnTheStay(t *testing.T) {
	var l log
	l.created("D-1", board.TaskCreated{Title: "x"})
	l.add(board.TypeItemOpened, "D-1", "developer", board.ItemOpened{Type: "remark", Args: map[string]string{"text": "the port"}})
	l.add(board.TypeItemClosed, "D-1", "human", board.ItemClosed{Item: 2, Outcome: "seen", Choice: "red", Note: "ok"})
	l.moved("D-1", "draft", "new", "release")

	got := map[string]string{}
	for _, ev := range only(t, Derive(testProject(), l.events), "draft").Events {
		for _, kv := range ev.Attrs {
			got[string(kv.Key)] = kv.Value.String()
		}
	}
	for key, want := range map[string]string{
		"acs.item.type": "remark", "acs.item.text": "the port",
		"acs.item": "2", "acs.item.outcome": "seen", "acs.item.choice": "red", "acs.note": "ok",
	} {
		if got[key] != want {
			t.Errorf("%s = %q, want %q", key, got[key], want)
		}
	}
}

// A move into a done status writes the withdrawals of the open items that hold
// the task before the move, because the move closes the trace.
func TestAWithdrawalBeforeTheMoveKeepsTheSpawnedSession(t *testing.T) {
	var l log
	l.created("D-1", board.TaskCreated{Title: "x"})
	l.add(board.TypeItemOpened, "D-1", "developer", board.ItemOpened{Type: "remark"})
	l.add(board.TypeSessionSpawned, "D-1", "human", board.SessionSpawned{Agent: "developer", Backend: "cmux", Ref: "r1"})
	l.add(board.TypeItemClosed, "D-1", "system", board.ItemClosed{Item: 2, Outcome: "withdraw"})
	l.moved("D-1", "draft", "in-development", "start")
	l.add(board.TypeSessionClosed, "D-1", "human", board.SessionClosed{Backend: "cmux", Ref: "r1", Result: "closed"})
	l.moved("D-1", "in-development", "review", "hand-over")

	spans := Derive(testProject(), l.events)

	if got, want := only(t, spans, "developer").ParentID, only(t, spans, "in-development").SpanID; got != want {
		t.Errorf("the session belongs to the stay it was spawned for")
	}
}
