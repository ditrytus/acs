package dashboard

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ditrytus/acs/internal/board"
	"github.com/ditrytus/acs/internal/eventlog"
)

func postFocus(t *testing.T, s *Server, body string) (status int, respBody string) {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/api/sessions/focus", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	s.http.Handler.ServeHTTP(rec, req)
	return rec.Code, rec.Body.String()
}

// TestHandleFocusBadJSON checks that a body that does not decode as JSON
// refuses with 400, before it ever runs the focus operation.
func TestHandleFocusBadJSON(t *testing.T) {
	s, _ := newFixtureServer(t)
	s.focus = func(context.Context, *board.Task, string) error {
		t.Fatal("focus must not run for a body that does not decode")
		return nil
	}
	status, body := postFocus(t, s, "{not json")
	if status != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400: %s", status, body)
	}
}

// TestHandleFocusUnknownTask checks that an unknown task refuses with 404,
// the same as every other task endpoint.
func TestHandleFocusUnknownTask(t *testing.T) {
	s, _ := newFixtureServer(t)
	s.focus = func(context.Context, *board.Task, string) error {
		t.Fatal("focus must not run for an unknown task")
		return nil
	}
	status, body := postFocus(t, s, `{"task":"D-999","agent":"developer"}`)
	if status != http.StatusNotFound {
		t.Fatalf("status = %d, want 404: %s", status, body)
	}
}

// TestHandleFocusRefusal checks that a refusal from the focus operation —
// no live session, or a backend that cannot focus — comes back as 409 with
// the engine's own text, the same convention every write endpoint uses,
// even though this one changes nothing on the board.
func TestHandleFocusRefusal(t *testing.T) {
	s, id := newFixtureServer(t)
	var gotTaskID, gotAgent string
	s.focus = func(_ context.Context, t *board.Task, agent string) error {
		gotTaskID, gotAgent = t.ID, agent
		return board.ErrCannotFocus
	}
	status, body := postFocus(t, s, `{"task":"`+id+`","agent":"developer"}`)
	if status != http.StatusConflict {
		t.Fatalf("status = %d, want 409: %s", status, body)
	}
	if gotTaskID != id || gotAgent != "developer" {
		t.Errorf("focus ran with (%q, %q), want (%q, %q)", gotTaskID, gotAgent, id, "developer")
	}
	var resp map[string]string
	if err := json.Unmarshal([]byte(body), &resp); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(resp["error"], board.ErrCannotFocus.Error()) {
		t.Errorf("error = %q, want it to name why", resp["error"])
	}
}

// TestHandleFocusSuccess checks the happy path: 200, an {"ok":true} body,
// and nothing about the task itself in the response — a focus changes
// nothing on the board, so it is not a task write.
func TestHandleFocusSuccess(t *testing.T) {
	s, id := newFixtureServer(t)
	var called bool
	s.focus = func(context.Context, *board.Task, string) error {
		called = true
		return nil
	}
	status, body := postFocus(t, s, `{"task":"`+id+`","agent":"developer"}`)
	if status != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", status, body)
	}
	if !called {
		t.Error("focus was not run")
	}
	if !strings.Contains(body, `"ok": true`) {
		t.Errorf("body = %s, want an ok:true acknowledgement", body)
	}
}

// TestHandleFocusProjectSuccess checks the happy path for a project-scope
// agent type: a body with no task runs [Server.focusProject], not
// [Server.focus] (ACS-124).
func TestHandleFocusProjectSuccess(t *testing.T) {
	s, _ := newFixtureServer(t)
	s.focus = func(context.Context, *board.Task, string) error {
		t.Fatal("a body with no task must not run the task's own focus")
		return nil
	}
	var gotAgent string
	s.focusProject = func(_ context.Context, _ *board.State, agent string) error {
		gotAgent = agent
		return nil
	}
	status, body := postFocus(t, s, `{"agent":"coordinator"}`)
	if status != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", status, body)
	}
	if gotAgent != "coordinator" {
		t.Errorf("focusProject ran with agent %q, want %q", gotAgent, "coordinator")
	}
	if !strings.Contains(body, `"ok": true`) {
		t.Errorf("body = %s, want an ok:true acknowledgement", body)
	}
}

// TestHandleFocusProjectRefusal checks that a refusal from
// [Server.focusProject] — no live session, or a backend that cannot focus —
// comes back as 409, the same convention [TestHandleFocusRefusal] checks
// for a task's own focus.
func TestHandleFocusProjectRefusal(t *testing.T) {
	s, _ := newFixtureServer(t)
	s.focusProject = func(context.Context, *board.State, string) error {
		return board.ErrNoLiveSession
	}
	status, body := postFocus(t, s, `{"agent":"coordinator"}`)
	if status != http.StatusConflict {
		t.Fatalf("status = %d, want 409: %s", status, body)
	}
	var resp map[string]string
	if err := json.Unmarshal([]byte(body), &resp); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(resp["error"], board.ErrNoLiveSession.Error()) {
		t.Errorf("error = %q, want it to name why", resp["error"])
	}
}

// TestFocusUnimplementedBackendsRefuseThroughTheRealEngine checks
// [board.Project.Focus] itself, through the dashboard's own fixture, for a
// backend the dashboard never fakes: "terminal" is a real [board.Backend]
// that does not implement [board.Focuser], so resolving it and finding it
// cannot focus never has to run an external command — safe to exercise
// end-to-end, unlike "cmux".
func TestFocusUnimplementedBackendsRefuseThroughTheRealEngine(t *testing.T) {
	s, _ := newFixtureServer(t)
	e, err := eventlog.New(board.TypeSessionSpawned, "T-1", board.SessionSpawned{
		Agent: "developer", Name: "n", Backend: "terminal", Ref: "terminal:x",
	})
	if err != nil {
		t.Fatal(err)
	}
	e.Actor = "developer"
	created, err := eventlog.New(board.TypeTaskCreated, "T-1", board.TaskCreated{ID: "T-1", Title: "t", Type: "feature", Workflow: "delivery", Status: "new"})
	if err != nil {
		t.Fatal(err)
	}
	folded, err := board.Fold([]eventlog.Event{created, e})
	if err != nil {
		t.Fatal(err)
	}
	task := folded.Tasks["T-1"]

	if err := s.hub.project().Focus(context.Background(), task, "developer"); !errors.Is(err, board.ErrCannotFocus) {
		t.Errorf("err = %v, want ErrCannotFocus", err)
	}
}
