package dashboard

import (
	"encoding/json"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/ditrytus/acs/internal/board"
)

const namedLimitsYAML = `
limits:
  reviews:
    max: 1
    statuses:
      delivery: [review]
  in-flight:
    max: 2
    statuses:
      delivery: [in-progress, review]
`

// limitsServer makes a server on a new project with the fixture profile and
// more, a part of a profile, appended to it.
func limitsServer(t *testing.T, more string) (*Server, *board.Project) {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "profile.yaml")
	if err := os.WriteFile(path, []byte(fixtureProfileYAML+more), 0o644); err != nil {
		t.Fatal(err)
	}
	writeFixtureAgentProse(t, dir)
	t.Setenv("ACS_BACKEND", "none")
	cfg := board.Config{Name: "limitstest", Prefix: "L", Profile: path, Checkpoint: board.CheckpointOff, Fixture: true}
	p, err := board.Init(t.TempDir(), cfg, func(string) string { return "" })
	if err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	s, err := newServer(p, ln)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.listener.Close() })
	return s, p
}

func TestHandleProjectGivesEachNamedLimit(t *testing.T) {
	s, p := limitsServer(t, namedLimitsYAML)
	human := board.Actor{Name: "human"}
	task, err := p.CreateTask(human, board.NewTask{Title: "a", Type: "feature"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.MoveTask(human, board.Move{ID: task.ID, To: "in-progress"}); err != nil {
		t.Fatal(err)
	}

	status, body := get(t, s, "/api/project")
	if status != http.StatusOK {
		t.Fatalf("status = %d, body = %s", status, body)
	}
	var got struct {
		Limits []map[string]any `json:"limits"`
	}
	if err := json.Unmarshal([]byte(body), &got); err != nil {
		t.Fatal(err)
	}
	want := []map[string]any{
		{"name": "in-flight", "max": 2.0, "count": 1.0, "tasks": []any{task.ID}},
		{"name": "reviews", "max": 1.0, "count": 0.0, "tasks": []any{}},
	}
	if !reflect.DeepEqual(got.Limits, want) {
		t.Errorf("limits = %v, want %v", got.Limits, want)
	}
}

func TestHandleProjectOmitsLimitsWithNoNamedLimit(t *testing.T) {
	s, _ := limitsServer(t, "")
	status, body := get(t, s, "/api/project")
	if status != http.StatusOK {
		t.Fatalf("status = %d, body = %s", status, body)
	}
	if strings.Contains(body, `"limits"`) {
		t.Errorf("body = %s, want no limits field", body)
	}
}
