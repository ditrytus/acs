package dashboard

import (
	"os/exec"
	"testing"
)

// TestDoneList runs done_list_test.mjs under node: it checks the done list
// (static/done_list.js): newest first, an id button on each entry, and the
// selected look with its <details> open. It builds into a small fake
// document, so node runs it with no browser.
func TestDoneList(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node not found on PATH")
	}
	out, err := exec.Command("node", "done_list_test.mjs").CombinedOutput()
	if err != nil {
		t.Fatalf("node done_list_test.mjs: %v\n%s", err, out)
	}
}
