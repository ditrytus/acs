package dashboard

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The dashboard reloads its project when the profile changes, and not when a
// prose file does, so each request must compose from the prose as it is.
func TestARequestComposesFromTheCurrentProse(t *testing.T) {
	p, _, _ := fixture(t)
	s := newTestServer(t, p)
	prose := filepath.Join(filepath.Dir(p.Profile.Path), "agents", "developer.md")
	prompt := func() string {
		c, err := s.hub.project().ComposePrompt("developer", "", nil)
		if err != nil {
			t.Fatal(err)
		}
		return c.Text
	}
	if got := prompt(); !strings.Contains(got, "developer prose") {
		t.Fatalf("prompt = %q, want the first prose", got)
	}
	if err := os.WriteFile(prose, []byte("changed prose\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if status, body := get(t, s, "/api/tasks"); status != 200 {
		t.Fatalf("status %d: %s", status, body)
	}
	if got := prompt(); !strings.Contains(got, "changed prose") {
		t.Errorf("prompt after a request = %q, want the changed prose", got)
	}
}
