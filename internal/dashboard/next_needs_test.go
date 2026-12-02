package dashboard

import (
	"os/exec"
	"testing"
)

// TestNextNeeds runs next_needs_test.mjs under node: it checks what a task of
// the new page needs from the human (next/needs.js), which touches no DOM.
func TestNextNeeds(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node not found on PATH")
	}
	out, err := exec.Command("node", "next_needs_test.mjs").CombinedOutput()
	if err != nil {
		t.Fatalf("node next_needs_test.mjs: %v\n%s", err, out)
	}
}
