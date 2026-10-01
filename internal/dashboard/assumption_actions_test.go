package dashboard

import (
	"os/exec"
	"testing"
)

// TestAssumptionActions runs assumption_actions_test.mjs under node: it
// checks the "reject" control of an open assumption (static/assumption_actions.js),
// with no browser at all.
func TestAssumptionActions(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node not found on PATH")
	}
	out, err := exec.Command("node", "assumption_actions_test.mjs").CombinedOutput()
	if err != nil {
		t.Fatalf("node assumption_actions_test.mjs: %v\n%s", err, out)
	}
}
