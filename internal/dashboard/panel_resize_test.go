package dashboard

import (
	"os/exec"
	"testing"
)

// TestPanelResize runs panel_resize_test.mjs under node: it checks the
// resize helper (static/panel_resize.js) at the right column's own limits
// (ACS-119) — the clamp that a drag and a window resize both apply, and the
// default a double-click reset restores. None of it touches the DOM, so node runs it
// directly, with no browser at all.
func TestPanelResize(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node not found on PATH")
	}
	out, err := exec.Command("node", "panel_resize_test.mjs").CombinedOutput()
	if err != nil {
		t.Fatalf("node panel_resize_test.mjs: %v\n%s", err, out)
	}
}
