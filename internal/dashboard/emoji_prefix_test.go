package dashboard

import (
	"os/exec"
	"testing"
)

// TestEmojiPrefix runs emoji_prefix_test.mjs under node: it checks
// [emojiPrefix] (static/emoji_prefix.js), the rule that puts a task's own
// emoji in front of its ID — on a chip's own first line, the task tab's
// header, a "Needs you" item, and an event reference (ACS-126, ACS-133).
// That logic touches no DOM, so node runs it directly, with no browser at
// all.
func TestEmojiPrefix(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node not found on PATH")
	}
	out, err := exec.Command("node", "emoji_prefix_test.mjs").CombinedOutput()
	if err != nil {
		t.Fatalf("node emoji_prefix_test.mjs: %v\n%s", err, out)
	}
}
