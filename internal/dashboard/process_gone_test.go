package dashboard

import (
	"bytes"
	"encoding/json"
	"net"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ditrytus/acs/internal/board"
	"github.com/ditrytus/acs/internal/eventlog"
)

// startSession appends the session.started event of a developer session of
// task whose harness process is pid. It writes the event itself, because
// the hook takes the process from the ancestors of the test run.
func startSession(t *testing.T, p *board.Project, task, session string, pid int) {
	t.Helper()
	_, err := p.Log.Transact(func([]eventlog.Event) ([]eventlog.Event, error) {
		e, err := eventlog.New(board.TypeSessionStarted, task, board.SessionStarted{SessionID: session, PID: pid, PIDStarted: time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)})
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

// A fakeProcesses answers the hub for the process table: the pids in dead
// are gone, and looked counts the lookups of each pid.
type fakeProcesses struct {
	dead   map[int]bool
	looked map[int]int
}

func fakeProcessesOf(h *hub) *fakeProcesses {
	f := &fakeProcesses{dead: map[int]bool{}, looked: map[int]int{}}
	h.processGone = func(_ *board.Project, proc board.SessionProcess, _ bool) bool {
		f.looked[proc.PID]++
		return f.dead[proc.PID]
	}
	return f
}

func TestHubSendsOneRefreshFrameForOneDeadProcess(t *testing.T) {
	p, _, id := fixture(t)
	h, err := newHub(p)
	if err != nil {
		t.Fatal(err)
	}
	processes := fakeProcessesOf(h)
	startSession(t, p, id, "sess-live", 4242)
	h.tick()
	ch, unsubscribe := h.subscribe()
	defer unsubscribe()

	h.tick()
	h.tick()
	if got := drain(ch); len(got) != 0 {
		t.Fatalf("frames with a live process = %q, want none", got)
	}

	processes.dead[4242] = true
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

func TestHubDoesNotLookUpAGoneProcessAgain(t *testing.T) {
	p, _, id := fixture(t)
	h, err := newHub(p)
	if err != nil {
		t.Fatal(err)
	}
	processes := fakeProcessesOf(h)
	startSession(t, p, id, "sess-dead", 4242)
	processes.dead[4242] = true
	h.tick()
	looked := processes.looked[4242]

	processes.dead[4242] = false
	ch, unsubscribe := h.subscribe()
	defer unsubscribe()
	h.tick()
	h.tick()

	if got := processes.looked[4242]; got != looked {
		t.Errorf("lookups of a gone process = %d, want %d", got, looked)
	}
	if got := drain(ch); len(got) != 0 {
		t.Errorf("frames for a gone process = %q, want none", got)
	}
}

// TestHubChecksTheSessionsOfAReplacedLog covers a log that changed with no
// event more than the hub sent, as a restore leaves it.
func TestHubChecksTheSessionsOfAReplacedLog(t *testing.T) {
	p, _, id := fixture(t)
	if err := p.NoteTask(board.Actor{Name: "human"}, id, "an event to replace"); err != nil {
		t.Fatal(err)
	}
	h, err := newHub(p)
	if err != nil {
		t.Fatal(err)
	}
	processes := fakeProcessesOf(h)
	h.tick()

	data, err := os.ReadFile(p.Log.Path())
	if err != nil {
		t.Fatal(err)
	}
	last := bytes.LastIndexByte(bytes.TrimSuffix(data, []byte("\n")), '\n')
	if err := os.WriteFile(p.Log.Path(), data[:last+1], 0o644); err != nil {
		t.Fatal(err)
	}
	startSession(t, p, id, "sess-restored", 4343)
	h.tick()

	if processes.looked[4343] == 0 {
		t.Error("the hub did not look up the session of the replaced log")
	}
}

// TestSinceHoldsATaskWhoseSessionProcessDied covers the list of changes: a
// death is a change of the task, with no event of it.
func TestSinceHoldsATaskWhoseSessionProcessDied(t *testing.T) {
	p, _, id := fixture(t)
	s0, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	other := s0.Order[0]
	if other == id {
		t.Fatalf("the fixture's first task is the one under test")
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	s, err := newServer(p, ln)
	if err != nil {
		t.Fatal(err)
	}
	processes := fakeProcessesOf(s.hub)
	startSession(t, p, id, "sess-since", 4242)
	s.hub.tick()
	reader := readList(t, s)
	reader.poll(t, s)

	processes.dead[4242] = true
	s.hub.tick()
	b := reader.poll(t, s)

	if got := b.ids(t); !slices.Equal(got, []string{id}) {
		t.Fatalf("changed tasks after the death = %v, want %v", got, []string{id})
	}
	if got := compact(t, b.Tasks[0]); !strings.Contains(got, `"process_gone":true`) {
		t.Errorf("the task does not say its process is gone: %s", got)
	}
	reader.checkMatchesFull(t, s, "after the death")

	// A read past a later event has sent the death, so the next one does
	// not hold the task.
	if err := p.NoteTask(board.Actor{Name: "human"}, other, "moves the sequence on"); err != nil {
		t.Fatal(err)
	}
	reader.poll(t, s)
	if got := reader.poll(t, s).ids(t); slices.Contains(got, id) {
		t.Errorf("changed tasks once a later read sent the death = %v, want %s not among them", got, id)
	}
}

// waitSession appends the session.waiting event of a developer session of
// task.
func waitSession(t *testing.T, p *board.Project, task, session string) {
	t.Helper()
	_, err := p.Log.Transact(func([]eventlog.Event) ([]eventlog.Event, error) {
		e, err := eventlog.New(board.TypeSessionWaiting, task, board.SessionWaiting{SessionID: session, Message: "Claude needs your permission"})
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

func TestNeedsYouSaysThatTheProcessOfAWaitingSessionIsGone(t *testing.T) {
	p, _, id := fixture(t)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	s, err := newServer(p, ln)
	if err != nil {
		t.Fatal(err)
	}
	processes := fakeProcessesOf(s.hub)
	waiting := func(stage string) string {
		t.Helper()
		s.hub.tick()
		var v struct {
			Waiting []json.RawMessage `json:"waiting"`
		}
		if err := json.Unmarshal(getOK(t, s, "/api/needs-you").Body.Bytes(), &v); err != nil {
			t.Fatal(err)
		}
		if len(v.Waiting) != 1 {
			t.Fatalf("%s: waiting entries = %d, want 1", stage, len(v.Waiting))
		}
		return compact(t, v.Waiting[0])
	}

	startSession(t, p, id, "sess-waits", 4242)
	waitSession(t, p, id, "sess-waits")
	if got := waiting("live process"); strings.Contains(got, "process_gone") {
		t.Errorf("the entry of a live session has process_gone: %s", got)
	}

	processes.dead[4242] = true
	if got := waiting("dead process"); !strings.Contains(got, `"process_gone":true`) {
		t.Errorf("the entry of a dead session does not say its process is gone: %s", got)
	}

	startSession(t, p, id, "sess-unrecorded", 0)
	waitSession(t, p, id, "sess-unrecorded")
	if got := waiting("no recorded process"); strings.Contains(got, "process_gone") {
		t.Errorf("the entry of a session with no recorded process has process_gone: %s", got)
	}
}
