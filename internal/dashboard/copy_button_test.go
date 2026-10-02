package dashboard

import (
	"os/exec"
	"testing"
)

// TestCopyButton runs copy_button_test.mjs under node: it checks that a
// rendered code block gets one copy button, that a click writes the block's
// text to the clipboard and reads "copied", and that a refused clipboard
// falls back to selecting the text (ACS-157).
func TestCopyButton(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node not found on PATH")
	}
	out, err := exec.Command("node", "copy_button_test.mjs").CombinedOutput()
	if err != nil {
		t.Fatalf("node copy_button_test.mjs: %v\n%s", err, out)
	}
}
