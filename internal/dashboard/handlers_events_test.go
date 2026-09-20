package dashboard

import (
	"encoding/json"
	"net/http"
	"testing"
)

// eventTypes returns the "type" field of every event in body, a JSON array
// of eventView the way [get] returns it, in order — enough for these tests
// to check filtering without decoding the full shape.
func eventTypes(t *testing.T, body string) []string {
	t.Helper()
	var rows []struct {
		Sequence int    `json:"sequence"`
		Type     string `json:"type"`
		Actor    string `json:"actor"`
		Summary  string `json:"summary"`
	}
	if err := json.Unmarshal([]byte(body), &rows); err != nil {
		t.Fatal(err)
	}
	out := make([]string, len(rows))
	for i, r := range rows {
		out[i] = r.Type
	}
	return out
}

func eventSequences(t *testing.T, body string) []int {
	t.Helper()
	var rows []struct {
		Sequence int `json:"sequence"`
	}
	if err := json.Unmarshal([]byte(body), &rows); err != nil {
		t.Fatal(err)
	}
	out := make([]int, len(rows))
	for i, r := range rows {
		out[i] = r.Sequence
	}
	return out
}

// TestHandlerEventsCommaIsOR checks that task, actor and type each accept
// several comma-separated values, an OR, the same convention GET
// /api/tasks's own filters use: the event panel's own multi-value filters
// map straight onto this.
func TestHandlerEventsCommaIsOR(t *testing.T) {
	s, _ := newFixtureServer(t)

	_, body := get(t, s, "/api/events?type=approval.given,task.linked")
	types := eventTypes(t, body)
	if len(types) == 0 {
		t.Fatal("no events matched type=approval.given,task.linked")
	}
	for _, typ := range types {
		if typ != "approval.given" && typ != "task.linked" {
			t.Errorf("got event of type %q, want only approval.given or task.linked", typ)
		}
	}

	_, body = get(t, s, "/api/events?actor=coordinator,human")
	var rows []struct{ Actor string }
	if err := json.Unmarshal([]byte(body), &rows); err != nil {
		t.Fatal(err)
	}
	if len(rows) == 0 {
		t.Fatal("no events matched actor=coordinator,human")
	}
	for _, r := range rows {
		if r.Actor != "coordinator" && r.Actor != "human" {
			t.Errorf("got event from actor %q, want only coordinator or human", r.Actor)
		}
	}
}

// TestHandlerEventsTextSearch checks that q matches a case-insensitive
// substring of the summary, for the event panel's own search box.
func TestHandlerEventsTextSearch(t *testing.T) {
	s, _ := newFixtureServer(t)

	_, body := get(t, s, "/api/events?q=QUOTE")
	seqs := eventSequences(t, body)
	if len(seqs) == 0 {
		t.Fatal("q=QUOTE matched nothing, want a case-insensitive match on the parser task's own title")
	}

	_, body = get(t, s, "/api/events?q=no-such-word-appears-anywhere")
	if seqs := eventSequences(t, body); len(seqs) != 0 {
		t.Errorf("q with no match returned %d events, want 0", len(seqs))
	}
}

// TestHandlerEventsBeforeLoadsOlderEvents checks the event panel's own
// "loads older events on scroll": before, with limit, keeps the last limit
// matching events strictly before that sequence, so paging with before set
// to the smallest sequence already on screen walks backward through
// history without repeating a row.
func TestHandlerEventsBeforeLoadsOlderEvents(t *testing.T) {
	s, _ := newFixtureServer(t)

	_, body := get(t, s, "/api/events?before=21&limit=3")
	page1 := eventSequences(t, body)
	want1 := []int{18, 19, 20}
	if !equalInts(page1, want1) {
		t.Fatalf("first page = %v, want %v", page1, want1)
	}

	_, body = get(t, s, "/api/events?before=18&limit=3")
	page2 := eventSequences(t, body)
	want2 := []int{15, 16, 17}
	if !equalInts(page2, want2) {
		t.Fatalf("second (older) page = %v, want %v", page2, want2)
	}
}

func equalInts(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestHandlerEventsBadBeforeOrAfter(t *testing.T) {
	s, _ := newFixtureServer(t)
	for _, target := range []string{"/api/events?before=nope", "/api/events?after=nope"} {
		status, body := get(t, s, target)
		if status != http.StatusBadRequest {
			t.Errorf("%s: status = %d, want 400: %s", target, status, body)
		}
	}
}
