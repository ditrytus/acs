package dashboard

import (
	"os/exec"
	"testing"
)

// TestNextLoad runs next_load_test.mjs under node: it checks the loader of the
// new page (next/load.js), which touches no DOM.
func TestNextLoad(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node not found on PATH")
	}
	out, err := exec.Command("node", "next_load_test.mjs").CombinedOutput()
	if err != nil {
		t.Fatalf("node next_load_test.mjs: %v\n%s", err, out)
	}
}
