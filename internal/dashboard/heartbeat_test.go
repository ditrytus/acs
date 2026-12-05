package dashboard

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ditrytus/acs/internal/board"
)

// TestHubPushesAFrameWhenASessionFileChanges is the heartbeat's own bound: a
// session's tool use writes a file, never an event, and an open stream gets
// a frame for it within one tick of the hub's poll.
func TestHubPushesAFrameWhenASessionFileChanges(t *testing.T) {
	p, _, id := fixture(t)
	h, err := newHub(p)
	if err != nil {
		t.Fatal(err)
	}
	h.interval = 20 * time.Millisecond
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go h.loop(ctx)

	ch, unsubscribe := h.subscribe()
	defer unsubscribe()

	select {
	case frame := <-ch:
		t.Fatalf("a frame arrived with nothing changed: %q", frame)
	case <-time.After(100 * time.Millisecond):
	}

	if err := p.RecordToolUse(board.Actor{Name: "developer", Session: "sess-hb"}, id, "Read", "", ""); err != nil {
		t.Fatal(err)
	}
	select {
	case frame := <-ch:
		if string(frame) != refreshFrame {
			t.Errorf("frame = %q, want %q", frame, refreshFrame)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("no frame within two seconds of the session file")
	}

	select {
	case frame := <-ch:
		t.Fatalf("a second frame with nothing changed: %q", frame)
	case <-time.After(100 * time.Millisecond):
	}
}

// TestHubSeesASessionFileThatLeavesTheDirectoryAsItWas covers a write that
// does not show on the session record directory: the directory has the size
// and the modification time that the hub saw at its last look. A write has
// this result when it lands during a look, or in the same step of the file
// system's clock.
func TestHubSeesASessionFileThatLeavesTheDirectoryAsItWas(t *testing.T) {
	p, _, id := fixture(t)
	actor := board.Actor{Name: "developer", Session: "sess-hb"}
	if err := p.RecordToolUse(actor, id, "Read", "", ""); err != nil {
		t.Fatal(err)
	}
	h, err := newHub(p)
	if err != nil {
		t.Fatal(err)
	}
	h.tick()
	ch, unsubscribe := h.subscribe()
	defer unsubscribe()

	dir := board.SessionRecordsDir(p.Root)
	before, err := os.Stat(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := p.RecordToolUse(actor, id, "Write", "", ""); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(dir, before.ModTime(), before.ModTime()); err != nil {
		t.Fatal(err)
	}
	h.tick()
	if len(ch) != 1 {
		t.Fatalf("frames = %d, want 1 for the session file", len(ch))
	}
	if frame := string(<-ch); frame != refreshFrame {
		t.Errorf("frame = %q, want %q", frame, refreshFrame)
	}
}

// TestHubIgnoresTheTemporaryFileOfAHeartbeatWrite covers a poll that lands
// between the temporary write of a heartbeat and its rename: the temporary
// file is not a session file, so only the rename gets a frame.
func TestHubIgnoresTheTemporaryFileOfAHeartbeatWrite(t *testing.T) {
	p, _, _ := fixture(t)
	dir := filepath.Join(p.Root, board.PromptDir, board.SessionRecordDir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	h, err := newHub(p)
	if err != nil {
		t.Fatal(err)
	}
	ch, unsubscribe := h.subscribe()
	defer unsubscribe()

	tmp := filepath.Join(dir, ".tmp-x")
	if err := os.WriteFile(tmp, []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	h.tick()
	if len(ch) != 0 {
		t.Fatalf("a frame arrived for a temporary file: %q", <-ch)
	}

	if err := os.Rename(tmp, filepath.Join(dir, "sess.json")); err != nil {
		t.Fatal(err)
	}
	h.tick()
	if len(ch) != 1 {
		t.Fatalf("%d frames after the rename, want 1", len(ch))
	}
	if frame := <-ch; string(frame) != refreshFrame {
		t.Errorf("frame = %q, want %q", frame, refreshFrame)
	}
}

// TestHubPushesAFrameWhenATaskTurnsStaleOnTheClock covers a task that goes
// silent with no event and no file to say so: the moment its stale_after
// ends is the one that the hub watches.
func TestHubPushesAFrameWhenATaskTurnsStaleOnTheClock(t *testing.T) {
	p, _, _ := fixture(t)
	now := p.Log.Now()
	clock := &now
	p.Log.Now = func() time.Time { return *clock }
	task, err := p.CreateTask(board.Actor{Name: "human"}, board.NewTask{Title: "silent soon", Type: "feature"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.MoveTask(board.Actor{Name: "human"}, board.Move{ID: task.ID, To: "in-progress"}); err != nil {
		t.Fatal(err)
	}
	h, err := newHub(p)
	if err != nil {
		t.Fatal(err)
	}
	state, _, err := h.refresh()
	if err != nil {
		t.Fatal(err)
	}

	if h.staleDue(state, true) {
		t.Fatal("the first call reports a change; it must only find the next moment")
	}
	if h.nextStale.IsZero() {
		t.Fatal("an in-progress task with a silent owner has a moment to turn stale")
	}
	if h.staleDue(state, false) {
		t.Error("reported a stale task before its moment")
	}
	*clock = h.nextStale.Add(time.Second)
	if !h.staleDue(state, false) {
		t.Error("did not report a task that turned stale on the clock")
	}
}

func TestNewNeedsYouViewCarriesSilent(t *testing.T) {
	in := board.NeedsYouView{Silent: []board.SilentView{{ID: "T-1", Agent: "developer", State: "idle"}}}
	out := newNeedsYouView(in, linker{})
	if len(out.Silent) != 1 || out.Silent[0].ID != "T-1" {
		t.Errorf("Silent = %+v", out.Silent)
	}
}

// TestSilentTaskIsShownEverywhere guards, in the page's source, what node
// cannot run (see [TestWaitingItemCarriesFocusControl]): the Silent section
// with its jump button, the count in the tab title, the label filter, and
// the session line's age and silent mark.
func TestSilentTaskIsShownEverywhere(t *testing.T) {
	js, err := os.ReadFile("static/app.js")
	if err != nil {
		t.Fatal(err)
	}
	src := string(js)

	start := strings.Index(src, "for (const s of n.silent)")
	if start < 0 {
		t.Fatal("static/app.js: no silent loop in renderNeedsYou")
	}
	loop := src[start:]
	loop = loop[:strings.Index(loop, "aside.appendChild(section)")]
	for _, want := range []string{`renderFocusControl(s.id, s.agent, "button")`, `${s.agent} `, "silentText(s.since"} {
		if !strings.Contains(loop, want) {
			t.Errorf("silent item must contain %s", want)
		}
	}
	if !strings.Contains(src, `textEl("h3", "Silent"`) {
		t.Error("the Needs-you panel has no Silent section")
	}

	count := src[strings.Index(src, "function needsYouCount()"):]
	count = count[:strings.Index(count, "\n}\n")]
	if !strings.Contains(count, "(n.silent || []).length") {
		t.Error("the tab title's count leaves out the silent tasks")
	}

	chip := src[strings.Index(src, "chipSessionLines(task.sessions"):]
	chip = chip[:strings.Index(chip, "chip.appendChild(sessions)")]
	if !strings.Contains(chip, "task.stale, task.owner") || !strings.Contains(chip, "appendSessionMarks(text, line)") {
		t.Error("the chip's session line must show the age and the silent mark")
	}
	if !strings.Contains(src, "chipSessionLines(sessions, stale, owner)") || !strings.Contains(src, "appendSessionMarks(row, line)") {
		t.Error("the task tab's session line must show the age and the silent mark")
	}

	css, err := os.ReadFile("static/style.css")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(css), ".session-silent {\n  color: var(--danger);") {
		t.Error("the silent mark is not in the danger colour")
	}
}
