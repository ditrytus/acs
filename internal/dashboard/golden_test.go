package dashboard

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

// goldenCompare compares got against the golden file at path, rewriting the
// golden file when UPDATE_GOLDEN is set, the same convention cmd/acs's own
// output tests use.
func goldenCompare(t *testing.T, path, got string) {
	t.Helper()
	if os.Getenv("UPDATE_GOLDEN") != "" {
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if got != string(want) {
		t.Errorf("output differs from %s:\n%s", path, got)
	}
}

// get performs a GET against handler for target and returns the body,
// normalized so a fixture's temporary root directory reads as "<root>", its
// temporary profile path reads as "<profile>", and this [Server]'s own
// start time reads as "<started>" — the first two come from t.TempDir(), a
// fresh, unique directory on every run, and every profile's chain now
// always names its own path (see [board.Project.Profile]'s implicit
// "builtin" root); the last is the real wall clock at [newServer], not the
// fixture's fixed clock. A golden file must not depend on any of the three.
func get(t *testing.T, s *Server, target string) (status int, body string) {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, target, nil)
	rec := httptest.NewRecorder()
	s.http.Handler.ServeHTTP(rec, req)
	raw, err := io.ReadAll(rec.Result().Body)
	if err != nil {
		t.Fatal(err)
	}
	body = strings.ReplaceAll(string(raw), s.hub.project().Root, "<root>")
	body = strings.ReplaceAll(body, s.hub.project().Profile.Path, "<profile>")
	body = strings.ReplaceAll(body, s.started.Format(time.RFC3339Nano), "<started>")
	return rec.Code, body
}

func newFixtureServer(t *testing.T) (*Server, string) {
	t.Helper()
	p, _, id := fixture(t)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	s, err := newServer(p, ln)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.listener.Close() })
	// The same answer on every system, and no terminal opens.
	s.canOpenTerminal = func() bool { return true }
	s.openTerminal = func(context.Context, string, string) error { return errors.New("a test reached a real terminal") }
	return s, id
}

func TestHandlerGoldenFiles(t *testing.T) {
	s, id := newFixtureServer(t)

	cases := []struct {
		name, target string
	}{
		{"project", "/api/project"},
		{"workflows", "/api/workflows"},
		{"tasks", "/api/tasks"},
		{"task-detail", "/api/tasks/" + id},
		{"events", "/api/events?after=1"}, // after=1 skips project.created, whose timestamp is the real wall clock at board.Init, not the fixture's fixed clock
		{"needs-you", "/api/needs-you"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			status, body := get(t, s, c.target)
			if status != http.StatusOK {
				t.Fatalf("status = %d, body = %s", status, body)
			}
			body = strings.ReplaceAll(body, id, "<parser-id>")
			goldenCompare(t, "testdata/"+c.name+".golden.json", body)
		})
	}
}

func TestHandlerTaskListFilter(t *testing.T) {
	s, id := newFixtureServer(t)
	status, body := get(t, s, "/api/tasks?status=review")
	if status != http.StatusOK {
		t.Fatalf("status = %d, body = %s", status, body)
	}
	if !strings.Contains(body, id) {
		t.Errorf("status=review must keep %s:\n%s", id, body)
	}
	if strings.Contains(body, "stuck task") {
		t.Errorf("status=review must drop a task with a different status:\n%s", body)
	}
}

func TestHandlerTaskDetailNotFound(t *testing.T) {
	s, _ := newFixtureServer(t)
	status, body := get(t, s, "/api/tasks/D-999")
	if status != http.StatusNotFound {
		t.Fatalf("status = %d, want 404: %s", status, body)
	}
	if !strings.Contains(body, "error") {
		t.Errorf("body = %s, want an error field", body)
	}
}

func TestHandlerIndexServesHTML(t *testing.T) {
	s, _ := newFixtureServer(t)
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	s.http.Handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
		t.Errorf("Content-Type = %q, want text/html", ct)
	}
	if !strings.Contains(rec.Body.String(), "/app.js") {
		t.Error("the page must load its own script")
	}
}

// TestHandlerServesStaticAssets checks that the page's own style sheet and
// script, embedded beside index.html, are served with a content type a
// browser accepts them under.
func TestHandlerServesStaticAssets(t *testing.T) {
	s, _ := newFixtureServer(t)
	cases := []struct{ path, wantContentType string }{
		{"/style.css", "text/css"},
		{"/app.js", "text/javascript"},
	}
	for _, c := range cases {
		t.Run(c.path, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, c.path, nil)
			rec := httptest.NewRecorder()
			s.http.Handler.ServeHTTP(rec, req)
			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d", rec.Code)
			}
			if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, c.wantContentType) {
				t.Errorf("Content-Type = %q, want a prefix of %q", ct, c.wantContentType)
			}
		})
	}
}
