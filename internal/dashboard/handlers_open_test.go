package dashboard

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ditrytus/acs/internal/board"
)

func postOpen(t *testing.T, s *Server, id, contentType, origin, body string) (status int, resp map[string]string) {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/api/tasks/"+id+"/open", strings.NewReader(body))
	req.Header.Set("Content-Type", contentType)
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	rec := httptest.NewRecorder()
	s.http.Handler.ServeHTTP(rec, req)
	resp = map[string]string{}
	_ = json.Unmarshal(rec.Body.Bytes(), &resp)
	return rec.Code, resp
}

// recordOpens replaces the server's opener, so that no test opens a window.
func recordOpens(s *Server) *[]string {
	opened := &[]string{}
	s.open = func(path string) error {
		*opened = append(*opened, path)
		return nil
	}
	return opened
}

func link(t *testing.T, s *Server, id, kind, url string) {
	t.Helper()
	if err := s.hub.project().LinkTask(board.Actor{Name: "human"}, id, kind, url); err != nil {
		t.Fatal(err)
	}
}

func fileURL(path string) string {
	return (&url.URL{Scheme: "file", Path: path}).String()
}

func tempPage(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "a page.md")
	if err := os.WriteFile(path, []byte("# A page\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// TestHandleOpenOpensTheStoredLink checks that the server opens the path of
// the task's own link, whatever path the request names.
func TestHandleOpenOpensTheStoredLink(t *testing.T) {
	page, folder := tempPage(t), t.TempDir()
	cases := []struct{ name, url, want string }{
		{"file with a space", fileURL(page), page},
		{"folder", fileURL(folder), folder},
		{"localhost", "file://localhost" + folder, folder},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s, id := newFixtureServer(t)
			opened := recordOpens(s)
			link(t, s, id, "wiki", c.url)
			status, resp := postOpen(t, s, id, "application/json", s.origin, `{"kind":"wiki","path":"/etc/hosts"}`)
			if status != http.StatusOK || resp["path"] != c.want {
				t.Fatalf("answer = %d %v, want 200 with path %q", status, resp, c.want)
			}
			if !slices.Equal(*opened, []string{c.want}) {
				t.Errorf("opened = %q, want [%q]", *opened, c.want)
			}
		})
	}
}

// TestHandleOpenRefusals checks that every link the server cannot open is
// refused with a sentence, and that nothing is opened.
func TestHandleOpenRefusals(t *testing.T) {
	page := tempPage(t)
	gone := filepath.Join(t.TempDir(), "gone.md")
	cases := []struct {
		name, url, body, want string
		status                int
	}{
		{"no such link", "", `{"kind":"wiki"}`, `no link of kind "wiki"`, http.StatusConflict},
		{"no kind", fileURL(page), `{"path":"` + page + `"}`, `no link of kind ""`, http.StatusConflict},
		{"https", "https://example.com/pr/1", `{"kind":"wiki"}`, "not a file link", http.StatusConflict},
		{"plain path", page, `{"kind":"wiki"}`, "not a file link", http.StatusConflict},
		{"relative", "file:page.md", `{"kind":"wiki"}`, "not a file link", http.StatusConflict},
		{"another host", "file://example.com" + page, `{"kind":"wiki"}`, "not a file link", http.StatusConflict},
		{"fragment", fileURL(page) + "#part", `{"kind":"wiki"}`, "not a file link", http.StatusConflict},
		{"query", fileURL(page) + "?v=1", `{"kind":"wiki"}`, "not a file link", http.StatusConflict},
		{"missing file", fileURL(gone), `{"kind":"wiki"}`, "the file does not exist: " + gone, http.StatusConflict},
		{"bad JSON", fileURL(page), `{not json`, "invalid character", http.StatusBadRequest},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s, id := newFixtureServer(t)
			opened := recordOpens(s)
			if c.url != "" {
				link(t, s, id, "wiki", c.url)
			}
			status, resp := postOpen(t, s, id, "application/json", "", c.body)
			if status != c.status || !strings.Contains(resp["error"], c.want) {
				t.Errorf("answer = %d %v, want %d naming %q", status, resp, c.status, c.want)
			}
			if len(*opened) != 0 {
				t.Errorf("opened = %q, want nothing", *opened)
			}
		})
	}
}

// TestHandleOpenRefusesPRLink checks that a pr link with an https URL is
// refused.
func TestHandleOpenRefusesPRLink(t *testing.T) {
	s, id := newFixtureServer(t)
	opened := recordOpens(s)
	link(t, s, id, "pr", "https://example.com/pr/1")
	status, resp := postOpen(t, s, id, "application/json", "", `{"kind":"pr"}`)
	if status != http.StatusConflict || !strings.Contains(resp["error"], "not a file link") {
		t.Errorf("answer = %d %v, want 409 naming a link that is not a file link", status, resp)
	}
	if len(*opened) != 0 {
		t.Errorf("opened = %q, want nothing", *opened)
	}
}

// TestHandleOpenUnknownTask checks that an unknown task refuses with 404.
func TestHandleOpenUnknownTask(t *testing.T) {
	s, _ := newFixtureServer(t)
	opened := recordOpens(s)
	status, resp := postOpen(t, s, "D-999", "application/json", "", `{"kind":"wiki"}`)
	if status != http.StatusNotFound || len(*opened) != 0 {
		t.Errorf("answer = %d %v, opened %q, want 404 and nothing", status, resp, *opened)
	}
}

// TestHandleOpenGuard checks that the guard stops another site's request and
// a request that is not JSON before anything is opened.
func TestHandleOpenGuard(t *testing.T) {
	s, id := newFixtureServer(t)
	opened := recordOpens(s)
	link(t, s, id, "wiki", fileURL(tempPage(t)))
	cases := []struct{ name, contentType, origin string }{
		{"another origin", "application/json", "http://evil.example"},
		{"not JSON", "text/plain", s.origin},
	}
	for _, c := range cases {
		if status, _ := postOpen(t, s, id, c.contentType, c.origin, `{"kind":"wiki"}`); status != http.StatusForbidden {
			t.Errorf("%s: status = %d, want 403", c.name, status)
		}
	}
	if len(*opened) != 0 {
		t.Errorf("opened = %q, want nothing", *opened)
	}
}

// TestHandleOpenOpenerFails checks that a failure of the opener reaches the
// page.
func TestHandleOpenOpenerFails(t *testing.T) {
	s, id := newFixtureServer(t)
	s.open = func(string) error { return errors.New("no application knows it") }
	link(t, s, id, "wiki", fileURL(tempPage(t)))
	status, resp := postOpen(t, s, id, "application/json", "", `{"kind":"wiki"}`)
	if status != http.StatusInternalServerError || !strings.Contains(resp["error"], "no application knows it") {
		t.Errorf("answer = %d %v, want 500 with the opener's own words", status, resp)
	}
}

// TestReadsMarkOpenableLinks checks that both task reads name the link kinds
// that the open endpoint can open.
func TestReadsMarkOpenableLinks(t *testing.T) {
	s, id := newFixtureServer(t)
	link(t, s, id, "wiki", "file:///nowhere/page.md")
	link(t, s, id, "design", "file:///nowhere/design")
	link(t, s, id, "pr", "https://example.com/pr/1")
	want := []string{"design", "wiki"}

	var detail struct {
		Openable []string `json:"openable_links"`
	}
	_, body := get(t, s, "/api/tasks/"+id)
	if err := json.Unmarshal([]byte(body), &detail); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(detail.Openable, want) {
		t.Errorf("detail openable_links = %q, want %q", detail.Openable, want)
	}

	var list []struct {
		ID       string   `json:"id"`
		Openable []string `json:"openable_links"`
	}
	_, body = get(t, s, "/api/tasks")
	if err := json.Unmarshal([]byte(body), &list); err != nil {
		t.Fatal(err)
	}
	for _, item := range list {
		expected := []string(nil)
		if item.ID == id {
			expected = want
		}
		if !slices.Equal(item.Openable, expected) {
			t.Errorf("%s openable_links = %q, want %q", item.ID, item.Openable, expected)
		}
	}
}

// TestOpenWithSystem checks that the opener of this system gets the path as
// its one argument, and that its failure carries what it printed.
func TestOpenWithSystem(t *testing.T) {
	name := "xdg-open"
	if runtime.GOOS == "darwin" {
		name = "open"
	}
	bin := t.TempDir()
	log := filepath.Join(bin, "log")
	script := "#!/bin/sh\necho \"$#:$1\" >>'" + log + "'\ncase \"$1\" in *bad*) echo 'no application' >&2; exit 3;; esac\n"
	if err := os.WriteFile(filepath.Join(bin, name), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

	if err := openWithSystem("/tmp/a page.md"); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "1:/tmp/a page.md\n" {
		t.Errorf("opener got %q", got)
	}
	if err := openWithSystem("/tmp/bad"); err == nil || !strings.Contains(err.Error(), "no application") {
		t.Errorf("error = %v, want it to carry the opener's output", err)
	}
}

// startedTask gives the fixture task the working folder dir, as
// worktree.create does, or none when dir is empty.
func startedTask(t *testing.T, s *Server, id, dir string) {
	t.Helper()
	ran := board.ActionRan{Action: "worktree.create", Pass: true, Workdir: dir}
	if dir == "" {
		ran = board.ActionRan{Action: "worktree.remove", Pass: true, ClearWorkdir: true}
	}
	appendRawEvent(t, s.hub.project(), board.TypeActionRan, id, "coordinator", ran)
}

type terminalAsk struct{ name, dir string }

func recordTerminals(s *Server) *[]terminalAsk {
	asked := &[]terminalAsk{}
	s.openTerminal = func(_ context.Context, name, dir string) error {
		*asked = append(*asked, terminalAsk{name, dir})
		return nil
	}
	s.canOpenTerminal = func() bool { return true }
	return asked
}

// TestHandleOpenWorkdir checks that both ways open the folder that the task
// records, and that the board gets no event.
func TestHandleOpenWorkdir(t *testing.T) {
	s, id := newFixtureServer(t)
	opened, terminals := recordOpens(s), recordTerminals(s)
	dir := t.TempDir()
	startedTask(t, s, id, dir)
	before := eventCount(t, s)

	for _, way := range []string{"files", "terminal"} {
		status, resp := postOpen(t, s, id, "application/json", "", `{"workdir":"`+way+`"}`)
		if status != http.StatusOK || resp["path"] != dir {
			t.Fatalf("%s: answer = %d %v, want 200 with path %q", way, status, resp, dir)
		}
	}
	if !slices.Equal(*opened, []string{dir}) {
		t.Errorf("opened = %q, want [%q]", *opened, dir)
	}
	if want := []terminalAsk{{id + " folder", dir}}; !slices.Equal(*terminals, want) {
		t.Errorf("terminals = %v, want %v", *terminals, want)
	}
	if after := eventCount(t, s); after != before {
		t.Errorf("events = %d, want %d: opening a folder writes no event", after, before)
	}
}

// TestHandleOpenWorkdirRefusals checks each refusal, and that a request with
// a path or a kind opens nothing.
func TestHandleOpenWorkdirRefusals(t *testing.T) {
	dir := t.TempDir()
	gone := filepath.Join(dir, "gone")
	file := tempPage(t)
	cases := []struct {
		name, workdir, body, want string
		status                    int
	}{
		{"a path", dir, `{"workdir":"files","path":"/etc"}`, "no kind and no path", http.StatusBadRequest},
		{"an empty path", dir, `{"workdir":"terminal","path":""}`, "no kind and no path", http.StatusBadRequest},
		{"a kind", dir, `{"workdir":"files","kind":"wiki"}`, "no kind and no path", http.StatusBadRequest},
		{"an unknown way", dir, `{"workdir":"editor"}`, "workdir must be", http.StatusBadRequest},
		{"no working folder", "", `{"workdir":"files"}`, "has no working folder", http.StatusConflict},
		{"a relative folder", "-a/b", `{"workdir":"files"}`, "not an absolute path: -a/b", http.StatusConflict},
		{"a folder that is gone", gone, `{"workdir":"files"}`, "the folder does not exist: " + gone, http.StatusConflict},
		{"a file", file, `{"workdir":"terminal"}`, "not a folder: " + file, http.StatusConflict},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s, id := newFixtureServer(t)
			opened, terminals := recordOpens(s), recordTerminals(s)
			startedTask(t, s, id, c.workdir)
			status, resp := postOpen(t, s, id, "application/json", "", c.body)
			if status != c.status || !strings.Contains(resp["error"], c.want) {
				t.Errorf("answer = %d %v, want %d naming %q", status, resp, c.status, c.want)
			}
			if len(*opened)+len(*terminals) != 0 {
				t.Errorf("opened %q and %v, want nothing", *opened, *terminals)
			}
		})
	}
}

// TestReadsMarkOpenableWorkdir checks that both reads say how the working
// folder can be opened, and say nothing for a task with no folder.
func TestReadsMarkOpenableWorkdir(t *testing.T) {
	for _, terminal := range []bool{true, false} {
		s, id := newFixtureServer(t)
		s.canOpenTerminal = func() bool { return terminal }
		startedTask(t, s, id, "/nowhere/worktree")
		want := []string{"files"}
		if terminal {
			want = append(want, "terminal")
		}

		var detail struct {
			Openable []string `json:"openable_workdir"`
		}
		_, body := get(t, s, "/api/tasks/"+id)
		if err := json.Unmarshal([]byte(body), &detail); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(detail.Openable, want) {
			t.Errorf("terminal %v: detail openable_workdir = %q, want %q", terminal, detail.Openable, want)
		}

		var list []struct {
			ID       string   `json:"id"`
			Openable []string `json:"openable_workdir"`
		}
		_, body = get(t, s, "/api/tasks")
		if err := json.Unmarshal([]byte(body), &list); err != nil {
			t.Fatal(err)
		}
		for _, item := range list {
			expected := []string(nil)
			if item.ID == id {
				expected = want
			}
			if !slices.Equal(item.Openable, expected) {
				t.Errorf("terminal %v: %s openable_workdir = %q, want %q", terminal, item.ID, item.Openable, expected)
			}
		}
	}
}

func eventCount(t *testing.T, s *Server) int {
	t.Helper()
	events, err := s.hub.project().Log.ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	return len(events)
}

// TestHandleOpenWorkdirTerminalRefusal checks that a system with no terminal
// is a refusal, status 409, and not a failure of the server.
func TestHandleOpenWorkdirTerminalRefusal(t *testing.T) {
	s, id := newFixtureServer(t)
	recordOpens(s)
	s.openTerminal = s.defaultOpenTerminal
	s.hasTerminalApp = func() bool { return false }
	s.openTerminalApp = func(string) error { return errNoTerminal }
	t.Setenv("ACS_BACKEND", "none")
	startedTask(t, s, id, t.TempDir())
	status, resp := postOpen(t, s, id, "application/json", "", `{"workdir":"terminal"}`)
	if status != http.StatusConflict || !strings.Contains(resp["error"], "no terminal") {
		t.Errorf("answer = %d %v, want 409 saying that the system knows no terminal", status, resp)
	}
}

// TestDefaultOpenTerminalFallsBackToTheSystem checks that a backend with no
// terminal, and a backend that cannot be chosen, both give the system's
// terminal application, and that the read agrees with the open.
func TestDefaultOpenTerminalFallsBackToTheSystem(t *testing.T) {
	for _, backend := range []string{"none", "no-such-backend"} {
		t.Run(backend, func(t *testing.T) {
			t.Setenv("ACS_BACKEND", backend)
			s, id := newFixtureServer(t)
			var dirs []string
			s.openTerminalApp = func(dir string) error { dirs = append(dirs, dir); return nil }
			s.hasTerminalApp = func() bool { return true }
			s.openTerminal, s.canOpenTerminal = s.defaultOpenTerminal, s.defaultCanOpenTerminal
			dir := t.TempDir()
			startedTask(t, s, id, dir)
			if !s.canOpenTerminal() {
				t.Error("canOpenTerminal is false while the system has a terminal")
			}
			if status, resp := postOpen(t, s, id, "application/json", "", `{"workdir":"terminal"}`); status != http.StatusOK {
				t.Fatalf("answer = %d %v, want 200", status, resp)
			}
			if !slices.Equal(dirs, []string{dir}) {
				t.Errorf("terminal application opened %q, want [%q]", dirs, dir)
			}
			s.hasTerminalApp = func() bool { return false }
			if s.canOpenTerminal() {
				t.Error("canOpenTerminal is true with no terminal on the system")
			}
		})
	}
}

// TestHandleOpenWorkdirTerminalThatDoesNotAnswer checks that the server gives
// up on a terminal that does not open, and answers with the failure.
func TestHandleOpenWorkdirTerminalThatDoesNotAnswer(t *testing.T) {
	s, id := newFixtureServer(t)
	s.terminalWait = 20 * time.Millisecond
	s.openTerminal = func(ctx context.Context, _, _ string) error {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(5 * time.Second):
			return nil
		}
	}
	startedTask(t, s, id, t.TempDir())
	status, resp := postOpen(t, s, id, "application/json", "", `{"workdir":"terminal"}`)
	if status != http.StatusInternalServerError || !strings.Contains(resp["error"], "deadline exceeded") {
		t.Errorf("answer = %d %v, want 500 saying that the deadline passed", status, resp)
	}
}
