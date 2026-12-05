package dashboard

import (
	"bytes"
	"context"
	"errors"
	"log"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ditrytus/acs/internal/board"
	"github.com/ditrytus/acs/internal/version"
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
	return runHub(t, h)
}

// runHub runs the loop of h until the test ends, and returns a subscriber.
func runHub(t *testing.T, h *hub) chan []byte {
	t.Helper()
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
	if err := p.RecordToolUse(actor, id, "Bash", "", ""); err != nil {
		t.Fatal(err)
	}
	ch := watchedHub(t, p)

	if err := p.RecordToolUse(actor, id, "Read", "", ""); err != nil {
		t.Fatal(err)
	}

	awaitFrame(t, ch, 200*time.Millisecond, "event: refresh")
}

// A heartbeat that makes the session record directory, and each one after
// it, has its frame with no look and no log event to help.
func TestHubWatchesTheSessionDirectoryThatIsMadeLater(t *testing.T) {
	cases := map[string]func(t *testing.T, root string){
		"no prompt directory": func(t *testing.T, root string) {
			removeAll(t, filepath.Join(root, board.PromptDir))
		},
		"a prompt directory with no session directory": func(t *testing.T, root string) {
			removeAll(t, board.SessionRecordsDir(root))
			if err := os.MkdirAll(filepath.Join(root, board.PromptDir), 0o755); err != nil {
				t.Fatal(err)
			}
		},
	}
	for name, prepare := range cases {
		t.Run(name, func(t *testing.T) {
			p, _, id := fixture(t)
			prepare(t, p.Root)
			ch := watchedHub(t, p)

			beatTwice(t, p, id, ch)
		})
	}
}

func TestHubWatchesTheSessionDirectoryThatIsMadeAgain(t *testing.T) {
	p, _, id := fixture(t)
	if err := p.RecordToolUse(board.Actor{Name: "developer", Session: "earlier"}, id, "Bash", "", ""); err != nil {
		t.Fatal(err)
	}
	ch := watchedHub(t, p)
	removeAll(t, board.SessionRecordsDir(p.Root))
	awaitFrame(t, ch, 200*time.Millisecond, "event: refresh")
	settle(ch)

	beatTwice(t, p, id, ch)
}

func removeAll(t *testing.T, path string) {
	t.Helper()
	if err := os.RemoveAll(path); err != nil {
		t.Fatal(err)
	}
}

// settle waits for the looks that earlier writes caused, and drops their
// frames.
func settle(ch chan []byte) {
	time.Sleep(100 * time.Millisecond)
	for len(ch) > 0 {
		<-ch
	}
}

func beatTwice(t *testing.T, p *board.Project, id string, ch chan []byte) {
	t.Helper()
	actor := board.Actor{Name: "developer", Session: "beating"}
	for _, tool := range []string{"Bash", "Read"} {
		if err := p.RecordToolUse(actor, id, tool, "", ""); err != nil {
			t.Fatal(err)
		}
		awaitFrame(t, ch, 200*time.Millisecond, "event: refresh")
		settle(ch)
	}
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

func TestHubRunsOnItsTickWhenTheWatchCannotStart(t *testing.T) {
	for name, noPoll := range map[string]bool{"the look is on": false, "the look is switched off": true} {
		t.Run(name, func(t *testing.T) {
			p, _, id := fixture(t)
			h, err := newHub(p)
			if err != nil {
				t.Fatal(err)
			}
			h.interval, h.noPoll = 20*time.Millisecond, noPoll
			h.newWatch = func(*board.Project) (*fileWatch, error) { return nil, errors.New("no watches left") }
			var logged bytes.Buffer
			old := log.Writer()
			log.SetOutput(&logged)
			t.Cleanup(func() { log.SetOutput(old) })
			ch := runHub(t, h)

			if err := p.NoteTask(human, id, "seen by the tick"); err != nil {
				t.Fatal(err)
			}

			awaitFrame(t, ch, 2*time.Second, "seen by the tick")
			if got := strings.Count(logged.String(), "could not watch the files"); got != 1 {
				t.Errorf("the failed watch was logged %d times, want 1: %q", got, logged.String())
			}
		})
	}
}

// Only a development build on a fixture project can switch the periodic look
// off, so that no variable stops the look of a live dashboard.
func TestNewHubSwitchesThePeriodicLookOffOnlyForADevelopmentFixture(t *testing.T) {
	cases := []struct {
		name    string
		build   string
		fixture bool
		value   string
		want    bool
	}{
		{"a development build on a fixture", version.Dev, true, "1", true},
		{"a release build", version.Release, true, "1", false},
		{"a project that is not a fixture", version.Dev, false, "1", false},
		{"no variable", version.Dev, true, "", false},
		{"another value", version.Dev, true, "0", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			p, _, _ := fixture(t)
			old := version.Build
			version.Build = c.build
			t.Cleanup(func() { version.Build = old })
			p.Config.Fixture = c.fixture
			t.Setenv(noPollEnv, c.value)

			h, err := newHub(p)
			if err != nil {
				t.Fatal(err)
			}

			if h.noPoll != c.want {
				t.Errorf("noPoll = %v, want %v", h.noPoll, c.want)
			}
		})
	}
}
