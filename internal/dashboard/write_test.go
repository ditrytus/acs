package dashboard

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// post performs a same-origin, application/json POST against s and returns
// the status and the body.
func post(t *testing.T, s *Server, target, body string) (status int, respBody string) {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, target, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	s.http.Handler.ServeHTTP(rec, req)
	raw, err := io.ReadAll(rec.Result().Body)
	if err != nil {
		t.Fatal(err)
	}
	return rec.Code, string(raw)
}

func TestHandleMoveSuccess(t *testing.T) {
	s, id := newFixtureServer(t)
	status, body := post(t, s, "/api/tasks/"+id+"/move", `{"to":"in-progress"}`)
	if status != http.StatusOK {
		t.Fatalf("status = %d, body = %s", status, body)
	}
	if !strings.Contains(body, `"status": "in-progress"`) {
		t.Errorf("body = %s, want status in-progress", body)
	}
}

func TestHandleMoveRefusalIs409(t *testing.T) {
	s, id := newFixtureServer(t)
	status, body := post(t, s, "/api/tasks/"+id+"/move", `{"to":"no-such-status"}`)
	if status != http.StatusConflict {
		t.Fatalf("status = %d, want 409: %s", status, body)
	}
	if !strings.Contains(body, "error") {
		t.Errorf("body = %s, want an error field", body)
	}
}

func TestHandleMoveUnknownTaskIs409(t *testing.T) {
	s, _ := newFixtureServer(t)
	status, body := post(t, s, "/api/tasks/D-999/move", `{"to":"in-progress"}`)
	if status != http.StatusConflict {
		t.Fatalf("status = %d, want 409 (the engine's own refusal, not a 404): %s", status, body)
	}
}

func TestHandleNote(t *testing.T) {
	s, id := newFixtureServer(t)
	status, body := post(t, s, "/api/tasks/"+id+"/note", `{"text":"from the dashboard"}`)
	if status != http.StatusOK {
		t.Fatalf("status = %d, body = %s", status, body)
	}
	if !strings.Contains(body, "from the dashboard") {
		t.Errorf("body = %s, want the new note", body)
	}
}

func TestHandleAnswerReturnsTheTaskFromItsInterrupt(t *testing.T) {
	s, _ := newFixtureServer(t)
	// D-4 is the fixture's task waiting in a decision interrupt.
	status, body := post(t, s, "/api/tasks/D-4/answer", `{"text":"use library A"}`)
	if status != http.StatusOK {
		t.Fatalf("status = %d, body = %s", status, body)
	}
	if !strings.Contains(body, `"status": "in-progress"`) {
		t.Errorf("body = %s, want it back in in-progress", body)
	}
}

func TestHandleAnswerRefusesAClosedQuestion(t *testing.T) {
	s, _ := newFixtureServer(t)
	status, body := post(t, s, "/api/tasks/D-4/answer", `{"text":"use library A","question":1}`)
	if status != http.StatusConflict {
		t.Fatalf("status = %d, body = %s", status, body)
	}
	for _, want := range []string{`"error": "that question was already answered; the task now asks another"`, `"question_closed": true`} {
		if !strings.Contains(body, want) {
			t.Errorf("body = %s, want %s", body, want)
		}
	}
	if _, after := get(t, s, "/api/tasks/D-4"); !strings.Contains(after, `"status": "awaiting-decision"`) {
		t.Errorf("task = %s, want it still waiting", after)
	}
}

func TestHandleAnswerAcceptsTheOpenQuestion(t *testing.T) {
	s, _ := newFixtureServer(t)
	var task struct {
		QuestionSequence int `json:"question_sequence"`
	}
	_, detail := get(t, s, "/api/tasks/D-4")
	if err := json.Unmarshal([]byte(detail), &task); err != nil {
		t.Fatal(err)
	}
	status, body := post(t, s, "/api/tasks/D-4/answer", fmt.Sprintf(`{"text":"use library A","question":%d}`, task.QuestionSequence))
	if status != http.StatusOK || !strings.Contains(body, `"status": "in-progress"`) {
		t.Errorf("status = %d, body = %s", status, body)
	}
}

func TestHandleAckClearsOpenAssumptions(t *testing.T) {
	s, id := newFixtureServer(t)
	_, before := get(t, s, "/api/tasks")
	if !strings.Contains(before, `"open_assumptions"`) {
		t.Fatalf("fixture setup: expected an open assumption before ack: %s", before)
	}

	status, body := post(t, s, "/api/tasks/"+id+"/ack", `{}`)
	if status != http.StatusOK {
		t.Fatalf("status = %d, body = %s", status, body)
	}

	_, after := get(t, s, "/api/tasks")
	if strings.Contains(after, `"open_assumptions"`) {
		t.Errorf("after ack, no task should still report open_assumptions: %s", after)
	}
}

func TestHandlePrioritySetAndClear(t *testing.T) {
	s, id := newFixtureServer(t)

	status, body := post(t, s, "/api/tasks/"+id+"/priority", `{"priority":5}`)
	if status != http.StatusOK {
		t.Fatalf("status = %d, body = %s", status, body)
	}
	if !strings.Contains(body, `"priority": 5`) {
		t.Errorf("body = %s, want priority 5", body)
	}

	status, body = post(t, s, "/api/tasks/"+id+"/priority", `{"priority":null}`)
	if status != http.StatusOK {
		t.Fatalf("status = %d, body = %s", status, body)
	}
	if strings.Contains(body, `"priority"`) {
		t.Errorf("body = %s, want no priority field once cleared", body)
	}
}

func TestHandlePriorityEmptyBodyClearsIt(t *testing.T) {
	s, id := newFixtureServer(t)
	status, body := post(t, s, "/api/tasks/"+id+"/priority", ``)
	if status != http.StatusOK {
		t.Fatalf("status = %d, body = %s", status, body)
	}
	if strings.Contains(body, `"priority"`) {
		t.Errorf("body = %s, want no priority field for an empty body", body)
	}
}

func TestHandleAckEmptyBodyAcknowledgesEveryOpenAssumption(t *testing.T) {
	s, id := newFixtureServer(t)
	status, body := post(t, s, "/api/tasks/"+id+"/ack", ``)
	if status != http.StatusOK {
		t.Fatalf("status = %d, body = %s", status, body)
	}
}

func TestWriteEndpointGuardedEndToEnd(t *testing.T) {
	s, id := newFixtureServer(t)
	req := httptest.NewRequest(http.MethodPost, "/api/tasks/"+id+"/note", strings.NewReader(`text=hi`))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	s.http.Handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", rec.Code)
	}
}

func TestHandleRejectClosesTheAssumptionWithANote(t *testing.T) {
	s, id := newFixtureServer(t)

	status, body := post(t, s, "/api/tasks/"+id+"/reject", `{"sequence":1,"note":""}`)
	if status != http.StatusConflict {
		t.Errorf("an empty note: status = %d, body = %s, want 409", status, body)
	}
	_, open := get(t, s, "/api/tasks")
	if !strings.Contains(open, `"open_assumptions"`) {
		t.Fatalf("fixture setup: expected an open assumption: %s", open)
	}
	_, needs := get(t, s, "/api/needs-you")
	var seq int
	var v struct {
		Assumptions []struct {
			ID       string `json:"id"`
			Sequence int    `json:"sequence"`
		} `json:"assumptions"`
	}
	if err := json.Unmarshal([]byte(needs), &v); err != nil || len(v.Assumptions) == 0 {
		t.Fatalf("needs-you = %s, err = %v", needs, err)
	}
	seq = v.Assumptions[0].Sequence

	status, body = post(t, s, "/api/tasks/"+v.Assumptions[0].ID+"/reject", fmt.Sprintf(`{"sequence":%d,"note":"no: use B"}`, seq))
	if status != http.StatusOK {
		t.Fatalf("status = %d, body = %s", status, body)
	}
	_, after := get(t, s, "/api/needs-you")
	if strings.Contains(after, `"assumptions"`) {
		t.Errorf("after a rejection, Needs you must hold no assumption: %s", after)
	}
	_, ev := get(t, s, "/api/events")
	if !strings.Contains(ev, "rejected assumption #") || !strings.Contains(ev, "no: use B") {
		t.Errorf("events = %s, want the rejection with its note", ev)
	}
}
