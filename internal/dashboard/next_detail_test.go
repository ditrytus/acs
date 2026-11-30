package dashboard

import (
	"os/exec"
	"testing"
)

// TestNextDetail runs next_detail_test.mjs under node: it checks what the
// detail of the new page keeps in the address and in the browser
// (next/detail-state.js) and what it says about a session, which touch no DOM.
func TestNextDetail(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node not found on PATH")
	}
	out, err := exec.Command("node", "next_detail_test.mjs").CombinedOutput()
	if err != nil {
		t.Fatalf("node next_detail_test.mjs: %v\n%s", err, out)
	}
}
