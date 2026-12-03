package dashboard

import (
	"os/exec"
	"testing"
)

// TestNextViews runs next_views_test.mjs under node: it checks the saved views
// of the new page (next/views-state.js), which touches no DOM.
func TestNextViews(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node not found on PATH")
	}
	out, err := exec.Command("node", "next_views_test.mjs").CombinedOutput()
	if err != nil {
		t.Fatalf("node next_views_test.mjs: %v\n%s", err, out)
	}
}
