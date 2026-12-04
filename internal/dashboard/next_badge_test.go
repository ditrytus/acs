package dashboard

import (
	"os/exec"
	"testing"
)

// TestNextBadge runs next_badge_test.mjs under node: it checks the count that
// the new page puts on its title and on the app's badge (next/badge.js), with a
// fake browser.
func TestNextBadge(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node not found on PATH")
	}
	out, err := exec.Command("node", "next_badge_test.mjs").CombinedOutput()
	if err != nil {
		t.Fatalf("node next_badge_test.mjs: %v\n%s", err, out)
	}
}
