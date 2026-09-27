package dashboard

import (
	"os/exec"
	"testing"
)

// TestChipSessionLines runs chip_sessions_test.mjs under node: it checks
// [chipSessionLines] (static/chip_sessions.js), a chip's own
// one-line-per-session layout (ACS-125). That logic touches no DOM, so
// node runs it directly, with no browser at all.
func TestChipSessionLines(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node not found on PATH")
	}
	out, err := exec.Command("node", "chip_sessions_test.mjs").CombinedOutput()
	if err != nil {
		t.Fatalf("node chip_sessions_test.mjs: %v\n%s", err, out)
	}
}
