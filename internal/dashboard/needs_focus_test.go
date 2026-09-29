package dashboard

import (
	"os"
	"strings"
	"testing"
)

// TestWaitingItemCarriesFocusControl guards the jump button on a "Waiting
// for input" item. renderNeedsYou builds DOM against the browser's own
// globals, so node cannot call it (see [TestGraphHasNoCompactMode]); this
// checks the source instead: the waiting loop builds a "button"-tag focus
// control for the item's own task and agent, and its refusal box, and
// [renderFocusControl] gives that control the .focus-btn class and a title
// that names the agent.
func TestWaitingItemCarriesFocusControl(t *testing.T) {
	js, err := os.ReadFile("static/app.js")
	if err != nil {
		t.Fatal(err)
	}
	src := string(js)
	start := strings.Index(src, "for (const w of n.waiting)")
	if start < 0 {
		t.Fatal("static/app.js: no waiting loop in renderNeedsYou")
	}
	loop := src[start:]
	loop = loop[:strings.Index(loop, "aside.appendChild(section)")]
	for _, want := range []string{
		`renderFocusControl(w.id, w.agent, "button")`,
		`appendFocusError(row, w.id, w.agent)`,
	} {
		if !strings.Contains(loop, want) {
			t.Errorf("waiting item must call %s", want)
		}
	}
	for _, want := range []string{
		`el.className = "focus-btn"`,
		"el.title = `jump to ${agent}'s window`",
	} {
		if !strings.Contains(src, want) {
			t.Errorf("renderFocusControl must carry %s", want)
		}
	}
}

// TestUnwatchedItemCarriesFocusControl guards the jump button on a "no
// wait armed" item: it names an agent and no task, so the control is
// built with an empty task, the project-scope call the header makes.
func TestUnwatchedItemCarriesFocusControl(t *testing.T) {
	js, err := os.ReadFile("static/app.js")
	if err != nil {
		t.Fatal(err)
	}
	src := string(js)
	start := strings.Index(src, "for (const u of n.unwatched)")
	if start < 0 {
		t.Fatal("static/app.js: no unwatched loop in renderNeedsYou")
	}
	loop := src[start:]
	loop = loop[:strings.Index(loop, "aside.appendChild(section)")]
	for _, want := range []string{
		`renderFocusControl("", u.agent, "button")`,
		`appendFocusError(row, "", u.agent)`,
	} {
		if !strings.Contains(loop, want) {
			t.Errorf("unwatched item must call %s", want)
		}
	}
}
