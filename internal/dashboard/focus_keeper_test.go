package dashboard

import (
	"os/exec"
	"testing"
)

// TestFocusKeeper runs focus_keeper_test.mjs under node: it checks
// keepFocus (static/focus_keeper.js), which puts keyboard focus and the
// caret back on a rebuilt text box after a redraw. It runs against a small
// fake document, with no browser.
func TestFocusKeeper(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node not found on PATH")
	}
	out, err := exec.Command("node", "focus_keeper_test.mjs").CombinedOutput()
	if err != nil {
		t.Fatalf("node focus_keeper_test.mjs: %v\n%s", err, out)
	}
}
