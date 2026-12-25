package otel

import (
	"testing"

	"github.com/ditrytus/acs/internal/board"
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
