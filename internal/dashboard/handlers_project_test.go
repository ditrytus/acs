package dashboard

import (
	"net"
	"net/http"
	"strings"
	"testing"

	"github.com/ditrytus/acs/internal/board"
	"github.com/ditrytus/acs/internal/eventlog"
)

// mustRawProjectEvent appends one event directly to p's log, with no task
// subject: a project-scope session's own session.spawned or hook event,
// which no [board.Project] method exposes directly outside a real spawn or
// hook call.
func mustRawProjectEvent(t *testing.T, p *board.Project, actor, typ string, data any) {
	t.Helper()
	e, err := eventlog.New(typ, "", data)
	if err != nil {
		t.Fatal(err)
	}
	e.Actor = actor
	if _, err := p.Log.Transact(func([]eventlog.Event) ([]eventlog.Event, error) {
		return []eventlog.Event{e}, nil
	}); err != nil {
		t.Fatal(err)
	}
}

// TestHandleProjectIncludesALiveProjectSession proves ACS-124's API surface:
// GET /api/project's own sessions carries the coordinator's live project
// session, with can_focus filled in.
func TestHandleProjectIncludesALiveProjectSession(t *testing.T) {
	p, _, _ := fixture(t)
	mustRawProjectEvent(t, p, "coordinator", board.TypeSessionSpawned, board.SessionSpawned{
		Agent: "coordinator", Name: "acs-dashtest-coordinator", Backend: "cmux", Ref: "workspace:1",
	})
	mustRawProjectEvent(t, p, "coordinator", board.TypeSessionStarted, board.SessionStarted{SessionID: "sess-coord"})

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	s, err := newServer(p, ln)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.listener.Close() })

	status, body := get(t, s, "/api/project")
	if status != http.StatusOK {
		t.Fatalf("status = %d, body = %s", status, body)
	}
	if !strings.Contains(body, `"agent": "coordinator"`) {
		t.Errorf("body = %s, want the coordinator's own project session", body)
	}
	if !strings.Contains(body, `"state": "started"`) {
		t.Errorf("body = %s, want state started", body)
	}
	if !strings.Contains(body, `"ref": "workspace:1"`) {
		t.Errorf("body = %s, want the session's own ref", body)
	}
}

// TestHandleProjectOmitsSessionsWithNoProjectSession checks the other side:
// the shared fixture has no coordinator session, so sessions must be absent
// (omitempty), not an empty list.
func TestHandleProjectOmitsSessionsWithNoProjectSession(t *testing.T) {
	s, _ := newFixtureServer(t)
	status, body := get(t, s, "/api/project")
	if status != http.StatusOK {
		t.Fatalf("status = %d, body = %s", status, body)
	}
	if strings.Contains(body, `"sessions"`) {
		t.Errorf("body = %s, want no sessions field with no project session recorded", body)
	}
}
