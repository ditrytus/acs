package board

import (
	"strings"
	"testing"
	"time"

	"github.com/ditrytus/acs/internal/eventlog"
)

// mustRawEvent appends one event directly to p's log, at instant when, from
// actor. It is a test's way to record an event that no [Project] method
// exposes, such as session.spawned and session.closed.
func mustRawEvent(t *testing.T, p *Project, actor Actor, when time.Time, typ, subject string, data any) {
	t.Helper()
	p.Log.Now = func() time.Time { return when }
	e, err := eventlog.New(typ, subject, data)
	if err != nil {
		t.Fatal(err)
	}
	e.Actor, e.ActorSession = actor.Name, actor.Session
	if _, err := p.Log.Transact(func([]eventlog.Event) ([]eventlog.Event, error) {
		return []eventlog.Event{e}, nil
	}); err != nil {
		t.Fatal(err)
	}
}

func mustHookOnly(t *testing.T) *Task {
	t.Helper()
	p := personal(t)
	task := mustCreate(t, p, "hook only")
	mustRawEvent(t, p, developer, time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC), TypeSessionStarted, task.ID, SessionStarted{SessionID: "sess-1"})
	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	tt, err := s.Task(task.ID)
	if err != nil {
		t.Fatal(err)
	}
	return tt
}

// TestHistoryViewsCarriesCheckOutput checks that a check.ran event's own
// command output reaches [HistoryEntry.Output], which [Describe]'s summary
// never carries: past the refusal message a failed check gives at the time
// of the move, this is the only place that output is ever shown again.
func TestHistoryViewsCarriesCheckOutput(t *testing.T) {
	t.Parallel()
	p := personal(t)
	task := mustCreate(t, p, "checked")
	mustRawEvent(t, p, coordinator, time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC), TypeCheckRan, task.ID, CheckRan{
		Command: "make check", Pass: false, ExitCode: 1, Duration: "1.2s", Output: "FAIL: something broke\n",
	})
	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	tt, err := s.Task(task.ID)
	if err != nil {
		t.Fatal(err)
	}
	views := historyViews(tt.events)
	var found bool
	for _, v := range views {
		if v.Type != TypeCheckRan {
			continue
		}
		found = true
		if v.Output != "FAIL: something broke\n" {
			t.Errorf("Output = %q, want the check's own output", v.Output)
		}
		if strings.Contains(v.Summary, "something broke") {
			t.Error("Summary must not repeat the full output; that belongs to Output alone")
		}
	}
	if !found {
		t.Fatal("no check.ran entry in history")
	}
}

func TestTaskViewIncludesLinks(t *testing.T) {
	t.Parallel()
	p := personal(t)
	task := mustCreate(t, p, "work")
	if err := p.LinkTask(developer, task.ID, "pr", "https://example.com/pr/1"); err != nil {
		t.Fatal(err)
	}
	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	v := mustTaskView(t, p, s, s.Tasks[task.ID], nil)
	if got := v.Links["pr"]; got != "https://example.com/pr/1" {
		t.Errorf("Links[pr] = %q", got)
	}
}

func TestTaskViewLeavesLinksEmptyWithNone(t *testing.T) {
	t.Parallel()
	p := personal(t)
	task := mustCreate(t, p, "work")
	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	v := mustTaskView(t, p, s, s.Tasks[task.ID], nil)
	if len(v.Links) != 0 {
		t.Errorf("Links = %v, want none", v.Links)
	}
}

func TestSessionViewsHookOnlyHasNoSpawnFields(t *testing.T) {
	t.Parallel()
	tt := mustHookOnly(t)
	views := mustSessionViewsOf(t, tt)
	if len(views) != 1 {
		t.Fatalf("len(views) = %d, want 1", len(views))
	}
	v := views[0]
	if v.Agent != "developer" || v.SessionID != "sess-1" || v.State != "started" {
		t.Errorf("view = %+v", v)
	}
	if v.Name != "" || v.Backend != "" || v.Ref != "" {
		t.Errorf("a hook-only session must have no spawn fields: %+v", v)
	}
}

func TestSessionViewsSpawnOnlyIsSpawned(t *testing.T) {
	t.Parallel()
	p := personal(t)
	task := mustCreate(t, p, "spawn only")
	spawnedAt := time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC)
	mustRawEvent(t, p, coordinator, spawnedAt, TypeSessionSpawned, task.ID, SessionSpawned{Agent: "developer", Name: "acs-t-1-developer", Backend: "cmux", Ref: "workspace:1"})

	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	tt, err := s.Task(task.ID)
	if err != nil {
		t.Fatal(err)
	}
	views := mustSessionViewsOf(t, tt)
	if len(views) != 1 {
		t.Fatalf("len(views) = %d, want 1", len(views))
	}
	v := views[0]
	if v.State != "spawned" || !v.StateSince.Equal(spawnedAt) {
		t.Errorf("view = %+v, want state spawned since %s", v, spawnedAt)
	}
	if v.Name != "acs-t-1-developer" || v.Backend != "cmux" || v.Ref != "workspace:1" {
		t.Errorf("view = %+v, want the spawn record's fields", v)
	}
	if v.SessionID != "" || v.Started != nil {
		t.Errorf("a spawn-only session must have no hook fields: %+v", v)
	}
}

// TestSessionViewsMergeSpawnAndHookByAgent checks that a spawn record and a
// hook session for the same agent fold into one entry, not two, matching
// the architect's answer on ACS-40 (note #499) and ACS-21's own note #522.
func TestSessionViewsMergeSpawnAndHookByAgent(t *testing.T) {
	t.Parallel()
	p := personal(t)
	task := mustCreate(t, p, "merged")
	spawnedAt := time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC)
	startedAt := time.Date(2026, 1, 1, 9, 1, 0, 0, time.UTC)
	waitingAt := time.Date(2026, 1, 1, 9, 5, 0, 0, time.UTC)

	mustRawEvent(t, p, coordinator, spawnedAt, TypeSessionSpawned, task.ID, SessionSpawned{Agent: "developer", Name: "acs-t-1-developer", Backend: "cmux", Ref: "workspace:1"})
	mustRawEvent(t, p, developer, startedAt, TypeSessionStarted, task.ID, SessionStarted{SessionID: "sess-1"})
	mustRawEvent(t, p, developer, waitingAt, TypeSessionWaiting, task.ID, SessionWaiting{SessionID: "sess-1", Message: "needs your permission"})

	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	tt, err := s.Task(task.ID)
	if err != nil {
		t.Fatal(err)
	}
	views := mustSessionViewsOf(t, tt)
	if len(views) != 1 {
		t.Fatalf("len(views) = %d, want 1 merged entry, got %+v", len(views), views)
	}
	v := views[0]
	if v.Name != "acs-t-1-developer" || v.Backend != "cmux" || v.Ref != "workspace:1" {
		t.Errorf("the merged entry lost the spawn record: %+v", v)
	}
	if v.SessionID != "sess-1" || v.State != "waiting" || v.Message != "needs your permission" {
		t.Errorf("the merged entry lost the hook fields: %+v", v)
	}
	if v.Started == nil || !v.Started.Equal(startedAt) {
		t.Errorf("started = %v, want %s", v.Started, startedAt)
	}
}

// TestSessionViewsCloseOverridesHookState checks that a closed spawn record
// wins over whatever the hook events last showed, and that its message
// carries the close result.
func TestSessionViewsCloseOverridesHookState(t *testing.T) {
	t.Parallel()
	p := personal(t)
	task := mustCreate(t, p, "closed")
	spawnedAt := time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC)
	endedAt := time.Date(2026, 1, 1, 9, 30, 0, 0, time.UTC)
	closedAt := time.Date(2026, 1, 1, 9, 31, 0, 0, time.UTC)

	mustRawEvent(t, p, coordinator, spawnedAt, TypeSessionSpawned, task.ID, SessionSpawned{Agent: "developer", Name: "acs-t-1-developer", Backend: "cmux", Ref: "workspace:1"})
	mustRawEvent(t, p, developer, endedAt, TypeSessionEnded, task.ID, SessionEnded{SessionID: "sess-1", Reason: "clear"})
	mustRawEvent(t, p, coordinator, closedAt, TypeSessionClosed, task.ID, SessionClosed{Backend: "cmux", Ref: "workspace:1", Result: CloseClosed})

	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	tt, err := s.Task(task.ID)
	if err != nil {
		t.Fatal(err)
	}
	views := mustSessionViewsOf(t, tt)
	if len(views) != 1 {
		t.Fatalf("len(views) = %d, want 1", len(views))
	}
	v := views[0]
	if v.State != "closed" || !v.StateSince.Equal(closedAt) || v.Message != CloseClosed {
		t.Errorf("view = %+v, want state closed since %s with message %q", v, closedAt, CloseClosed)
	}
}

// TestSessionViewsPairSequentialSessionsByOrder checks that two sessions of
// the same agent, one after the other, become two entries, each paired with
// its own spawn record by time, not collapsed or cross-matched: the case a
// task-scope agent's own workflow always gives, one session at a time, where
// pairing by time gives the same result pairing by position always gave.
func TestSessionViewsPairSequentialSessionsByOrder(t *testing.T) {
	t.Parallel()
	p := personal(t)
	task := mustCreate(t, p, "sequential")

	mustRawEvent(t, p, coordinator, time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC), TypeSessionSpawned, task.ID, SessionSpawned{Agent: "developer", Name: "first", Backend: "cmux", Ref: "workspace:1"})
	mustRawEvent(t, p, developer, time.Date(2026, 1, 1, 9, 1, 0, 0, time.UTC), TypeSessionStarted, task.ID, SessionStarted{SessionID: "sess-1"})
	mustRawEvent(t, p, developer, time.Date(2026, 1, 1, 9, 10, 0, 0, time.UTC), TypeSessionEnded, task.ID, SessionEnded{SessionID: "sess-1"})
	mustRawEvent(t, p, coordinator, time.Date(2026, 1, 1, 9, 11, 0, 0, time.UTC), TypeSessionClosed, task.ID, SessionClosed{Backend: "cmux", Ref: "workspace:1", Result: CloseClosed})

	mustRawEvent(t, p, coordinator, time.Date(2026, 1, 2, 9, 0, 0, 0, time.UTC), TypeSessionSpawned, task.ID, SessionSpawned{Agent: "developer", Name: "second", Backend: "cmux", Ref: "workspace:2"})
	mustRawEvent(t, p, developer, time.Date(2026, 1, 2, 9, 1, 0, 0, time.UTC), TypeSessionStarted, task.ID, SessionStarted{SessionID: "sess-2"})

	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	tt, err := s.Task(task.ID)
	if err != nil {
		t.Fatal(err)
	}
	views := mustSessionViewsOf(t, tt)
	if len(views) != 2 {
		t.Fatalf("len(views) = %d, want 2, got %+v", len(views), views)
	}
	if views[0].Ref != "workspace:1" || views[0].SessionID != "sess-1" || views[0].State != "closed" {
		t.Errorf("first entry = %+v", views[0])
	}
	if views[1].Ref != "workspace:2" || views[1].SessionID != "sess-2" || views[1].State != "started" {
		t.Errorf("second entry = %+v", views[1])
	}
}

// TestSessionViewsSpawnWithNoLaterHookStandsAlone checks that a spawn record
// pairs only with a hook session that started after it: a hook session that
// started before the spawn is not its match merely because the two are the
// only ones of their agent, the position-based bug this reproduces (the
// board history behind ACS-136). The spawn stands alone, state spawned; the
// earlier hook session stands alone too, with no backend.
func TestSessionViewsSpawnWithNoLaterHookStandsAlone(t *testing.T) {
	t.Parallel()
	p := personal(t)
	task := mustCreate(t, p, "spawn without a start")

	mustRawEvent(t, p, developer, time.Date(2026, 1, 1, 8, 0, 0, 0, time.UTC), TypeSessionStarted, task.ID, SessionStarted{SessionID: "sess-early"})
	mustRawEvent(t, p, coordinator, time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC), TypeSessionSpawned, task.ID, SessionSpawned{Agent: "developer", Name: "later", Backend: "cmux", Ref: "workspace:1"})

	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	tt, err := s.Task(task.ID)
	if err != nil {
		t.Fatal(err)
	}
	views := mustSessionViewsOf(t, tt)
	if len(views) != 2 {
		t.Fatalf("len(views) = %d, want 2, got %+v", len(views), views)
	}
	if views[0].SessionID != "sess-early" || views[0].Backend != "" || views[0].Ref != "" {
		t.Errorf("the earlier hook session must stand alone, with no backend: %+v", views[0])
	}
	if views[1].Ref != "workspace:1" || views[1].SessionID != "" || views[1].State != "spawned" {
		t.Errorf("the spawn with no later hook session must stand alone as spawned: %+v", views[1])
	}
}

// TestProjectSessionViewsPairsByTimeNotPosition reproduces this board's own
// history in miniature (ACS-136): two spawns and three hook sessions of one
// project-scope agent, the last hook session after the last spawn, and one
// hook session in between with no spawn of its own (a hand resume records a
// hook session with no session.spawned event at all). Position would pair
// the 2nd hook session with the 2nd spawn and leave the 3rd, live, hook
// session with none; pairing by time instead gives the live session the
// last spawn's own backend and reference.
func TestProjectSessionViewsPairsByTimeNotPosition(t *testing.T) {
	t.Parallel()
	p := projectSessionsProject(t)

	mustRawEvent(t, p, coordinator, time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC), TypeSessionSpawned, "", SessionSpawned{Agent: "coordinator", Name: "first", Backend: "cmux", Ref: "workspace:1"})
	mustRawEvent(t, p, coordinator, time.Date(2026, 1, 1, 9, 1, 0, 0, time.UTC), TypeSessionStarted, "", SessionStarted{SessionID: "sess-1"})
	mustRawEvent(t, p, coordinator, time.Date(2026, 1, 2, 9, 0, 0, 0, time.UTC), TypeSessionStarted, "", SessionStarted{SessionID: "sess-2"})
	mustRawEvent(t, p, coordinator, time.Date(2026, 1, 3, 9, 0, 0, 0, time.UTC), TypeSessionSpawned, "", SessionSpawned{Agent: "coordinator", Name: "second", Backend: "cmux", Ref: "workspace:2"})
	mustRawEvent(t, p, coordinator, time.Date(2026, 1, 3, 9, 1, 0, 0, time.UTC), TypeSessionStarted, "", SessionStarted{SessionID: "sess-3"})

	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	views := ProjectSessionViews(s.events)
	if len(views) != 1 {
		t.Fatalf("len(views) = %d, want 1, got %+v", len(views), views)
	}
	v := views[0]
	if v.SessionID != "sess-3" || v.Backend != "cmux" || v.Ref != "workspace:2" || v.State != "started" {
		t.Errorf("the live session = %+v, want sess-3 carrying the last spawn's own backend and reference", v)
	}
}
