package dashboard

import (
	"context"
	"os"
	"path/filepath"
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
