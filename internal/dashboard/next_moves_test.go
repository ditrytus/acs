package dashboard

import (
	"encoding/json"
	"net/http"
	"slices"
	"testing"

	"github.com/ditrytus/acs/internal/board"
)

// TestTaskListMoves checks the moves that the list answer gives each task: the
// ones whose restrict names the human, in the profile's order, each with
// whether it needs a note.
func TestTaskListMoves(t *testing.T) {
	s, _ := newFixtureServer(t)
	status, body := get(t, s, "/api/tasks")
	if status != http.StatusOK {
		t.Fatalf("status = %d: %s", status, body)
	}
	var list []struct {
		Title string     `json:"title"`
		Moves []moveView `json:"moves"`
	}
	if err := json.Unmarshal([]byte(body), &list); err != nil {
		t.Fatal(err)
	}
	want := map[string][]moveView{
		"prep task":             nil,
		"stuck task":            {{Name: "start", To: "in-progress", Shortcut: 1}, {Name: "drop", To: "dropped", NoteMandatory: true, Shortcut: 2}},
		"pick the auth library": nil,
		`Add the "quote" parser, and comma handling`: {{Name: "accept", To: "done", Shortcut: 1}, {Name: "send-back", To: "in-progress", NoteMandatory: true, Shortcut: 2}},
	}
	if len(list) != len(want) {
		t.Fatalf("%d tasks, want %d: %s", len(list), len(want), body)
	}
	for _, item := range list {
		if !slices.Equal(item.Moves, want[item.Title]) {
			t.Errorf("%s moves = %+v, want %+v", item.Title, item.Moves, want[item.Title])
		}
	}
}

// TestHandleMoveTakesTheNamedTransition checks a move that the page sends
// after the task left the move's status: send-back and unblock both lead to
// in-progress, so the target alone would make the other move.
func TestHandleMoveTakesTheNamedTransition(t *testing.T) {
	s, id := newFixtureServer(t)
	for _, to := range []string{"in-progress", "blocked"} {
		if _, err := s.hub.project().MoveTask(human, board.Move{ID: id, To: to}); err != nil {
			t.Fatal(err)
		}
	}
	move := "/api/tasks/" + id + "/move"

	status, answer := post(t, s, move, `{"to":"in-progress","transition":"send-back","note":"one finding"}`)
	if status != http.StatusConflict {
		t.Fatalf("send-back of a blocked task: status = %d, want 409: %s", status, answer)
	}
	status, answer = post(t, s, move, `{"to":"in-progress","transition":"unblock"}`)
	if status != http.StatusOK {
		t.Fatalf("unblock: status = %d: %s", status, answer)
	}
}
