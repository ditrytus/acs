package board

import (
	"testing"
	"time"
)

type viewEvent struct {
	typ  string
	data any
}

func spawnedAs(name, ref, resumes string) viewEvent {
	return viewEvent{TypeSessionSpawned, SessionSpawned{Agent: "coordinator", Name: name, Backend: "cmux", Ref: ref, Resumed: resumes != "", SessionID: resumes}}
}

func startedAs(id string) viewEvent {
	return viewEvent{TypeSessionStarted, SessionStarted{SessionID: id}}
}

func stoppedAs(id string) viewEvent {
	return viewEvent{TypeSessionStopped, SessionStopped{SessionID: id}}
}

func endedAs(id string) viewEvent {
	return viewEvent{TypeSessionEnded, SessionEnded{SessionID: id, Reason: "gone"}}
}

func closedRef(ref string) viewEvent {
	return viewEvent{TypeSessionClosed, SessionClosed{Backend: "cmux", Ref: ref, Result: CloseGone}}
}

// TestProjectSessionViewsPairsAResumeWithItsConversation proves that the
// spawn record of a resume belongs to the conversation that it names.
func TestProjectSessionViewsPairsAResumeWithItsConversation(t *testing.T) {
	t.Parallel()
	type want struct{ id, ref, state string }
	cases := []struct {
		name   string
		events []viewEvent
		want   want
	}{
		{
			"a resume after the first start",
			[]viewEvent{spawnedAs("a", "w:1", ""), startedAs("s-1"), closedRef("w:1"), spawnedAs("a", "w:2", "s-1"), startedAs("s-1"), stoppedAs("s-1")},
			want{"s-1", "w:2", "stopped"},
		},
		{
			"two resumes",
			[]viewEvent{spawnedAs("a", "w:1", ""), startedAs("s-1"), spawnedAs("a", "w:2", "s-1"), startedAs("s-1"), spawnedAs("a", "w:3", "s-1"), startedAs("s-1")},
			want{"s-1", "w:3", "started"},
		},
		{
			"a conversation that a human started",
			[]viewEvent{startedAs("s-1"), spawnedAs("a", "w:2", "s-1"), startedAs("s-1")},
			want{"s-1", "w:2", "started"},
		},
		{
			"a resumed conversation that started before another one",
			[]viewEvent{startedAs("s-1"), startedAs("s-2"), spawnedAs("a", "w:2", "s-1"), startedAs("s-1")},
			want{"s-1", "w:2", "started"},
		},
		{
			"a conversation that follows the resume in its window",
			[]viewEvent{spawnedAs("a", "w:1", ""), startedAs("s-1"), spawnedAs("a", "w:2", "s-1"), startedAs("s-1"), startedAs("s-2")},
			want{"s-2", "w:2", "started"},
		},
		{
			"a resume that names no conversation",
			[]viewEvent{spawnedAs("a", "w:1", ""), startedAs("s-1"), {TypeSessionSpawned, SessionSpawned{Agent: "coordinator", Backend: "cmux", Ref: "w:2", Resumed: true}}},
			want{"", "w:2", "spawned"},
		},
		{
			"a resume of a conversation that the log does not hold",
			[]viewEvent{spawnedAs("a", "w:1", ""), startedAs("s-1"), spawnedAs("a", "w:2", "s-9")},
			want{"", "w:2", "spawned"},
		},
		{
			"a resume of a dead session that its conversation has not followed",
			[]viewEvent{spawnedAs("a", "w:1", ""), startedAs("s-1"), endedAs("s-1"), closedRef("w:1"), spawnedAs("a", "w:2", "s-1")},
			want{"", "w:2", "spawned"},
		},
		{
			"a resume of a live session that its conversation has not followed",
			[]viewEvent{spawnedAs("a", "w:1", ""), startedAs("s-1"), stoppedAs("s-1"), closedRef("w:1"), spawnedAs("a", "w:2", "s-1")},
			want{"", "w:2", "spawned"},
		},
		{
			"a resume of a dead session that its conversation followed",
			[]viewEvent{spawnedAs("a", "w:1", ""), startedAs("s-1"), endedAs("s-1"), closedRef("w:1"), spawnedAs("a", "w:2", "s-1"), startedAs("s-1")},
			want{"s-1", "w:2", "started"},
		},
		{
			"two resumes before the first event of the conversation",
			[]viewEvent{spawnedAs("a", "w:2", "s-1"), closedRef("w:2"), spawnedAs("a", "w:3", "s-1"), startedAs("s-1")},
			want{"s-1", "w:3", "started"},
		},
		{
			"a fresh start that no conversation followed",
			[]viewEvent{spawnedAs("a", "w:1", ""), startedAs("s-1"), spawnedAs("a", "w:2", "")},
			want{"", "w:2", "spawned"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			p := projectSessionsProject(t)
			at := time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC)
			for i, e := range tc.events {
				mustRawEvent(t, p, coordinator, at.Add(time.Duration(i)*time.Minute), e.typ, "", e.data)
			}
			s, err := p.State()
			if err != nil {
				t.Fatal(err)
			}
			views := ProjectSessionViews(s.events)
			if len(views) != 1 {
				t.Fatalf("views = %+v, want one", views)
			}
			got := want{views[0].SessionID, views[0].Ref, views[0].State}
			if got != tc.want {
				t.Errorf("view = %+v, want %+v", got, tc.want)
			}
		})
	}
}

// TestSessionViewsGivesAResumedTaskSessionOneEntry proves that a task's
// resumed session is one entry, with the sign of life of its conversation.
func TestSessionViewsGivesAResumedTaskSessionOneEntry(t *testing.T) {
	t.Parallel()
	p := projectSessionsProject(t)
	id := mustCreate(t, p, "work").ID
	at := time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC)
	events := []viewEvent{
		{TypeSessionSpawned, SessionSpawned{Agent: "developer", Name: "n", Backend: "cmux", Ref: "w:1"}},
		startedAs("s-1"),
		closedRef("w:1"),
		{TypeSessionSpawned, SessionSpawned{Agent: "developer", Name: "n", Backend: "cmux", Ref: "w:2", Resumed: true, SessionID: "s-1"}},
		startedAs("s-1"),
	}
	for i, e := range events {
		mustRawEvent(t, p, developer, at.Add(time.Duration(i)*time.Minute), e.typ, id, e.data)
	}
	if err := p.RecordToolUse(Actor{Name: "developer", Session: "s-1"}, id, "Bash", "", ""); err != nil {
		t.Fatal(err)
	}

	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	task, err := s.Task(id)
	if err != nil {
		t.Fatal(err)
	}
	views := mustSessionViews(t, p, task)

	if len(views) != 1 {
		t.Fatalf("views = %+v, want one", views)
	}
	if v := views[0]; v.Ref != "w:2" || v.SessionID != "s-1" || v.State != "started" || v.LastActivity.IsZero() {
		t.Errorf("view = %+v, want s-1 in w:2, started, with its last activity", v)
	}
}
