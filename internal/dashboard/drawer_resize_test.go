package dashboard

import (
	"os/exec"
	"testing"
)

// TestDrawerResize runs drawer_resize_test.mjs under node: it checks the
// shared resize helper (static/drawer_resize.js) at both the task drawer's
// own limits (ACS-105) and the Needs you column's own limits (ACS-119) —
// the clamp that a drag and a window resize both apply, and the default a
// double-click reset restores. None of it touches the DOM, so node runs it
// directly, with no browser at all.
func TestDrawerResize(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node not found on PATH")
	}
	out, err := exec.Command("node", "drawer_resize_test.mjs").CombinedOutput()
	if err != nil {
		t.Fatalf("node drawer_resize_test.mjs: %v\n%s", err, out)
	}
}
