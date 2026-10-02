package dashboard

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

// TestDependencyOverlay runs dependency_overlay_test.mjs under node: it
// checks [dependencyPath] (static/dependency_overlay.js), the dependency
// line's own pure geometry — the curve between two chip rects, in the
// graph area's own coordinates, including a non-zero scroll offset
// (ACS-122). Neither touches the DOM, so node runs it directly, with no
// browser at all.
func TestDependencyOverlay(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node not found on PATH")
	}
	out, err := exec.Command("node", "dependency_overlay_test.mjs").CombinedOutput()
	if err != nil {
		t.Fatalf("node dependency_overlay_test.mjs: %v\n%s", err, out)
	}
}

// TestStackedLineIsDashed checks that style.css draws a stacked line dashed,
// in a second style beside the blocker line.
func TestStackedLineIsDashed(t *testing.T) {
	css, err := os.ReadFile("static/style.css")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(css), "#dependency-overlay path.stacked { stroke-dasharray:") {
		t.Fatal("style.css has no dashed rule for #dependency-overlay path.stacked")
	}
}
