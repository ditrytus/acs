package dashboard

import (
	"os/exec"
	"testing"
)

// TestLoadGate runs load_gate_test.mjs under node: it checks
// static/load_gate.js, the rule that runs one load of the page at a time.
func TestLoadGate(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node not found on PATH")
	}
	out, err := exec.Command("node", "load_gate_test.mjs").CombinedOutput()
	if err != nil {
		t.Fatalf("node load_gate_test.mjs: %v\n%s", err, out)
	}
}
