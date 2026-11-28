package dashboard

import (
	"os/exec"
	"testing"
)

// TestLoadOrder runs load_order_test.mjs under node: it checks
// static/load_order.js, the rule that keeps a slow load of the page from
// replacing a newer one.
func TestLoadOrder(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node not found on PATH")
	}
	out, err := exec.Command("node", "load_order_test.mjs").CombinedOutput()
	if err != nil {
		t.Fatalf("node load_order_test.mjs: %v\n%s", err, out)
	}
}
