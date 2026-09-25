package dashboard

import (
	"os/exec"
	"testing"
)

// TestNotifyToggleView runs notify_toggle_test.mjs under node: it checks
// [notifyToggleView] (static/notify_toggle.js), the pure logic that maps
// the human's stored choice, the browser's own Notification.permission,
// and whether the toggle's own test notification came back broken, to the
// header control's state, text and title (ACS-100). That logic touches no
// DOM, no localStorage and no Notification global, so node runs it
// directly, with no browser at all — the page's own side of the notify
// decision, which [TestEventViewsNotifyDecision] covers on the server.
func TestNotifyToggleView(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node not found on PATH")
	}
	out, err := exec.Command("node", "notify_toggle_test.mjs").CombinedOutput()
	if err != nil {
		t.Fatalf("node notify_toggle_test.mjs: %v\n%s", err, out)
	}
}
