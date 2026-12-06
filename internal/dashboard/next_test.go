package dashboard

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ditrytus/acs/internal/board"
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

// TestNextIcon checks the icon of the page: the emoji of the project as a
// picture that the browser can keep, and the icon file for a project with no
// emoji.
func TestNextIcon(t *testing.T) {
	s, _ := newFixtureServer(t)
	routes := s.routes()
	get := func(path, etag string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, path, nil)
		if etag != "" {
			req.Header.Set("If-None-Match", etag)
		}
		routes.ServeHTTP(rec, req)
		return rec
	}
	// setEmoji changes acs.yaml of the running server, as a human does.
	setEmoji := func(emoji string) {
		t.Helper()
		file := filepath.Join(s.hub.project().Root, board.ConfigFile)
		config, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		before, _, _ := strings.Cut(string(config), "emoji:")
		if err := os.WriteFile(file, []byte(before+"emoji: "+emoji+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	icons := func() []manifestIcon {
		t.Helper()
		var m webManifest
		if err := json.Unmarshal(get("/next/manifest.webmanifest", "").Body.Bytes(), &m); err != nil {
			t.Fatal(err)
		}
		return m.Icons
	}

	if shell := get("/next/", "").Body.String(); !strings.Contains(shell, `<link rel="icon" href="/next/icon">`) {
		t.Errorf("the page does not name /next/icon as its icon: %s", shell)
	}
	plain := get("/next/icon", "")
	if ct := plain.Header().Get("Content-Type"); ct != "image/png" {
		t.Errorf("icon with no emoji: Content-Type = %q, want image/png", ct)
	}
	if file := get("/next/icon-192.png", ""); !bytes.Equal(plain.Body.Bytes(), file.Body.Bytes()) {
		t.Error("icon with no emoji is not icon-192.png")
	}

	setEmoji("🍎")
	rec := get("/next/icon", "")
	if ct := rec.Header().Get("Content-Type"); rec.Code != http.StatusOK || ct != "image/svg+xml" {
		t.Fatalf("icon: %d %q, want 200 image/svg+xml", rec.Code, ct)
	}
	if !strings.Contains(rec.Body.String(), ">🍎</text>") {
		t.Errorf("icon does not hold the emoji: %s", rec.Body)
	}
	etag := rec.Header().Get("ETag")
	if cc := rec.Header().Get("Cache-Control"); cc != "no-cache" || etag == "" {
		t.Errorf("icon: Cache-Control = %q, ETag = %q, want a cached answer that is checked again", cc, etag)
	}
	if again := get("/next/icon", etag); again.Code != http.StatusNotModified {
		t.Errorf("icon with its ETag: %d, want 304", again.Code)
	}
	for _, icon := range icons() {
		if icon.Src != "/next/icon" || icon.Type != "image/svg+xml" {
			t.Errorf("manifest icon = %+v, want the emoji's picture", icon)
		}
	}

	setEmoji("🍐")
	if changed := get("/next/icon", etag); changed.Code != http.StatusOK {
		t.Errorf("icon of a changed emoji with the old ETag: %d, want 200", changed.Code)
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

// TestOldPageIsNotServed checks that the addresses of the shell, the script,
// the style sheet and the load gate of the removed dashboard page answer 404.
func TestOldPageIsNotServed(t *testing.T) {
	s, _ := newFixtureServer(t)
	for _, path := range []string{"/index.html", "/app.js", "/style.css", "/load_gate.js"} {
		rec := httptest.NewRecorder()
		s.http.Handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusNotFound {
			t.Errorf("GET %s: %d, want 404", path, rec.Code)
		}
	}
}
