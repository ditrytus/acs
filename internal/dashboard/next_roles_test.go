package dashboard

import (
	"os/exec"
	"testing"
)

// TestNextRoles runs next_roles_test.mjs under node: it checks the roles in
// the header of the new page, their marks and how a long list folds.
func TestNextRoles(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node not found on PATH")
	}
	out, err := exec.Command("node", "next_roles_test.mjs").CombinedOutput()
	if err != nil {
		t.Fatalf("node next_roles_test.mjs: %v\n%s", err, out)
	}
}
