package dashboard

import (
	"os/exec"
	"testing"
)

// TestNextFind runs next_find_test.mjs under node: it checks which blocks and
// options the text of a search box keeps and marks (next/find.js), which touches
// no DOM.
func TestNextFind(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node not found on PATH")
	}
	out, err := exec.Command("node", "next_find_test.mjs").CombinedOutput()
	if err != nil {
		t.Fatalf("node next_find_test.mjs: %v\n%s", err, out)
	}
}
