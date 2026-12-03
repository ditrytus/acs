package dashboard

import (
	"encoding/json"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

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

// serverOf returns a server of p on a port of its own.
func serverOf(t *testing.T, p *board.Project) *Server {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	s, err := newServer(p, ln)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.listener.Close() })
	return s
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

	s := serverOf(t, p)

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

// TestHandleProjectSessionCarriesItsSignOfLife checks that a project session
// has the fields of a task's session that say what it does now, and none of
// those of a heartbeat when it has none.
func TestHandleProjectSessionCarriesItsSignOfLife(t *testing.T) {
	p, _, _ := fixture(t)
	mustRawProjectEvent(t, p, "coordinator", board.TypeSessionStarted, board.SessionStarted{SessionID: "sess-coord"})
	s := serverOf(t, p)

	session := func() map[string]any {
		t.Helper()
		status, body := get(t, s, "/api/project")
		if status != http.StatusOK {
			t.Fatalf("status = %d, body = %s", status, body)
		}
		var answer struct {
			Sessions []map[string]any `json:"sessions"`
		}
		if err := json.Unmarshal([]byte(body), &answer); err != nil {
			t.Fatal(err)
		}
		if len(answer.Sessions) != 1 {
			t.Fatalf("sessions = %v, want one", answer.Sessions)
		}
		return answer.Sessions[0]
	}

	before := session()
	for _, key := range []string{"started", "state_since"} {
		if before[key] == nil {
			t.Errorf("session = %v, want %s", before, key)
		}
	}
	for _, key := range []string{"last_activity", "last_tool", "in_tool", "in_tool_since", "process_gone_since"} {
		if _, ok := before[key]; ok {
			t.Errorf("session = %v, want no %s with no heartbeat", before, key)
		}
	}

	// A running call counts only when it started after the session's last
	// event, and the clock of the fixture stands still.
	later := p.Log.Now().Add(time.Minute)
	p.Log.Now = func() time.Time { return later }
	if err := p.RecordToolStart(board.Actor{Name: "coordinator", Session: "sess-coord"}, "", "Bash", "call-1"); err != nil {
		t.Fatal(err)
	}
	running := session()
	if running["in_tool"] != "Bash" || running["in_tool_since"] == nil {
		t.Errorf("session = %v, want the running tool and its start", running)
	}

	if err := p.RecordToolUse(board.Actor{Name: "coordinator", Session: "sess-coord"}, "", "Bash", "call-1"); err != nil {
		t.Fatal(err)
	}
	after := session()
	if after["last_tool"] != "Bash" || after["last_activity"] == nil {
		t.Errorf("session = %v, want the last tool use and its time", after)
	}
}
