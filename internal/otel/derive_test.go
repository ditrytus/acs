package otel

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"go.opentelemetry.io/otel/attribute"

	"github.com/ditrytus/acs/internal/board"
	"github.com/ditrytus/acs/internal/eventlog"
	"github.com/ditrytus/acs/internal/profile"
	"github.com/ditrytus/acs/internal/traceid"
)

var t0 = time.Date(2026, 10, 24, 12, 0, 0, 0, time.UTC)

func testProject() *board.Project {
	return &board.Project{
		Config: board.Config{Name: "demo", Prefix: "D"},
		Profile: &profile.Profile{Workflows: map[string]*profile.Workflow{
			"delivery": {Statuses: map[string]profile.Status{
				"draft":             {Category: "todo", Owner: "human"},
				"new":               {Category: "todo", Owner: "coordinator"},
				"in-development":    {Category: "active", Owner: "developer"},
				"review":            {Category: "active", Owner: "human"},
				"awaiting-decision": {Category: "frozen", Interrupt: "decision"},
				"done":              {Category: "done", Final: true},
				"dropped":           {Category: "done", Final: true},
			}},
		}},
	}
}

// log builds events with consecutive sequences, one second apart.
type log struct{ events []eventlog.Event }

func (l *log) add(typ, subject, actor string, data any) eventlog.Event {
	e, err := eventlog.New(typ, subject, data)
	if err != nil {
		panic(err)
	}
	n := len(l.events) + 1
	e.Sequence = fmt.Sprintf("%010d", n)
	e.Time = t0.Add(time.Duration(n) * time.Second)
	e.Actor = actor
	l.events = append(l.events, e)
	return e
}

func (l *log) created(id string, data board.TaskCreated) {
	data.ID = id
	if data.Workflow == "" {
		data.Workflow, data.Type, data.Status = "delivery", "feature", "draft"
	}
	l.add(board.TypeTaskCreated, id, "human", data)
}

func (l *log) moved(id, from, to, transition string) {
	l.add(board.TypeTaskMoved, id, "human", board.TaskMoved{From: from, To: to, Transition: transition})
}

func named(spans []Span, name string) []Span {
	var out []Span
	for _, s := range spans {
		if s.Name == name {
			out = append(out, s)
		}
	}
	return out
}

func only(t *testing.T, spans []Span, name string) Span {
	t.Helper()
	got := named(spans, name)
	if len(got) != 1 {
		t.Fatalf("spans named %q: got %d, want 1 (all: %v)", name, len(got), spans)
	}
	return got[0]
}

func attr(s Span, key string) (attribute.Value, bool) {
	for _, kv := range s.Attrs {
		if string(kv.Key) == key {
			return kv.Value, true
		}
	}
	return attribute.Value{}, false
}

func wantAttr(t *testing.T, s Span, key, want string) {
	t.Helper()
	v, ok := attr(s, key)
	if !ok || v.String() != want {
		t.Errorf("span %s attribute %s = %q (present %v), want %q", s.Name, key, v.String(), ok, want)
	}
}

func TestDeriveFinishedTaskIsRootAndStays(t *testing.T) {
	var l log
	l.created("D-1", board.TaskCreated{Title: "x"})
	l.moved("D-1", "draft", "new", "release")
	l.moved("D-1", "new", "done", "finish")

	spans := Derive(testProject(), l.events)

	draft, root := only(t, spans, "draft"), only(t, spans, "D-1")
	if draft.ParentID != root.SpanID || draft.TraceID != root.TraceID {
		t.Errorf("the draft stay is not a child of the root in its trace")
	}
	if root.ParentID != ([8]byte{}) || root.SpanID == draft.SpanID {
		t.Errorf("the root must have no parent and an ID of its own")
	}
	wantAttr(t, draft, "acs.transition", "release")
	wantAttr(t, draft, "acs.actor", "human")
	wantAttr(t, root, "acs.task.final_status", "done")
	wantAttr(t, root, "acs.task.title", "x")
	if !draft.Start.Equal(t0.Add(time.Second)) || !draft.End.Equal(t0.Add(2*time.Second)) {
		t.Errorf("draft runs %v..%v, want the times of the creation and of the move", draft.Start, draft.End)
	}
	if !slices.IsSortedFunc(spans, func(a, b Span) int { return a.EndSeq - b.EndSeq }) {
		t.Errorf("spans are not ordered by the sequence of their closing event")
	}
}

func TestDeriveFinalStayIsAPointSpanWithLeadTime(t *testing.T) {
	for _, final := range []string{"done", "dropped"} {
		t.Run(final, func(t *testing.T) {
			var l log
			l.created("D-1", board.TaskCreated{Title: "x"})
			l.moved("D-1", "draft", "new", "release")
			l.moved("D-1", "new", final, "finish")

			spans := Derive(testProject(), l.events)

			stay, root := only(t, spans, final), only(t, spans, "D-1")
			if stay.ParentID != root.SpanID || stay.TraceID != root.TraceID {
				t.Errorf("the final stay is not a child of the root")
			}
			if want := traceid.Span(root.TraceID, traceid.KindStay, 3); stay.SpanID != want {
				t.Errorf("final stay id %x, want the third stay ordinal %x", stay.SpanID, want)
			}
			if !stay.Start.Equal(root.End) || !stay.End.Equal(root.End) {
				t.Errorf("final stay runs %v..%v, want the root's end %v", stay.Start, stay.End, root.End)
			}
			wantAttr(t, stay, "acs.status", final)
			wantAttr(t, stay, "acs.status.category", "done")
			wantAttr(t, stay, "acs.actor", "human")
			wantAttr(t, stay, "acs.task.id", "D-1")
			if v, ok := attr(stay, "acs.task.lead_time_ms"); !ok || v.AsInt64() != root.End.Sub(root.Start).Milliseconds() {
				t.Errorf("acs.task.lead_time_ms = %v (present %v), want the root's length", v, ok)
			}
			if _, ok := attr(stay, "acs.transition"); ok {
				t.Errorf("the final stay must carry no acs.transition")
			}
			if _, ok := attr(root, "acs.task.lead_time_ms"); ok {
				t.Errorf("the root must carry no lead time")
			}
		})
	}
}

func TestDeriveOpenSpansAreNotExported(t *testing.T) {
	var l log
	l.created("D-1", board.TaskCreated{})
	l.moved("D-1", "draft", "new", "release")

	spans := Derive(testProject(), l.events)

	if len(spans) != 1 || spans[0].Name != "draft" {
		t.Fatalf("spans = %v, want only the draft stay", spans)
	}
}

func TestDeriveIDsAreAFunctionOfTheLog(t *testing.T) {
	var l log
	l.created("D-1", board.TaskCreated{})
	l.moved("D-1", "draft", "done", "drop")

	a, b := Derive(testProject(), l.events), Derive(testProject(), l.events)

	if fmt.Sprint(a) != fmt.Sprint(b) || a[0].SpanID != b[0].SpanID || a[0].TraceID != traceid.Trace("demo", "D-1") {
		t.Errorf("two derivations differ, or the trace ID is not the hash of project and task")
	}
	if traceid.Trace("demo", "D-1") == traceid.Trace("other", "D-1") {
		t.Errorf("the trace ID must depend on the project name")
	}
}

func TestDeriveInterruptIsInsideTheStay(t *testing.T) {
	var l log
	l.created("D-1", board.TaskCreated{})
	l.moved("D-1", "draft", "in-development", "start")
	l.add(board.TypeTaskAsked, "D-1", "developer", board.TaskAsked{Kind: "decision", From: "in-development", To: "awaiting-decision", Question: "Which?"})
	l.add(board.TypeTaskAnswered, "D-1", "human", board.TaskAnswered{From: "awaiting-decision", To: "in-development", Answer: "blue"})
	l.moved("D-1", "in-development", "review", "hand-over")

	spans := Derive(testProject(), l.events)

	stay, ask := only(t, spans, "in-development"), only(t, spans, "awaiting-decision")
	if ask.ParentID != stay.SpanID {
		t.Errorf("the interrupt is not a child of the stay")
	}
	wantAttr(t, ask, "acs.question", "Which?")
	wantAttr(t, ask, "acs.answer", "blue")
	if ask.Start.Before(stay.Start) || ask.End.After(stay.End) {
		t.Errorf("the interrupt %v..%v is not inside the stay %v..%v", ask.Start, ask.End, stay.Start, stay.End)
	}
}

func TestDeriveEventsAndLinksLandOnTheStay(t *testing.T) {
	var l log
	l.created("D-1", board.TaskCreated{})
	l.created("D-2", board.TaskCreated{BlockedBy: []string{"D-1"}, After: []string{"D-1"}, StackedOn: "D-1"})
	l.add(board.TypeTaskNoted, "D-2", "human", board.TaskNoted{Text: "shaped"})
	l.add(board.TypeTaskAssumed, "D-2", "architect", board.TaskAssumed{Text: "a default"})
	l.moved("D-2", "draft", "new", "release")

	spans := Derive(testProject(), l.events)

	draft := only(t, spans, "draft")
	if len(draft.Events) != 2 || draft.Events[0].Name != "task.noted" || draft.Events[1].Name != "task.assumed" {
		t.Fatalf("events = %v, want the note and the assumption", draft.Events)
	}
	if got := len(draft.Links); got != 3 {
		t.Fatalf("links = %d, want blocks, after and stacked-on", got)
	}
	want := []string{LinkBlocks, LinkAfter, LinkStackedOn}
	for i, link := range draft.Links {
		if link.TraceID != traceid.Trace("demo", "D-1") {
			t.Errorf("link %d points to the wrong trace", i)
		}
		if v := link.Attrs[0].Value.String(); v != want[i] {
			t.Errorf("link %d is %q, want %q", i, v, want[i])
		}
	}
}

func TestDeriveSessionsAndTurns(t *testing.T) {
	var l log
	l.created("D-1", board.TaskCreated{})
	l.moved("D-1", "draft", "in-development", "start")
	l.add(board.TypeSessionSpawned, "D-1", "human", board.SessionSpawned{Agent: "developer", Backend: "cmux", Ref: "r1"})
	l.add(board.TypeSessionStarted, "D-1", "developer", board.SessionStarted{SessionID: "h1"})
	l.add(board.TypeSessionTurnStarted, "D-1", "developer", board.SessionTurnStarted{SessionID: "h1"})
	l.add(board.TypeSessionStopped, "D-1", "developer", board.SessionStopped{SessionID: "h1"})
	l.add(board.TypeSessionTurnStarted, "D-1", "developer", board.SessionTurnStarted{SessionID: "h1"})
	l.add(board.TypeSessionClosed, "D-1", "human", board.SessionClosed{Backend: "cmux", Ref: "r1", Result: "closed"})

	spans := Derive(testProject(), l.events)

	session := only(t, spans, "developer")
	wantAttr(t, session, "acs.session.end", "closed")
	wantAttr(t, session, "acs.session.id", "h1")
	wantAttr(t, session, "acs.session.resumed", "false")
	turns := named(spans, "turn")
	if len(turns) != 2 {
		t.Fatalf("turns = %d, want 2: a turn that the close interrupts ends with the session", len(turns))
	}
	for _, turn := range turns {
		if turn.ParentID != session.SpanID {
			t.Errorf("a turn is not a child of the session")
		}
	}
	if !turns[1].End.Equal(session.End) {
		t.Errorf("the open turn must end when the session ends")
	}
}

func TestDeriveSessionEndedAndResumed(t *testing.T) {
	var l log
	l.created("D-1", board.TaskCreated{})
	l.moved("D-1", "draft", "in-development", "start")
	l.add(board.TypeSessionSpawned, "D-1", "human", board.SessionSpawned{Agent: "developer", Backend: "cmux", Ref: "r1"})
	l.add(board.TypeSessionEnded, "D-1", "developer", board.SessionEnded{Reason: "logout"})
	l.add(board.TypeSessionSpawned, "D-1", "human", board.SessionSpawned{Agent: "developer", Backend: "cmux", Ref: "r2", Resumed: true, SessionID: "h1"})
	l.add(board.TypeSessionClosed, "D-1", "human", board.SessionClosed{Backend: "cmux", Ref: "r2", Result: "closed"})

	sessions := named(Derive(testProject(), l.events), "developer")

	if len(sessions) != 2 {
		t.Fatalf("sessions = %d, want one for each spawn", len(sessions))
	}
	wantAttr(t, sessions[0], "acs.session.end", "ended:logout")
	wantAttr(t, sessions[1], "acs.session.end", "closed")
	wantAttr(t, sessions[1], "acs.session.resumed", "true")
	wantAttr(t, sessions[1], "acs.session.id", "h1")
}

func TestDeriveSpawnBeforeTheMoveBelongsToTheNewStay(t *testing.T) {
	var l log
	l.created("D-1", board.TaskCreated{})
	l.moved("D-1", "draft", "new", "release")
	l.add(board.TypeSessionSpawned, "D-1", "human", board.SessionSpawned{Agent: "developer", Backend: "cmux", Ref: "r1"})
	l.add(board.TypeActionRan, "D-1", "human", map[string]any{"action": "agent.spawn"})
	l.moved("D-1", "new", "in-development", "start")
	l.add(board.TypeSessionClosed, "D-1", "human", board.SessionClosed{Backend: "cmux", Ref: "r1", Result: "closed"})
	l.moved("D-1", "in-development", "review", "hand-over")

	spans := Derive(testProject(), l.events)

	if got, want := only(t, spans, "developer").ParentID, only(t, spans, "in-development").SpanID; got != want {
		t.Errorf("the session belongs to the stay it was spawned for")
	}
}

func TestDeriveSpawnWithoutAMoveStaysInTheCurrentStay(t *testing.T) {
	var l log
	l.created("D-1", board.TaskCreated{})
	l.moved("D-1", "draft", "in-development", "start")
	l.add(board.TypeSessionSpawned, "D-1", "human", board.SessionSpawned{Agent: "developer", Backend: "cmux", Ref: "r1"})
	l.add(board.TypeTaskNoted, "D-1", "human", board.TaskNoted{Text: "n"})
	l.add(board.TypeSessionClosed, "D-1", "human", board.SessionClosed{Backend: "cmux", Ref: "r1", Result: "closed"})
	l.moved("D-1", "in-development", "review", "hand-over")

	spans := Derive(testProject(), l.events)

	if got, want := only(t, spans, "developer").ParentID, only(t, spans, "in-development").SpanID; got != want {
		t.Errorf("the session must stay a child of the stay it was spawned in")
	}
}

func TestDeriveRootCarriesLabelsAndLatestTitle(t *testing.T) {
	var l log
	prio := 2
	l.created("D-1", board.TaskCreated{Title: "old", Priority: &prio})
	l.add(board.TypeTaskLabeled, "D-1", "human", board.TaskLabeled{Labels: map[string]string{"initiative": "otel"}})
	l.add(board.TypeTaskEdited, "D-1", "human", board.TaskEdited{Title: &board.TaskEditText{From: "old", To: "new"}})
	l.moved("D-1", "draft", "done", "drop")

	root := only(t, Derive(testProject(), l.events), "D-1")

	wantAttr(t, root, "acs.task.title", "new")
	wantAttr(t, root, "acs.task.priority", "2")
	wantAttr(t, root, "acs.task.label.initiative", "otel")
}

func TestDeriveIgnoresProjectEvents(t *testing.T) {
	var l log
	l.add(board.TypeSessionSpawned, "", "human", board.SessionSpawned{Agent: "coordinator"})
	l.add(board.TypeSessionClosed, "", "human", board.SessionClosed{})

	if spans := Derive(testProject(), l.events); len(spans) != 0 {
		t.Errorf("a project session has no trace; got %v", spans)
	}
}

func TestDeriveSessionAndTurnThatCloseAfterTheFinalMove(t *testing.T) {
	var l log
	l.created("D-1", board.TaskCreated{})
	l.moved("D-1", "draft", "in-development", "start")
	l.add(board.TypeSessionSpawned, "D-1", "human", board.SessionSpawned{Agent: "developer", Backend: "cmux", Ref: "r1"})
	l.add(board.TypeSessionTurnStarted, "D-1", "developer", board.SessionTurnStarted{})
	l.moved("D-1", "in-development", "done", "drop")
	l.add(board.TypeSessionStopped, "D-1", "developer", board.SessionStopped{})
	l.add(board.TypeSessionEnded, "D-1", "developer", board.SessionEnded{Reason: "logout"})

	spans := Derive(testProject(), l.events)

	session, turn := only(t, spans, "developer"), only(t, spans, "turn")
	if turn.ParentID != session.SpanID {
		t.Errorf("the turn is not a child of the session")
	}
	wantAttr(t, session, "acs.session.end", "ended:logout")
	if turn.End.Equal(session.End) || turn.EndSeq != 6 {
		t.Errorf("the turn must end at the stop (seq 6), got seq %d", turn.EndSeq)
	}
}

// The launcher writes TRACEPARENT before the move into the stay is logged:
// the ID it names, from the task's state before the move, is the ID of the
// stay span that Derive exports for the log with the move.
func TestStayParentOfTheLauncherIsTheExportedStaySpan(t *testing.T) {
	var l log
	l.created("D-1", board.TaskCreated{})
	l.moved("D-1", "draft", "new", "release")
	before, err := board.Fold(l.events)
	if err != nil {
		t.Fatal(err)
	}
	task, err := before.Task("D-1")
	if err != nil {
		t.Fatal(err)
	}

	trace, span := traceid.StayParent("demo", "D-1", task.StayOrdinalOnMove("in-development", "start"))

	l.moved("D-1", "new", "in-development", "start")
	l.moved("D-1", "in-development", "review", "hand-over")
	got := only(t, Derive(testProject(), l.events), "in-development")
	if got.TraceID != trace || got.SpanID != span {
		t.Errorf("exported stay = %x/%x, launcher names %x/%x", got.TraceID, got.SpanID, trace, span)
	}
}

func TestStayCountIgnoresInterrupts(t *testing.T) {
	var l log
	l.created("D-1", board.TaskCreated{})
	l.moved("D-1", "draft", "new", "release")
	l.moved("D-1", "new", "in-development", "start")
	l.add(board.TypeTaskAsked, "D-1", "developer", board.TaskAsked{From: "in-development", To: "awaiting-decision", Question: "Which?"})
	s, err := board.Fold(l.events)
	if err != nil {
		t.Fatal(err)
	}
	task, _ := s.Task("D-1")
	if task.StayCount != 3 || task.StayStatus != "in-development" {
		t.Errorf("stay = %s #%d, want in-development #3", task.StayStatus, task.StayCount)
	}
}

func TestDeriveEverySpanNamesItsTask(t *testing.T) {
	var l log
	l.created("D-1", board.TaskCreated{Type: "feature", Workflow: "delivery"})
	l.moved("D-1", "draft", "in-development", "start")
	l.add(board.TypeSessionSpawned, "D-1", "human", board.SessionSpawned{Agent: "developer", Backend: "cmux", Ref: "r1"})
	l.add(board.TypeSessionStarted, "D-1", "developer", board.SessionStarted{SessionID: "h1"})
	l.add(board.TypeSessionTurnStarted, "D-1", "developer", board.SessionTurnStarted{SessionID: "h1"})
	l.add(board.TypeSessionStopped, "D-1", "developer", board.SessionStopped{SessionID: "h1"})
	l.add(board.TypeTaskAsked, "D-1", "developer", board.TaskAsked{Kind: "decision", From: "in-development", To: "awaiting-decision", Question: "Which?"})
	l.add(board.TypeTaskAnswered, "D-1", "human", board.TaskAnswered{From: "awaiting-decision", To: "in-development", Answer: "blue"})
	l.add(board.TypeSessionClosed, "D-1", "human", board.SessionClosed{Backend: "cmux", Ref: "r1", Result: "closed"})
	l.moved("D-1", "in-development", "review", "hand-over")
	l.moved("D-1", "review", "done", "accept")

	spans := Derive(testProject(), l.events)

	for _, name := range []string{"in-development", "developer", "turn", "awaiting-decision", "D-1"} {
		s := only(t, spans, name)
		wantAttr(t, s, "acs.task.id", "D-1")
		wantAttr(t, s, "acs.task.type", "feature")
		wantAttr(t, s, "acs.task.workflow", "delivery")
	}
	if _, ok := attr(only(t, spans, "turn"), "acs.task.title"); ok {
		t.Errorf("only the root carries the title")
	}
	wantAttr(t, only(t, spans, "D-1"), "acs.task.final_status", "done")
}

func TestDeriveWorkflowOrStatusTheProfileLacks(t *testing.T) {
	for _, tc := range []struct{ workflow, status string }{
		{"gone", "draft"},
		{"", "draft"},
		{"delivery", "unheard-of"},
	} {
		var l log
		l.add(board.TypeTaskCreated, "D-1", "human", board.TaskCreated{ID: "D-1", Workflow: tc.workflow, Type: "feature", Status: tc.status})
		l.moved("D-1", tc.status, "new", "release")

		s := only(t, Derive(testProject(), l.events), tc.status)

		wantAttr(t, s, "acs.status", tc.status)
		wantAttr(t, s, "acs.status.category", "")
	}
}

func TestDeriveRenamedWorkflowKeepsItsCategory(t *testing.T) {
	p := testProject()
	p.Profile.Workflows["delivery"].Was = []string{"shipping"}
	var l log
	l.created("D-1", board.TaskCreated{Workflow: "shipping", Type: "feature", Status: "draft"})
	l.moved("D-1", "draft", "new", "release")

	wantAttr(t, only(t, Derive(p, l.events), "draft"), "acs.status.category", "todo")
}
