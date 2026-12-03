package dashboard

import (
	"os/exec"
	"testing"
)

// TestNextGroups runs next_groups_test.mjs under node: it checks the order of
// the rows of the new page and the groups they sit in (next/groups.js), which
// touches no DOM.
func TestNextGroups(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node not found on PATH")
	}
	out, err := exec.Command("node", "next_groups_test.mjs").CombinedOutput()
	if err != nil {
		t.Fatalf("node next_groups_test.mjs: %v\n%s", err, out)
	}
}
