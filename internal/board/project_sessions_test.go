package board

import (
	"context"
	"errors"
	"testing"
	"time"
)

// projectSessionsProject returns a project whose profile declares two
// project-scope agent types, coordinator and architect, plus one task-scope
// type: [startProject]'s own fixture, reused here since it already has the
// shape these tests need.
func projectSessionsProject(t *testing.T) *Project {
	return startProject(t)
}

// TestProjectSessionViewsFoldsAStartAStopAndAnEnd proves acceptance
// criterion 1: [ProjectSessionViews] builds one entry for the coordinator's
// own project session from its session.spawned, session.started,
// session.stopped and session.ended events, each with no task subject, the
// same way [sessionViews] folds a task's.
func TestProjectSessionViewsFoldsAStartAStopAndAnEnd(t *testing.T) {
	t.Parallel()
	p := projectSessionsProject(t)
	spawnedAt := time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC)
	startedAt := time.Date(2026, 1, 1, 9, 1, 0, 0, time.UTC)
	stoppedAt := time.Date(2026, 1, 1, 9, 5, 0, 0, time.UTC)
	endedAt := time.Date(2026, 1, 1, 9, 10, 0, 0, time.UTC)

	mustRawEvent(t, p, coordinator, spawnedAt, TypeSessionSpawned, "", SessionSpawned{Agent: "coordinator", Name: "acs-test-coordinator", Backend: "cmux", Ref: "workspace:1"})
	mustRawEvent(t, p, coordinator, startedAt, TypeSessionStarted, "", SessionStarted{SessionID: "sess-1"})
	mustRawEvent(t, p, coordinator, stoppedAt, TypeSessionStopped, "", SessionStopped{SessionID: "sess-1", MessageTail: "read the board"})
	mustRawEvent(t, p, coordinator, endedAt, TypeSessionEnded, "", SessionEnded{SessionID: "sess-1", Reason: "clear"})

	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	views := ProjectSessionViews(s.events)
	if len(views) != 1 {
		t.Fatalf("len(views) = %d, want 1, got %+v", len(views), views)
	}
	v := views[0]
	if v.Agent != "coordinator" || v.Name != "acs-test-coordinator" || v.Backend != "cmux" || v.Ref != "workspace:1" {
		t.Errorf("view lost its spawn record: %+v", v)
	}
	if v.State != "ended" || v.Message != "clear" || !v.StateSince.Equal(endedAt) {
		t.Errorf("view = %+v, want state ended since %s", v, endedAt)
	}
}

// TestProjectSessionViewsSecondStartReplacesTheFirst proves acceptance
// criterion 1's second part: a fresh session.spawned for an agent that
// already has one replaces the fold's record of it, rather than adding a
// second entry (D29: a project-scope agent runs at most one session at a
// time).
func TestProjectSessionViewsSecondStartReplacesTheFirst(t *testing.T) {
	t.Parallel()
	p := projectSessionsProject(t)
	mustRawEvent(t, p, coordinator, time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC), TypeSessionSpawned, "", SessionSpawned{Agent: "coordinator", Name: "first", Backend: "cmux", Ref: "workspace:1"})
	mustRawEvent(t, p, coordinator, time.Date(2026, 1, 1, 9, 1, 0, 0, time.UTC), TypeSessionStarted, "", SessionStarted{SessionID: "sess-1"})
	mustRawEvent(t, p, coordinator, time.Date(2026, 1, 1, 9, 10, 0, 0, time.UTC), TypeSessionEnded, "", SessionEnded{SessionID: "sess-1"})

	mustRawEvent(t, p, coordinator, time.Date(2026, 1, 2, 9, 0, 0, 0, time.UTC), TypeSessionSpawned, "", SessionSpawned{Agent: "coordinator", Name: "second", Backend: "cmux", Ref: "workspace:2"})
	mustRawEvent(t, p, coordinator, time.Date(2026, 1, 2, 9, 1, 0, 0, time.UTC), TypeSessionStarted, "", SessionStarted{SessionID: "sess-2"})

	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	views := ProjectSessionViews(s.events)
	if len(views) != 1 {
		t.Fatalf("len(views) = %d, want 1, got %+v", len(views), views)
	}
	v := views[0]
	if v.Ref != "workspace:2" || v.SessionID != "sess-2" || v.State != "started" {
		t.Errorf("a second start must replace the first, not sit beside it: %+v", v)
	}
}

// TestProjectSessionViewsExcludesATasksSession proves acceptance criterion
// 1's third part: a session.spawned that names a task is not a project
// session, whatever agent type spawned it.
func TestProjectSessionViewsExcludesATasksSession(t *testing.T) {
	t.Parallel()
	p := projectSessionsProject(t)
	task := mustCreate(t, p, "work")
	mustRawEvent(t, p, developer, time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC), TypeSessionSpawned, task.ID, SessionSpawned{Agent: "developer", Name: "n", Backend: "cmux", Ref: "workspace:9"})

	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	if views := ProjectSessionViews(s.events); len(views) != 0 {
		t.Errorf("views = %+v, want none: a task's own session must not fold as a project session", views)
	}
}

// TestFocusProjectRunsTheBackendsFocusOperation mirrors
// TestFocusRunsTheBackendsFocusOperation for [Project.FocusProject]'s own
// analogue with no task.
func TestFocusProjectRunsTheBackendsFocusOperation(t *testing.T) {
	t.Parallel()
	p := projectSessionsProject(t)
	mustRawEvent(t, p, coordinator, time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC), TypeSessionSpawned, "", SessionSpawned{Agent: "coordinator", Name: "acs-test-coordinator", Backend: "fake", Ref: "ref-coord"})
	mustRawEvent(t, p, coordinator, time.Date(2026, 1, 1, 9, 1, 0, 0, time.UTC), TypeSessionStarted, "", SessionStarted{SessionID: "sess-1"})

	fb := &fakeFocusBackend{fakeBackend: fakeBackend{name: "fake"}}
	p.backendByName = func(name string) (Backend, error) {
		if name != "fake" {
			t.Fatalf("resolveBackend asked for %q, want %q", name, "fake")
		}
		return fb, nil
	}

	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	if err := p.FocusProject(context.Background(), s, "coordinator"); err != nil {
		t.Fatal(err)
	}
	if !fb.focusCalled || fb.focusRef != "ref-coord" {
		t.Errorf("Focus was not run with the session's own ref: called=%v ref=%q", fb.focusCalled, fb.focusRef)
	}
	if want := p.projectSessionTitle("coordinator"); fb.focusTitle != want {
		t.Errorf("Focus was not run with the session's own title: title=%q, want %q", fb.focusTitle, want)
	}
}

func TestFocusProjectRefusesABackendThatCannotFocus(t *testing.T) {
	t.Parallel()
	p := projectSessionsProject(t)
	mustRawEvent(t, p, coordinator, time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC), TypeSessionSpawned, "", SessionSpawned{Agent: "coordinator", Name: "n", Backend: "fake", Ref: "ref-coord"})

	fb := &fakeBackend{name: "fake"} // no Focus method: cannot focus
	p.backendByName = func(string) (Backend, error) { return fb, nil }

	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	if err := p.FocusProject(context.Background(), s, "coordinator"); !errors.Is(err, ErrCannotFocus) {
		t.Errorf("err = %v, want ErrCannotFocus", err)
	}
}

func TestFocusProjectRefusesWithNoLiveSession(t *testing.T) {
	t.Parallel()
	p := projectSessionsProject(t)
	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	if err := p.FocusProject(context.Background(), s, "coordinator"); !errors.Is(err, ErrNoLiveSession) {
		t.Errorf("err = %v, want ErrNoLiveSession (no session at all)", err)
	}
}

// TestFocusProjectRefusesADeadOne proves the acceptance criterion: the focus
// endpoint refuses a project session that has already ended, the same as it
// refuses one that never existed.
func TestFocusProjectRefusesADeadOne(t *testing.T) {
	t.Parallel()
	p := projectSessionsProject(t)
	mustRawEvent(t, p, coordinator, time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC), TypeSessionSpawned, "", SessionSpawned{Agent: "coordinator", Name: "n", Backend: "fake", Ref: "ref-coord"})
	mustRawEvent(t, p, coordinator, time.Date(2026, 1, 1, 9, 10, 0, 0, time.UTC), TypeSessionEnded, "", SessionEnded{})

	fb := &fakeFocusBackend{fakeBackend: fakeBackend{name: "fake"}}
	p.backendByName = func(string) (Backend, error) { return fb, nil }

	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	if err := p.FocusProject(context.Background(), s, "coordinator"); !errors.Is(err, ErrNoLiveSession) {
		t.Errorf("err = %v, want ErrNoLiveSession for an ended session", err)
	}
	if fb.focusCalled {
		t.Error("a dead session must never reach the backend's own Focus")
	}
}

// TestProjectSessionsOrdersCoordinatorFirstAndFillsCanFocus proves the
// dashboard-facing shape: [Project.ProjectSessions] puts the coordinator
// first even though "architect" sorts before it, and fills CanFocus the
// same way [Project.TaskView] fills a task's.
func TestProjectSessionsOrdersCoordinatorFirstAndFillsCanFocus(t *testing.T) {
	t.Parallel()
	p := projectSessionsProject(t)
	mustRawEvent(t, p, Actor{Name: "architect"}, time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC), TypeSessionSpawned, "", SessionSpawned{Agent: "architect", Name: "n-arch", Backend: "fake", Ref: "ref-arch"})
	mustRawEvent(t, p, coordinator, time.Date(2026, 1, 1, 9, 1, 0, 0, time.UTC), TypeSessionSpawned, "", SessionSpawned{Agent: "coordinator", Name: "n-coord", Backend: "fake", Ref: "ref-coord"})

	p.backendByName = func(string) (Backend, error) { return &fakeFocusBackend{fakeBackend: fakeBackend{name: "fake"}}, nil }

	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	views := mustProjectSessions(t, p, s)
	if len(views) != 2 {
		t.Fatalf("len(views) = %d, want 2, got %+v", len(views), views)
	}
	if views[0].Agent != "coordinator" || views[1].Agent != "architect" {
		t.Errorf("order = [%s, %s], want coordinator first", views[0].Agent, views[1].Agent)
	}
	if !views[0].CanFocus || !views[1].CanFocus {
		t.Errorf("CanFocus must be filled: %+v", views)
	}
}

// TestProjectSessionsOmitsAgentTypesWithNoRecordedSession proves that an
// agent type the log never recorded a project session for is left out
// entirely, not given an empty entry.
func TestProjectSessionsOmitsAgentTypesWithNoRecordedSession(t *testing.T) {
	t.Parallel()
	p := projectSessionsProject(t)
	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	if views := mustProjectSessions(t, p, s); len(views) != 0 {
		t.Errorf("views = %+v, want none: no project session was ever recorded", views)
	}
}
