package dashboard

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestNextRoutes checks the routes of the new page: its shell, its manifest
// with the project's name and icons that the server has, and the old page at
// the root as before.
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
	if old, _ := get("/"); !strings.Contains(old, `src="/app.js"`) {
		t.Errorf("GET / is not the old page: %s", old)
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
