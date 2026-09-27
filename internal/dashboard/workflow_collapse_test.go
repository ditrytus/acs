package dashboard

import (
	"os/exec"
	"testing"
)

// TestWorkflowCollapse runs workflow_collapse_test.mjs under node: it
// checks [readCollapsedWorkflows], [isWorkflowCollapsed] and
// [toggleCollapsedWorkflow] (static/workflow_collapse.js), the dashboard's
// own per-workflow collapse state (ACS-112) — read, toggle, and the
// expanded default. Neither touches the DOM, so node runs them directly,
// with no browser at all.
func TestWorkflowCollapse(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node not found on PATH")
	}
	out, err := exec.Command("node", "workflow_collapse_test.mjs").CombinedOutput()
	if err != nil {
		t.Fatalf("node workflow_collapse_test.mjs: %v\n%s", err, out)
	}
}
