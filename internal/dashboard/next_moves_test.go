package dashboard

import (
	"encoding/json"
	"net/http"
	"slices"
	"testing"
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
		"stuck task":            {{Name: "start", To: "in-progress"}, {Name: "drop", To: "dropped", NoteMandatory: true}},
		"pick the auth library": nil,
		`Add the "quote" parser, and comma handling`: {{Name: "accept", To: "done"}, {Name: "send-back", To: "in-progress", NoteMandatory: true}},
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
