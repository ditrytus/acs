package dashboard

import (
	"net/http"
	"testing"

	"github.com/ditrytus/acs/internal/board"
)

func TestTaskListDescribesNoEventOfAHistory(t *testing.T) {
	s, _ := newFixtureServer(t)
	before := board.Descriptions()
	if status, body := get(t, s, "/api/tasks"); status != http.StatusOK {
		t.Fatalf("status = %d: %s", status, body)
	}
	if got := board.Descriptions() - before; got != 0 {
		t.Errorf("GET /api/tasks described %d events, want 0", got)
	}
}
