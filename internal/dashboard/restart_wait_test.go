package dashboard

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/ditrytus/acs/internal/board"
)

const slowProfileYAML = `
profile: dash-restart
agents:
  coordinator: {model: opus}
task_types: {feature: delivery}
actions:
  slow: {run: slow.sh}
workflows:
  delivery:
    statuses:
      new:  {category: todo, owner: coordinator}
      done: {category: done, final: true}
    transitions:
      finish: {from: new, to: done, restrict: human, validate: [{check: "sleep ${FIRST:-0}"}], actions: [slow]}
`

type response struct {
	status int
	body   string
}

// slowMove serves a project whose only move runs script, posts that move, and
// returns when the script runs. The script runs with its folder as dir.
func slowMove(t *testing.T, script string) (s *Server, dir, id string, answered <-chan response) {
	t.Helper()
	dir = t.TempDir()
	path := filepath.Join(dir, "profile.yaml")
	files := map[string]string{
		path:                          slowProfileYAML,
		filepath.Join(dir, "slow.sh"): "cd '" + dir + "'\necho $$ >pid.tmp && mv pid.tmp pid\n" + script + "\n",
	}
	for file, text := range files {
		if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	cfg := board.Config{Name: "restart", Prefix: "R", Profile: path, Checkpoint: board.CheckpointOff, Fixture: true}
	p, err := board.Init(t.TempDir(), cfg, func(string) string { return "" })
	if err != nil {
		t.Fatal(err)
	}
	task, err := p.CreateTask(board.Actor{Name: "human"}, board.NewTask{Title: "work", Type: "feature"})
	if err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	s, err = newServer(p, ln)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.listener.Close() })

	done := make(chan response, 1)
	go func() {
		status, body := post(t, s, "/api/tasks/"+task.ID+"/move", `{"to":"done"}`)
		done <- response{status, body}
	}()
	deadline := time.Now().Add(20 * time.Second)
	for {
		if _, err := os.Stat(filepath.Join(dir, "pid")); err == nil {
			return s, dir, task.ID, done
		}
		if time.Now().After(deadline) {
			t.Fatal("the script of the move did not start")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// hold runs [Server.holdRestart] and returns a channel that gets whether it
// waited, when it ends.
func hold(t *testing.T, s *Server) <-chan bool {
	t.Helper()
	held := make(chan bool, 1)
	go func() {
		_, waited, ok := s.holdRestart(t.Context())
		held <- waited && ok
	}()
	return held
}

func TestRestartWaitsForAMoveFromThePage(t *testing.T) {
	s, dir, id, answered := slowMove(t, "while [ ! -e release ]; do sleep 0.05; done")

	held := hold(t, s)

	select {
	case <-held:
		t.Fatal("the restart did not wait for the move")
	case <-time.After(500 * time.Millisecond):
	}
	st, err := s.state()
	if err != nil {
		t.Fatal(err)
	}
	pv, err := s.projectView(st)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := pv.RestartWaits, []string{"the move of " + id}; !slices.Equal(got, want) {
		t.Errorf("restart_waits = %q, want %q", got, want)
	}

	if err := os.WriteFile(filepath.Join(dir, "release"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if waited := <-held; !waited {
		t.Error("holdRestart did not report its wait")
	}
	select {
	case got := <-answered:
		if got.status != http.StatusOK {
			t.Errorf("move = %d %s, want 200", got.status, got.body)
		}
	case <-time.After(time.Second):
		t.Error("the restart was let through before the move was answered")
	}
}

// The check and the script are each shorter than the limit, and their sum is
// longer, so only the stop of the restart can refuse the move.
func TestRestartStopsAMoveThatPassesTheLimit(t *testing.T) {
	t.Setenv("ACS_FIXTURE_CHECK_LIMIT", "5s")
	t.Setenv("FIRST", "3")
	s, dir, id, answered := slowMove(t, "sleep 3")

	held := hold(t, s)

	select {
	case <-held:
	case <-time.After(20 * time.Second):
		t.Fatal("a move over the limit still holds the restart")
	}
	got := <-answered
	if got.status != http.StatusConflict || !strings.Contains(got.body, "restarts on a new version, and stopped the move") {
		t.Errorf("move = %d %s, want a 409 that names the restart", got.status, got.body)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "pid"))
	if err != nil {
		t.Fatal(err)
	}
	pgid, err := strconv.Atoi(strings.TrimSpace(string(raw)))
	if err != nil {
		t.Fatal(err)
	}
	if err := syscall.Kill(-pgid, 0); err != syscall.ESRCH {
		t.Errorf("signal 0 to the group of the script = %v, want no such process", err)
	}
	st, err := s.state()
	if err != nil {
		t.Fatal(err)
	}
	task, err := st.Task(id)
	if err != nil {
		t.Fatal(err)
	}
	if task.Status != "new" {
		t.Errorf("status = %s, want new", task.Status)
	}
}

func TestRestartWithNoWriteDoesNotWaitAndRefusesLaterWrites(t *testing.T) {
	s, id := newFixtureServer(t)

	release, waited, ok := s.holdRestart(context.Background())

	if waited || !ok {
		t.Fatalf("waited = %v, ok = %v, want a restart at once", waited, ok)
	}
	status, body := post(t, s, "/api/tasks/"+id+"/note", `{"text":"late"}`)
	if status != http.StatusServiceUnavailable {
		t.Errorf("a write during the restart = %d %s, want 503", status, body)
	}
	late := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/tasks/"+id+"/note", strings.NewReader(`{"text":"late"}`))
	req.Header.Set("Content-Type", "application/json")
	s.http.Handler.ServeHTTP(late, req)
	if !late.Flushed {
		t.Error("the refusal during the restart stays in the buffer of the server")
	}
	release()
	status, body = post(t, s, "/api/tasks/"+id+"/note", `{"text":"after a failed restart"}`)
	if status != http.StatusOK {
		t.Errorf("a write after a failed restart = %d %s, want 200", status, body)
	}
}

// A write in a built-in action has no stop, so the restart cuts it after the
// grace.
func TestRestartDoesNotWaitForeverForAWriteThatNoStopReaches(t *testing.T) {
	f := inFlight{grace: 0}
	if _, _, ok := f.begin("the move of", "R-1"); !ok {
		t.Fatal("the write did not begin")
	}

	if !f.look(time.Nanosecond) {
		t.Error("a stopped write past its grace still holds the restart")
	}
	if _, _, ok := f.begin("a late write", ""); ok {
		t.Error("a write began while the process was about to be replaced")
	}
}

func TestRestartIsNamedOnlyForAMoveThatItEndedOrOutlasted(t *testing.T) {
	failed := errors.New(`check "false" failed: exit code 1`)
	f := inFlight{grace: time.Minute}
	w, _, _ := f.begin("the move of", "R-1")
	f.look(time.Nanosecond)

	if got := f.refusal(w, time.Nanosecond, failed); got != failed {
		t.Errorf("a check that failed by itself = %v, want no mention of the restart", got)
	}
}

func TestRunningNamesTheScriptOfAMoveFromThePage(t *testing.T) {
	s, dir, id, answered := slowMove(t, "while [ ! -e release ]; do sleep 0.05; done")
	running := func(task string) string {
		w := httptest.NewRecorder()
		s.http.Handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/tasks/"+task+"/running", nil))
		if w.Code != http.StatusOK {
			t.Fatalf("running of %s = %d %s", task, w.Code, w.Body)
		}
		return strings.Join(strings.Fields(w.Body.String()), "")
	}

	if got, want := running(id), `{"kind":"script","name":"slow"}`; got != want {
		t.Errorf("running = %s, want %s", got, want)
	}
	if got := running("R-999"); got != "{}" {
		t.Errorf("running of another task = %s, want {}", got)
	}

	if err := os.WriteFile(filepath.Join(dir, "release"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	<-answered
	if got := running(id); got != "{}" {
		t.Errorf("running after the move = %s, want {}", got)
	}
}
