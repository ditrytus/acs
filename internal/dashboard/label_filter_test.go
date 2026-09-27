package dashboard

import (
	"os/exec"
	"testing"
)

// TestLabelFilter runs label_filter_test.mjs under node: it checks
// [taskMatchesLabelFilter], the dropdown's own value list and summary, and
// the URL round-trip (static/label_filter.js), the header's own label
// filter (ACS-131). None of it touches the DOM, so node runs it directly,
// with no browser at all.
func TestLabelFilter(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node not found on PATH")
	}
	out, err := exec.Command("node", "label_filter_test.mjs").CombinedOutput()
	if err != nil {
		t.Fatalf("node label_filter_test.mjs: %v\n%s", err, out)
	}
}
