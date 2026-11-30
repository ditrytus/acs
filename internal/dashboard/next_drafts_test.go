package dashboard

import (
	"os/exec"
	"testing"
)

// TestNextDrafts runs next_drafts_test.mjs under node: it checks the store of
// unsent text of the new page (next/drafts.js).
func TestNextDrafts(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node not found on PATH")
	}
	out, err := exec.Command("node", "next_drafts_test.mjs").CombinedOutput()
	if err != nil {
		t.Fatalf("node next_drafts_test.mjs: %v\n%s", err, out)
	}
}
