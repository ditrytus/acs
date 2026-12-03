package dashboard

import (
	"os/exec"
	"testing"
)

// TestNextCards runs next_cards_test.mjs under node: it checks which cards the
// detail of the new page has for a task, and the name of each box
// (next/cards-state.js), which touch no DOM.
func TestNextCards(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node not found on PATH")
	}
	out, err := exec.Command("node", "next_cards_test.mjs").CombinedOutput()
	if err != nil {
		t.Fatalf("node next_cards_test.mjs: %v\n%s", err, out)
	}
}
