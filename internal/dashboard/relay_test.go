package dashboard

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/ditrytus/acs/internal/board"
)

func TestADamagedRecordOfTheRelayDoesNotFailTheProject(t *testing.T) {
	p, _, _ := fixture(t)
	for _, name := range []string{"relay/relay.json", "poll/last.json"} {
		path := filepath.Join(p.Root, board.PromptDir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("{"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	s := newTestServer(t, p)

	rec := httptest.NewRecorder()
	s.handleProject(rec, httptest.NewRequest(http.MethodGet, "/api/project", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body)
	}
}
