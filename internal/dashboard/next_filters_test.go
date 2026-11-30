package dashboard

import (
	"os/exec"
	"testing"
)

// TestNextFilters runs next_filters_test.mjs under node: it checks which tasks
// the stored filters of the new page keep and what each block counts
// (next/filters.js), which touches no DOM.
func TestNextFilters(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node not found on PATH")
	}
	out, err := exec.Command("node", "next_filters_test.mjs").CombinedOutput()
	if err != nil {
		t.Fatalf("node next_filters_test.mjs: %v\n%s", err, out)
	}
}
