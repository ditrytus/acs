package otel

import (
	"maps"
	"testing"

	"github.com/ditrytus/acs/internal/board"
	"github.com/ditrytus/acs/internal/profile"
)

func TestTheItemEventsAreOnTheStay(t *testing.T) {
	var l log
	l.created("D-1", board.TaskCreated{Title: "x"})
	l.add(board.TypeItemOpened, "D-1", "developer", board.ItemOpened{Type: "remark", Args: map[string]string{"text": "the port"}})
	l.add(board.TypeItemClosed, "D-1", "human", board.ItemClosed{Item: 2, Outcome: "seen", Note: "ok"})
	l.moved("D-1", "draft", "new", "release")

	got := map[string]string{}
	for _, ev := range only(t, Derive(testProject(), l.events), "draft").Events {
		for _, kv := range ev.Attrs {
			got[string(kv.Key)] = kv.Value.String()
		}
	}
	for key, want := range map[string]string{
		"acs.item.type": "remark", "acs.item.text": "the port",
		"acs.item": "2", "acs.item.outcome": "seen", "acs.note": "ok",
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

// Each wait for an item has a span of its own: two open questions, and a
// question of a log of an earlier version that the close of its item answers.
func TestEachQuestionOfAStayHasItsSpan(t *testing.T) {
	p := testProject()
	p.Profile.Items = map[string]*profile.ItemType{"question": {
		Open:     profile.ItemOpen{Command: profile.CommandAsk},
		Holds:    []profile.Hold{{Leave: &profile.StatusSet{Current: true}}},
		Outcomes: map[string]profile.ItemOutcome{"answer": {Command: profile.CommandAnswer}},
	}}
	var l log
	l.created("D-1", board.TaskCreated{})
	l.moved("D-1", "draft", "in-development", "start")
	l.add(board.TypeTaskAsked, "D-1", "developer", board.TaskAsked{Kind: "decision", From: "in-development", To: "awaiting-decision", Question: "old?"})
	first := l.add(board.TypeItemOpened, "D-1", "developer", board.ItemOpened{Type: "question", Args: map[string]string{"text": "first?"}})
	second := l.add(board.TypeItemOpened, "D-1", "developer", board.ItemOpened{Type: "question", Args: map[string]string{"text": "second?"}})
	for _, answer := range []struct {
		item int
		text string
	}{{second.Seq(), "two"}, {3, "zero"}, {first.Seq(), "one"}} {
		l.add(board.TypeItemClosed, "D-1", "human", board.ItemClosed{Item: answer.item, Outcome: "answer", Note: answer.text})
	}
	l.moved("D-1", "in-development", "review", "hand-over")

	got := map[string]string{}
	for _, s := range Derive(p, l.events) {
		var question, answer string
		for _, kv := range s.Attrs {
			switch string(kv.Key) {
			case "acs.question":
				question = kv.Value.String()
			case "acs.answer":
				answer = kv.Value.String()
			}
		}
		if question != "" {
			got[question] = answer
		}
	}
	if want := map[string]string{"old?": "zero", "first?": "one", "second?": "two"}; !maps.Equal(got, want) {
		t.Errorf("answers by question = %v, want %v", got, want)
	}
}
