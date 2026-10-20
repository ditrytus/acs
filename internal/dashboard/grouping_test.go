package dashboard

import (
	"os/exec"
	"testing"
)

// TestGrouping runs grouping_test.mjs under node: it checks
// static/grouping.js, the label names the dependency view groups by and the
// tree of boxes they make. None of it touches the DOM, so node
// runs it directly, with no browser at all.
func TestGrouping(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node not found on PATH")
	}
	out, err := exec.Command("node", "grouping_test.mjs").CombinedOutput()
	if err != nil {
		t.Fatalf("node grouping_test.mjs: %v\n%s", err, out)
	}
}
