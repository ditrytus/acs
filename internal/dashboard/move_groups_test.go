package dashboard

import (
	"os/exec"
	"testing"
)

// TestMoveGroups runs move_groups_test.mjs under node: it checks
// [groupMovesByTarget] (static/move_groups.js), the grouping of a task's
// moves by the status they lead to, and the .move-group elements built from
// it, with no browser at all.
func TestMoveGroups(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node not found on PATH")
	}
	out, err := exec.Command("node", "move_groups_test.mjs").CombinedOutput()
	if err != nil {
		t.Fatalf("node move_groups_test.mjs: %v\n%s", err, out)
	}
}
