package dashboard

import (
	"os/exec"
	"testing"
)

// TestNextEmoji runs next_emoji_test.mjs under node: it checks the search of the
// emoji picker of the new page (next/emoji-state.js) over the data file that the
// page loads.
func TestNextEmoji(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node not found on PATH")
	}
	out, err := exec.Command("node", "next_emoji_test.mjs").CombinedOutput()
	if err != nil {
		t.Fatalf("node next_emoji_test.mjs: %v\n%s", err, out)
	}
}
