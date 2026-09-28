package dashboard

import (
	"os"
	"strings"
	"testing"
)

// TestGraphHasNoCompactMode guards ACS-138: every workflow's graph renders
// the same way — no compact mode that drops a chip's own title or shrinks
// a heading for every workflow but the first. renderGraph, renderStatusBox
// and renderChip (static/app.js) build DOM directly against the browser's
// own globals, top to bottom of the file, so nothing here can import and
// call them under node the way static/'s pure modules are tested (see
// chip_sessions_test.mjs and friends); this checks the two facts a browser
// test would instead: neither static file carries a trace of the removed
// flag, and a chip's own .chip-title span is still built, unconditionally.
func TestGraphHasNoCompactMode(t *testing.T) {
	css, err := os.ReadFile("static/style.css")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(css), "compact") {
		t.Error("static/style.css: must carry no .compact rule")
	}

	js, err := os.ReadFile("static/app.js")
	if err != nil {
		t.Fatal(err)
	}
	src := string(js)
	if strings.Contains(src, "compact") {
		t.Error("static/app.js: must thread no compact flag through renderGraph/renderStatusBox/renderChip")
	}
	if !strings.Contains(src, `title.className = "chip-title"`) {
		t.Error("static/app.js: renderChip must still build a chip's own .chip-title span")
	}
}
