package dashboard

import (
	"bytes"
	"encoding/json"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/ditrytus/acs/internal/board"
	"github.com/ditrytus/acs/internal/eventlog"
	"github.com/ditrytus/acs/internal/harness"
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

	s := newTestServer(t, p)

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

func TestHandleProjectSessionCarriesItsBackgroundWork(t *testing.T) {
	p, _, _ := fixture(t)
	mustRawProjectEvent(t, p, "coordinator", board.TypeSessionStarted, board.SessionStarted{SessionID: "sess-coord"})
	mustRawProjectEvent(t, p, "coordinator", board.TypeSessionStopped, board.SessionStopped{
		SessionID:  "sess-coord",
		Background: &[]harness.BackgroundWork{{Kind: harness.WorkCommand, ID: "c1", Text: "acs wait"}},
	})

	status, body := get(t, newTestServer(t, p), "/api/project")
	if status != http.StatusOK {
		t.Fatalf("status = %d, body = %s", status, body)
	}
	var v struct {
		Sessions []struct {
			Background board.SessionBackground `json:"background"`
		} `json:"sessions"`
	}
	if err := json.Unmarshal([]byte(body), &v); err != nil {
		t.Fatal(err)
	}
	want := board.SessionBackground{Known: true, Work: []harness.BackgroundWork{{Kind: harness.WorkCommand, ID: "c1", Text: "acs wait"}}}
	if len(v.Sessions) != 1 || !reflect.DeepEqual(v.Sessions[0].Background, want) {
		t.Errorf("sessions = %+v, want one with %+v", v.Sessions, want)
	}
}

func TestHandleTaskDetailSessionCarriesTheFourKindsOfWork(t *testing.T) {
	p, _, id := fixture(t)
	work := []harness.BackgroundWork{
		{Kind: harness.WorkCommand, ID: "c", Text: "make"},
		{Kind: harness.WorkMonitor, ID: "m", Text: "tail"},
		{Kind: harness.WorkSubagent, ID: "a", Text: "read"},
		{Kind: harness.WorkScheduled, ID: "s", Text: "look", Schedule: "*/5 * * * *"},
	}
	developer := board.Actor{Name: "developer", Session: "sess-dev"}
	if err := p.RecordHook(developer, id, harness.HookStop, harness.HookData{SessionID: "sess-dev", BackgroundReported: true, Background: work}); err != nil {
		t.Fatal(err)
	}

	status, body := get(t, newTestServer(t, p), "/api/tasks/"+id)
	if status != http.StatusOK {
		t.Fatalf("status = %d, body = %s", status, body)
	}
	var v struct {
		Sessions []struct {
			Agent      string                  `json:"agent"`
			Background board.SessionBackground `json:"background"`
		} `json:"sessions"`
	}
	if err := json.Unmarshal([]byte(body), &v); err != nil {
		t.Fatal(err)
	}
	want := board.SessionBackground{Known: true, Work: work}
	for _, sess := range v.Sessions {
		if sess.Agent == "developer" && reflect.DeepEqual(sess.Background, want) {
			return
		}
	}
	t.Errorf("sessions = %+v, want a developer session with %+v", v.Sessions, want)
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
	s := newTestServer(t, p)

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
	for _, key := range []string{"last_activity", "last_tool", "in_tool", "in_tool_since", "subagent", "process_gone_since"} {
		if _, ok := before[key]; ok {
			t.Errorf("session = %v, want no %s with no heartbeat", before, key)
		}
	}

	// A running call counts only when it started after the session's last
	// event, and the clock of the fixture stands still.
	later := p.Log.Now().Add(time.Minute)
	p.Log.Now = func() time.Time { return later }
	if err := p.RecordToolStart(board.Actor{Name: "coordinator", Session: "sess-coord"}, "", "Bash", "call-1", ""); err != nil {
		t.Fatal(err)
	}
	running := session()
	if running["in_tool"] != "Bash" || running["in_tool_since"] == nil {
		t.Errorf("session = %v, want the running tool and its start", running)
	}

	if err := p.RecordToolUse(board.Actor{Name: "coordinator", Session: "sess-coord"}, "", "Bash", "call-1", ""); err != nil {
		t.Fatal(err)
	}
	after := session()
	if after["last_tool"] != "Bash" || after["last_activity"] == nil {
		t.Errorf("session = %v, want the last tool use and its time", after)
	}

	if err := p.RecordToolStart(board.Actor{Name: "coordinator", Session: "sess-coord"}, "", "Read", "call-2", "a1"); err != nil {
		t.Fatal(err)
	}
	if sub, _ := session()["subagent"].(map[string]any); sub["in_tool"] != "Read" || sub["in_tool_since"] == nil {
		t.Errorf("subagent = %v, want its running tool and its start", sub)
	}
}

// TestHandleTaskSessionsCarryTheCallOfASubagent checks that the list and the
// detail of a task give the call of a subagent apart from the session's own.
func TestHandleTaskSessionsCarryTheCallOfASubagent(t *testing.T) {
	p, _, id := fixture(t)
	developer := board.Actor{Name: "developer", Session: "sess-dev"}
	if err := p.RecordHook(developer, id, harness.HookStop, harness.HookData{SessionID: "sess-dev"}); err != nil {
		t.Fatal(err)
	}
	if err := p.RecordToolStart(developer, id, "Read", "call-1", "a1"); err != nil {
		t.Fatal(err)
	}
	s := newTestServer(t, p)

	for _, path := range []string{"/api/tasks", "/api/tasks/" + id} {
		status, body := get(t, s, path)
		if status != http.StatusOK {
			t.Fatalf("%s: status = %d, body = %s", path, status, body)
		}
		var compact bytes.Buffer
		if err := json.Compact(&compact, []byte(body)); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(compact.String(), `"subagent":{"in_tool":"Read","in_tool_since":`) {
			t.Errorf("%s = %s, want the call of the subagent", path, body)
		}
	}
}

func TestHandleSessionsCarryTheOriginOfTheirTurn(t *testing.T) {
	p, _, id := fixture(t)
	mustRawProjectEvent(t, p, "coordinator", board.TypeSessionStarted, board.SessionStarted{SessionID: "sess-coord"})
	mustRawProjectEvent(t, p, "coordinator", board.TypeSessionTurnStarted, board.SessionTurnStarted{SessionID: "sess-coord", Origin: harness.OriginBackground})
	developer := board.Actor{Name: "developer", Session: "sess-dev"}
	if err := p.RecordHook(developer, id, harness.HookTurnStart, harness.HookData{SessionID: "sess-dev"}); err != nil {
		t.Fatal(err)
	}
	s := newTestServer(t, p)

	for path, want := range map[string]string{
		"/api/project":     `"turn_origin": "background"`,
		"/api/tasks/" + id: `"turn_origin": "unknown"`,
	} {
		status, body := get(t, s, path)
		if status != http.StatusOK || !strings.Contains(body, want) {
			t.Errorf("%s: status %d, body = %s, want %s", path, status, body, want)
		}
	}
}
