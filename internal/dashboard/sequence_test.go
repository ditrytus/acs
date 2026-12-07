package dashboard

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
)

// The page tells how far it has drawn from the answers it loaded, so each
// read of the board names the last event of the state it was built from.
func TestReadEndpointsNameTheirLastSequence(t *testing.T) {
	p, _, id := fixture(t)
	s := newTestServer(t, p)
	st, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	want := strconv.Itoa(mustEvents(t, st)[len(mustEvents(t, st))-1].Seq())
	for _, path := range []string{"/api/project", "/api/workflows", "/api/tasks", "/api/tasks/" + id, "/api/needs-you"} {
		rec := httptest.NewRecorder()
		s.routes().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if got := rec.Header().Get("X-Acs-Sequence"); got != want {
			t.Errorf("%s: X-Acs-Sequence = %q, want %q", path, got, want)
		}
	}
}

// subscribersAtFlush records how many subscribers the hub had when the
// stream's answer first left the server.
type subscribersAtFlush struct {
	*httptest.ResponseRecorder
	hub     *hub
	seen    int
	flushed func()
}

func (w *subscribersAtFlush) Flush() {
	w.hub.mu.Lock()
	w.seen = len(w.hub.subs)
	w.hub.mu.Unlock()
	w.flushed()
}

// A client that has the stream's answer reloads the board. An event written
// after that reload has to reach it, so it must be subscribed by then.
func TestStreamSubscribesBeforeItAnswers(t *testing.T) {
	p, _, _ := fixture(t)
	s := newTestServer(t, p)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	w := &subscribersAtFlush{ResponseRecorder: httptest.NewRecorder(), hub: s.hub, flushed: cancel}
	s.handleStream(w, httptest.NewRequest(http.MethodGet, "/api/stream", nil).WithContext(ctx))
	if w.seen != 1 {
		t.Fatalf("subscribers when the answer was sent = %d, want 1", w.seen)
	}
}
