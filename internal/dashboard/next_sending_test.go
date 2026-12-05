package dashboard

import (
	"os/exec"
	"testing"
)

// TestNextSending runs next_sending_test.mjs under node: it checks what the new
// page says about a request that runs (next/sending-state.js), which touches no
// DOM.
func TestNextSending(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node not found on PATH")
	}
	out, err := exec.Command("node", "next_sending_test.mjs").CombinedOutput()
	if err != nil {
		t.Fatalf("node next_sending_test.mjs: %v\n%s", err, out)
	}
}
