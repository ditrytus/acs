package dashboard

import (
	"os/exec"
	"testing"
)

// TestNextAsked runs next_asked_test.mjs under node: it checks when the new
// page reads what waits for the human (next/asked.js), which touches no DOM.
func TestNextAsked(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node not found on PATH")
	}
	out, err := exec.Command("node", "next_asked_test.mjs").CombinedOutput()
	if err != nil {
		t.Fatalf("node next_asked_test.mjs: %v\n%s", err, out)
	}
}
