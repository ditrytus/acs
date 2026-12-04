package dashboard

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestNextRoutes checks the routes of the page: its shell, and its manifest
// with the project's name and icons that the server has.
func TestNextRoutes(t *testing.T) {
	s, _ := newFixtureServer(t)
	srv := httptest.NewServer(s.routes())
	defer srv.Close()

	get := func(path string) (string, string) {
		t.Helper()
		res, err := http.Get(srv.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		body, err := io.ReadAll(res.Body)
		if err != nil {
			t.Fatal(err)
		}
		if res.StatusCode != http.StatusOK {
			t.Fatalf("GET %s: %d: %s", path, res.StatusCode, body)
		}
		return string(body), res.Header.Get("Content-Type")
	}

	if shell, _ := get("/next/"); !strings.Contains(shell, `href="/next/manifest.webmanifest"`) {
		t.Errorf("GET /next/ is not the new shell: %s", shell)
	}
	body, contentType := get("/next/manifest.webmanifest")
	if contentType != "application/manifest+json" {
		t.Errorf("manifest Content-Type = %q", contentType)
	}
	var manifest struct {
		Name     string `json:"name"`
		StartURL string `json:"start_url"`
		Display  string `json:"display"`
		Icons    []struct {
			Src string `json:"src"`
		} `json:"icons"`
	}
	if err := json.Unmarshal([]byte(body), &manifest); err != nil {
		t.Fatal(err)
	}
	if want := s.hub.project().Config.Name; want == "" || manifest.Name != want {
		t.Errorf("manifest name = %q, want the project's name %q", manifest.Name, want)
	}
	if manifest.StartURL != "/next/" || manifest.Display != "standalone" {
		t.Errorf("manifest start_url = %q, display = %q", manifest.StartURL, manifest.Display)
	}
	if len(manifest.Icons) != 2 {
		t.Fatalf("manifest icons = %v, want two", manifest.Icons)
	}
	for _, icon := range manifest.Icons {
		if _, ct := get(icon.Src); ct != "image/png" {
			t.Errorf("GET %s: Content-Type = %q", icon.Src, ct)
		}
	}
}

// TestRootRedirect checks that the root address, and a link to a task in its
// query form, lead to the page.
func TestRootRedirect(t *testing.T) {
	s, _ := newFixtureServer(t)
	cases := []struct{ path, want string }{
		{"/", "/next/"},
		{"/?select=D-1", "/next/#task=D-1"},
		{"/?select=D-1&open_move=start", "/next/#task=D-1"},
		{"/?select=a%26b%20c", "/next/#task=a%26b+c"},
		{"/?view=workflows", "/next/"},
	}
	for _, c := range cases {
		rec := httptest.NewRecorder()
		s.http.Handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, c.path, nil))
		if got := rec.Header().Get("Location"); rec.Code != http.StatusFound || got != c.want {
			t.Errorf("GET %s: %d to %q, want %d to %q", c.path, rec.Code, got, http.StatusFound, c.want)
		}
	}
}

// TestOldPageIsNotServed checks that no address answers with a file of the
// page that the root address had before.
func TestOldPageIsNotServed(t *testing.T) {
	s, _ := newFixtureServer(t)
	for _, path := range []string{"/index.html", "/app.js", "/style.css", "/load_gate.js", "/static/app.js", "/next/dependency_view.js"} {
		rec := httptest.NewRecorder()
		s.http.Handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusNotFound {
			t.Errorf("GET %s: %d, want 404", path, rec.Code)
		}
	}
}
