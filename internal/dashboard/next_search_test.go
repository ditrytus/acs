package dashboard

import (
	"os/exec"
	"testing"
)

// TestNextSearch runs next_search_test.mjs under node: it checks what the
// search of the new page finds and which row it puts first
// (next/search.js), which touches no DOM.
func TestNextSearch(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node not found on PATH")
	}
	out, err := exec.Command("node", "next_search_test.mjs").CombinedOutput()
	if err != nil {
		t.Fatalf("node next_search_test.mjs: %v\n%s", err, out)
	}
}
