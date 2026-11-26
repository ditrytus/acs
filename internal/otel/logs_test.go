package otel

import (
	"testing"

	"github.com/ditrytus/acs/internal/board"
)

func logAt(t *testing.T, logs []LogRecord, seq int) LogRecord {
	t.Helper()
	for _, r := range logs {
		if r.Seq == seq {
			return r
		}
	}
	t.Fatalf("no log record for sequence %d (got %d records)", seq, len(logs))
	return LogRecord{}
}

func TestDeriveAllLogsEveryTaskEventInItsSpan(t *testing.T) {
	var l log
	l.created("D-1", board.TaskCreated{Title: "x"})                                                                                    // 1
	l.add(board.TypeTaskNoted, "D-1", "human", board.TaskNoted{Text: "n"})                                                             // 2
	l.moved("D-1", "draft", "in-development", "start")                                                                                 // 3
	l.add(board.TypeSessionSpawned, "D-1", "human", board.SessionSpawned{Agent: "developer", Backend: "cmux", Ref: "r1"})              // 4
	l.add(board.TypeSessionStarted, "D-1", "developer", board.SessionStarted{SessionID: "h1"})                                         // 5
	l.add(board.TypeSessionTurnStarted, "D-1", "developer", board.SessionTurnStarted{SessionID: "h1"})                                 // 6
	l.add(board.TypeSessionStopped, "D-1", "developer", board.SessionStopped{SessionID: "h1"})                                         // 7
	l.add(board.TypeTaskAsked, "D-1", "developer", board.TaskAsked{Kind: "decision", From: "in-development", To: "awaiting-decision"}) // 8
	l.add(board.TypeTaskAnswered, "D-1", "human", board.TaskAnswered{From: "awaiting-decision", To: "in-development", Answer: "blue"}) // 9
	l.add(board.TypeSessionEnded, "D-1", "developer", board.SessionEnded{SessionID: "h1", Reason: "logout"})                           // 10
	l.moved("D-1", "in-development", "done", "finish")                                                                                 // 11
	l.add(board.TypeTaskNoted, "D-1", "human", board.TaskNoted{Text: "late"})                                                          // 12
	l.add(board.TypeSessionSpawned, "", "human", board.SessionSpawned{Agent: "coordinator"})                                           // 13

	spans, logs := DeriveAll(testProject(), l.events)

	if len(logs) != 12 {
		t.Fatalf("got %d log records, want one for each of the 12 task events", len(logs))
	}
	stays := named(spans, "draft")
	draft, dev := stays[0], only(t, spans, "in-development")
	session, turn := only(t, spans, "developer"), only(t, spans, "turn")
	interrupt, root := only(t, spans, "awaiting-decision"), only(t, spans, "D-1")
	tests := []struct {
		seq  int
		want [8]byte
		what string
	}{
		{1, draft.SpanID, "the creation falls in the first stay"},
		{2, draft.SpanID, "a note falls in the open stay"},
		{3, dev.SpanID, "a move falls in the stay it opens"},
		{4, session.SpanID, "a spawn falls in its session"},
		{5, session.SpanID, "the start of a session falls in the session"},
		{6, turn.SpanID, "the start of a turn falls in the turn"},
		{7, turn.SpanID, "the stop of a turn falls in the turn it ends"},
		{8, interrupt.SpanID, "a question falls in its interrupt"},
		{9, interrupt.SpanID, "the answer falls in the interrupt it ends"},
		{10, session.SpanID, "the end of a session falls in the session"},
		{11, root.SpanID, "the move into a final status falls in the root"},
		{12, root.SpanID, "an event after the end falls in the root"},
	}
	for _, tt := range tests {
		r := logAt(t, logs, tt.seq)
		if r.SpanID != tt.want || r.TraceID != root.TraceID {
			t.Errorf("seq %d: %s: span id %x, want %x", tt.seq, tt.what, r.SpanID, tt.want)
		}
	}
}

func TestLogRecordAttributes(t *testing.T) {
	var l log
	l.created("D-1", board.TaskCreated{Title: "x"})
	l.add(board.TypeTaskNoted, "D-1", "human", board.TaskNoted{Text: "hello"})
	l.add(board.TypeTaskAssumptionAcked, "D-1", "human", board.TaskAssumptionAcked{Sequences: []int{3, 4}})

	_, logs := DeriveAll(testProject(), l.events)

	noted := logAt(t, logs, 2)
	if noted.Body != board.TypeTaskNoted || !noted.Time.Equal(t0.Add(2e9)) {
		t.Errorf("body %q at %v, want the short type at the event time", noted.Body, noted.Time)
	}
	got := map[string]string{}
	for _, kv := range noted.Attrs {
		got[string(kv.Key)] = kv.Value.String()
	}
	want := map[string]string{"acs.event.seq": "2", "acs.event.type": "task.noted", "acs.actor": "human", "acs.task.id": "D-1", "acs.text": "hello"}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("attribute %s = %q, want %q", k, got[k], v)
		}
	}
	acked := map[string]string{}
	for _, kv := range logAt(t, logs, 3).Attrs {
		acked[string(kv.Key)] = kv.Value.String()
	}
	if acked["acs.sequences"] != "[3,4]" {
		t.Errorf("a list is %q, want its JSON text", acked["acs.sequences"])
	}
}

func TestDeriveAllLogsAQueuedPromptInTheOpenTurn(t *testing.T) {
	var l log
	l.created("D-1", board.TaskCreated{Title: "x"})                                                                       // 1
	l.moved("D-1", "draft", "in-development", "start")                                                                    // 2
	l.add(board.TypeSessionSpawned, "D-1", "human", board.SessionSpawned{Agent: "developer", Backend: "cmux", Ref: "r1"}) // 3
	l.add(board.TypeSessionStarted, "D-1", "developer", board.SessionStarted{SessionID: "h1"})                            // 4
	l.add(board.TypeSessionTurnStarted, "D-1", "developer", board.SessionTurnStarted{SessionID: "h1"})                    // 5
	l.add(board.TypeSessionPromptQueued, "D-1", "developer", board.SessionPromptQueued{SessionID: "h1"})                  // 6
	l.add(board.TypeSessionStopped, "D-1", "developer", board.SessionStopped{SessionID: "h1"})                            // 7

	spans, logs := DeriveAll(testProject(), l.events)

	if turn := only(t, spans, "turn"); logAt(t, logs, 6).SpanID != turn.SpanID {
		t.Errorf("the queued prompt's span id = %x, want the open turn %x", logAt(t, logs, 6).SpanID, turn.SpanID)
	}
}
