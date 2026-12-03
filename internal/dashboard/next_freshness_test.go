package dashboard

import (
	"os/exec"
	"testing"
)

// TestNextFreshness runs next_freshness_test.mjs under node: it checks when the
// new page says that the board answers (next/freshness.js), which touches no DOM.
func TestNextFreshness(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node not found on PATH")
	}
	out, err := exec.Command("node", "next_freshness_test.mjs").CombinedOutput()
	if err != nil {
		t.Fatalf("node next_freshness_test.mjs: %v\n%s", err, out)
	}
}
