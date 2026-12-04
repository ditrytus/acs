package dashboard

import (
	"os/exec"
	"testing"
)

// TestNextHeld runs next_held_test.mjs under node: it checks what the held list
// of the new page shows and says (next/held.js), which touches no DOM.
func TestNextHeld(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node not found on PATH")
	}
	out, err := exec.Command("node", "next_held_test.mjs").CombinedOutput()
	if err != nil {
		t.Fatalf("node next_held_test.mjs: %v\n%s", err, out)
	}
}
