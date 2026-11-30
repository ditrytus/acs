package dashboard

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/ditrytus/acs/internal/board"
)

// watchedHub runs the loop of a hub whose tick is one hour, so that a frame
// can only follow from a file event, and returns a subscriber of it.
func watchedHub(t *testing.T, p *board.Project) chan []byte {
	t.Helper()
	h, err := newHub(p)
	if err != nil {
		t.Fatal(err)
	}
	h.interval = time.Hour
	ch, unsubscribe := h.subscribe()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		h.loop(ctx)
	}()
	t.Cleanup(func() {
		cancel()
		<-done
		unsubscribe()
	})
	// The loop gives no sign that its watch has started.
	time.Sleep(100 * time.Millisecond)
	return ch
}

func awaitFrame(t *testing.T, ch chan []byte, within time.Duration, text string) {
	t.Helper()
	timeout := time.After(within)
	for {
		select {
		case f := <-ch:
			if strings.Contains(string(f), text) {
				return
			}
		case <-timeout:
			t.Fatalf("no frame with %q within %s", text, within)
		}
	}
}

func TestHubSendsAFrameForAnAppendedEventWithoutItsTick(t *testing.T) {
	p, _, id := fixture(t)
	ch := watchedHub(t, p)

	if err := p.NoteTask(human, id, "seen at once"); err != nil {
		t.Fatal(err)
	}

	awaitFrame(t, ch, 200*time.Millisecond, "seen at once")
}

func TestHubSendsAFrameForAHeartbeatWithoutItsTick(t *testing.T) {
	p, _, id := fixture(t)
	actor := board.Actor{Name: "developer", Session: "beating"}
	if err := p.RecordToolUse(actor, id, "Bash"); err != nil {
		t.Fatal(err)
	}
	ch := watchedHub(t, p)

	if err := p.RecordToolUse(actor, id, "Read"); err != nil {
		t.Fatal(err)
	}

	awaitFrame(t, ch, 200*time.Millisecond, "event: refresh")
}

func TestHubWatchesTheSessionDirectoryThatIsMadeLater(t *testing.T) {
	p, _, id := fixture(t)
	actor := board.Actor{Name: "developer", Session: "first"}
	ch := watchedHub(t, p)

	if err := p.RecordToolUse(actor, id, "Bash"); err != nil {
		t.Fatal(err)
	}
	// A log event brings the first tick that can find the new directory.
	if err := p.NoteTask(human, id, "after the first heartbeat"); err != nil {
		t.Fatal(err)
	}
	awaitFrame(t, ch, 200*time.Millisecond, "after the first heartbeat")
	time.Sleep(100 * time.Millisecond)
	for len(ch) > 0 {
		<-ch
	}
	if err := p.RecordToolUse(actor, id, "Read"); err != nil {
		t.Fatal(err)
	}

	awaitFrame(t, ch, 200*time.Millisecond, "event: refresh")
}

func TestHubSeesALogThatIsReplaced(t *testing.T) {
	p, _, id := fixture(t)
	ch := watchedHub(t, p)
	path := p.Log.Path()

	for _, note := range []string{"in the first new file", "in the second new file"} {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path+".restored", data, 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(path+".restored", path); err != nil {
			t.Fatal(err)
		}
		time.Sleep(100 * time.Millisecond)

		if err := p.NoteTask(human, id, note); err != nil {
			t.Fatal(err)
		}

		awaitFrame(t, ch, 200*time.Millisecond, note)
	}
}
