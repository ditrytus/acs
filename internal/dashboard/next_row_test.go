package dashboard

import (
	"os/exec"
	"testing"
)

// TestNextRow runs next_row_test.mjs under node: it checks what a row of the
// new page says about its task (next/row.js), which touches no DOM.
func TestNextRow(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node not found on PATH")
	}
	out, err := exec.Command("node", "next_row_test.mjs").CombinedOutput()
	if err != nil {
		t.Fatalf("node next_row_test.mjs: %v\n%s", err, out)
	}
}
