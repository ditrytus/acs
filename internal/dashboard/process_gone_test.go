package dashboard

import (
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/ditrytus/acs/internal/board"
	"github.com/ditrytus/acs/internal/eventlog"
)

// processStart returns the start time of pid as acs records it.
func processStart(t *testing.T, pid int) time.Time {
	t.Helper()
	out, err := exec.Command("ps", "-o", "lstart=", "-p", strconv.Itoa(pid)).Output()
	if err != nil {
		t.Fatal(err)
	}
	started, err := time.ParseInLocation("Mon Jan  2 15:04:05 2006", strings.TrimSpace(string(out)), time.Local)
	if err != nil {
		t.Fatal(err)
	}
	return started
}

// startSession appends the session.started event of a developer session of
// task whose harness process is pid. It writes the event itself, because
// the hook takes the process from the ancestors of the test run.
func startSession(t *testing.T, p *board.Project, task, session string, pid int, started time.Time) {
	t.Helper()
	_, err := p.Log.Transact(func([]eventlog.Event) ([]eventlog.Event, error) {
		e, err := eventlog.New(board.TypeSessionStarted, task, board.SessionStarted{SessionID: session, PID: pid, PIDStarted: started})
		if err != nil {
			return nil, err
		}
		e.Source, e.Actor, e.ActorSession = p.Source(), "developer", session
		return []eventlog.Event{e}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// drain returns the frames that wait in ch.
func drain(ch chan []byte) []string {
	var frames []string
	for len(ch) > 0 {
		frames = append(frames, string(<-ch))
	}
	return frames
}

func TestHubSendsOneRefreshFrameForOneDeadProcess(t *testing.T) {
	p, _, id := fixture(t)
	child := exec.Command("sleep", "60")
	if err := child.Start(); err != nil {
		t.Fatal(err)
	}
	defer child.Process.Kill()
	startSession(t, p, id, "sess-live", child.Process.Pid, processStart(t, child.Process.Pid))

	h, err := newHub(p)
	if err != nil {
		t.Fatal(err)
	}
	ch, unsubscribe := h.subscribe()
	defer unsubscribe()

	h.tick()
	h.tick()
	if got := drain(ch); len(got) != 0 {
		t.Fatalf("frames with a live process = %q, want none", got)
	}

	if err := child.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	_ = child.Wait()
	h.tick()
	if got := drain(ch); len(got) != 1 || got[0] != refreshFrame {
		t.Fatalf("frames after the death = %q, want one refresh frame", got)
	}
	h.tick()
	h.tick()
	if got := drain(ch); len(got) != 0 {
		t.Fatalf("frames with nothing changed = %q, want none", got)
	}
}
