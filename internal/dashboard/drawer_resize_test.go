package dashboard

import (
	"os/exec"
	"testing"
)

// TestDrawerResize runs drawer_resize_test.mjs under node: it checks
// [clampDrawerWidth] and [defaultDrawerWidth] (static/drawer_resize.js),
// the task drawer's own pure width logic (ACS-105) — the clamp that a drag
// and a window resize both apply, and the default a double-click reset
// restores. Neither touches the DOM, so node runs them directly, with no
// browser at all.
func TestDrawerResize(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node not found on PATH")
	}
	out, err := exec.Command("node", "drawer_resize_test.mjs").CombinedOutput()
	if err != nil {
		t.Fatalf("node drawer_resize_test.mjs: %v\n%s", err, out)
	}
}
