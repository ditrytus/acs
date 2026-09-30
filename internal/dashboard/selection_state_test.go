package dashboard

import (
	"os/exec"
	"testing"
)

// TestSelectionState runs selection_test.mjs under node: it checks
// [nextClickState] (static/selection.js), the pure logic that maps a
// chip's click to the next selection and tab (ACS-99, ACS-146). That logic
// touches no DOM, so node runs it directly, with no browser and no fake
// document.
func TestSelectionState(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node not found on PATH")
	}
	out, err := exec.Command("node", "selection_test.mjs").CombinedOutput()
	if err != nil {
		t.Fatalf("node selection_test.mjs: %v\n%s", err, out)
	}
}
