package dashboard

import (
	"os/exec"
	"testing"
)

// TestDependencyView runs dependency_view_test.mjs under node: it checks
// static/dependency_view.js, which tasks the dependency view draws, its
// edges and the graph it gives to ELK. None of it touches the DOM, so node
// runs it directly, with no browser at all.
func TestDependencyView(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node not found on PATH")
	}
	out, err := exec.Command("node", "dependency_view_test.mjs").CombinedOutput()
	if err != nil {
		t.Fatalf("node dependency_view_test.mjs: %v\n%s", err, out)
	}
}
