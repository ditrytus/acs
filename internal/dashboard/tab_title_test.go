package dashboard

import (
	"os/exec"
	"testing"
)

// TestDashboardTitle runs tab_title_test.mjs under node: it checks
// [dashboardTitle] (static/tab_title.js), the pure logic that maps the
// project's name and the count of items that need the human to the tab's
// own title (ACS-110). That logic touches no DOM, so node runs it
// directly, with no browser at all.
func TestDashboardTitle(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node not found on PATH")
	}
	out, err := exec.Command("node", "tab_title_test.mjs").CombinedOutput()
	if err != nil {
		t.Fatalf("node tab_title_test.mjs: %v\n%s", err, out)
	}
}
