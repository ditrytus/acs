package dashboard

import (
	"bytes"
	"log"
	"net"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ditrytus/acs/internal/board"
	"github.com/ditrytus/acs/internal/version"
)

func TestNewHubDefaultsToAOneSecondInterval(t *testing.T) {
	p, _, _ := fixture(t)
	h, err := newHub(p)
	if err != nil {
		t.Fatal(err)
	}
	if h.interval != time.Second {
		t.Errorf("interval = %s, want 1s (the design's own bound: at most 1 second)", h.interval)
	}
}

func TestHubRefreshServesTheCacheUntilTheLogChanges(t *testing.T) {
	p, _, id := fixture(t)
	h, err := newHub(p)
	if err != nil {
		t.Fatal(err)
	}
	st1, from1, err := h.refresh()
	if err != nil {
		t.Fatal(err)
	}
	st2, from2, err := h.refresh()
	if err != nil {
		t.Fatal(err)
	}
	if st1 != st2 {
		t.Error("refresh must return the same cached *State when the log has not changed")
	}
	if from2 != len(mustEvents(t, st2)) {
		t.Errorf("from = %d, want the event count (%d) when nothing is new", from2, len(mustEvents(t, st2)))
	}
	_ = from1

	if err := p.NoteTask(human, id, "a change the hub must notice"); err != nil {
		t.Fatal(err)
	}
	st3, from3, err := h.refresh()
	if err != nil {
		t.Fatal(err)
	}
	if st3 == st2 {
		t.Error("refresh must reload after the log file changes")
	}
	if from3 != len(mustEvents(t, st2)) {
		t.Errorf("from = %d, want the previous event count (%d)", from3, len(mustEvents(t, st2)))
	}
	if len(mustEvents(t, st3)) != from3+1 {
		t.Errorf("the new state must have exactly one more event, got %d more", len(mustEvents(t, st3))-from3)
	}
}

func TestHubReadsOnlyTheNewEventsOfAChange(t *testing.T) {
	p, _, id := fixture(t)
	h, err := newHub(p)
	if err != nil {
		t.Fatal(err)
	}
	if err := p.NoteTask(human, id, "one new event"); err != nil {
		t.Fatal(err)
	}
	before := p.Log.EventsRead()
	state, _, err := h.refresh()
	if err != nil {
		t.Fatal(err)
	}
	if got := p.Log.EventsRead() - before; got != 1 {
		t.Errorf("a change of one event read %d events, want 1", got)
	}
	want, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(state, want) {
		t.Error("the hub's state differs from a fold from the start")
	}
}

func TestHubReadsTheWholeLogWhenTheLogGotShorter(t *testing.T) {
	p, _, id := fixture(t)
	h, err := newHub(p)
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(p.Log.Path())
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.SplitAfter(string(data), "\n")
	lines = lines[:len(lines)-1]
	kept := len(lines) - 2
	if err := os.WriteFile(p.Log.Path(), []byte(strings.Join(lines[:kept], "")), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := p.NoteTask(human, id, "after the log got shorter"); err != nil {
		t.Fatal(err)
	}
	before := p.Log.EventsRead()
	state, _, err := h.refresh()
	if err != nil {
		t.Fatal(err)
	}
	if got := p.Log.EventsRead() - before; got != int64(kept+1) {
		t.Errorf("the refresh read %d events, want the whole log of %d", got, kept+1)
	}
	want, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(state, want) {
		t.Error("the hub's state differs from a fold from the start")
	}
}

func TestHubReadsTheWholeLogAfterAReload(t *testing.T) {
	p, _, id := fixture(t)
	h, err := newHub(p)
	if err != nil {
		t.Fatal(err)
	}
	rewriteProfile(t, p.Profile.Path, strings.Replace(fixtureProfileYAML, "limit: 3", "limit: 6", 1))
	if err := p.NoteTask(human, id, "after the reload"); err != nil {
		t.Fatal(err)
	}
	before := p.Log.EventsRead()
	state, _, err := h.refresh()
	if err != nil {
		t.Fatal(err)
	}
	if got := h.project().Log.EventsRead(); got < int64(len(mustEvents(t, state))) {
		t.Errorf("after a reload the refresh read %d events (log of the old project: %d more), want the whole log of %d", got, p.Log.EventsRead()-before, len(mustEvents(t, state)))
	}
}

// rewriteProfile replaces the contents of path and moves its modification time
// forward, so that a test does not depend on the file system's clock grain.
func rewriteProfile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	later := time.Now().Add(time.Duration(rewriteCount.Add(1)) * time.Minute)
	if err := os.Chtimes(path, later, later); err != nil {
		t.Fatal(err)
	}
}

var rewriteCount atomic.Int64

func projectFrames(ch chan []byte) (n int) {
	for {
		select {
		case f := <-ch:
			if string(f) == projectFrame {
				n++
			}
		default:
			return n
		}
	}
}

func TestHubReloadsTheProjectWhenTheProfileChanges(t *testing.T) {
	p, _, _ := fixture(t)
	s := newTestServer(t, p)
	ch, cancel := s.hub.subscribe()
	defer cancel()

	if _, body := get(t, s, "/api/project"); !strings.Contains(body, `"limit": 3`) {
		t.Fatalf("project before the edit has no limit 3: %s", body)
	}
	rewriteProfile(t, p.Profile.Path, strings.Replace(fixtureProfileYAML, "limit: 3", "limit: 6", 1))

	if _, body := get(t, s, "/api/project"); !strings.Contains(body, `"limit": 6`) {
		t.Errorf("project after the edit has no limit 6: %s", body)
	}
	get(t, s, "/api/project")
	if n := projectFrames(ch); n != 1 {
		t.Errorf("project frames = %d, want 1", n)
	}
}

func TestHubKeepsTheLastGoodProjectOnABrokenProfile(t *testing.T) {
	p, _, _ := fixture(t)
	s := newTestServer(t, p)

	var logged bytes.Buffer
	log.SetOutput(&logged)
	defer log.SetOutput(os.Stderr)

	rewriteProfile(t, p.Profile.Path, "profile: [unclosed\n")
	for range 3 {
		if _, body := get(t, s, "/api/project"); !strings.Contains(body, `"limit": 3`) {
			t.Fatalf("a broken profile must keep limit 3: %s", body)
		}
	}
	if n := strings.Count(logged.String(), "could not reload the project"); n != 1 {
		t.Errorf("warnings = %d, want 1:\n%s", n, logged.String())
	}

	rewriteProfile(t, p.Profile.Path, strings.Replace(fixtureProfileYAML, "limit: 3", "limit: 5", 1))
	if _, body := get(t, s, "/api/project"); !strings.Contains(body, `"limit": 5`) {
		t.Errorf("a later good edit is not picked up: %s", body)
	}
}

func TestHubReloadsTheProjectWhenAnExtendedProfileChanges(t *testing.T) {
	p, _, _ := fixture(t)
	parent := filepath.Join(filepath.Dir(p.Profile.Path), "parent.yaml")
	rewriteProfile(t, parent, fixtureProfileYAML)
	rewriteProfile(t, p.Profile.Path, "profile: child\nextends: ./parent.yaml\n")
	p, err := board.Load(p.Root)
	if err != nil {
		t.Fatal(err)
	}
	s := newTestServer(t, p)

	if _, body := get(t, s, "/api/project"); !strings.Contains(body, `"limit": 3`) {
		t.Fatalf("project before the edit has no limit 3: %s", body)
	}
	rewriteProfile(t, parent, strings.Replace(fixtureProfileYAML, "limit: 3", "limit: 7", 1))
	if _, body := get(t, s, "/api/project"); !strings.Contains(body, `"limit": 7`) {
		t.Errorf("a change in the parent is not picked up: %s", body)
	}
}

func newTestServer(t *testing.T, p *board.Project) *Server {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	s, err := newServer(p, ln)
	if err != nil {
		ln.Close()
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	return s
}

// TestHubTickBroadcastsAnEventAReadHandlerFoldedFirst checks that an event
// a read handler folds before the poll loop does still reaches the stream:
// the page reads the project right after it connects, and a command run in
// that moment must not go unseen.
func TestHubTickBroadcastsAnEventAReadHandlerFoldedFirst(t *testing.T) {
	p, _, id := fixture(t)
	h, err := newHub(p)
	if err != nil {
		t.Fatal(err)
	}
	ch, cancel := h.subscribe()
	defer cancel()

	if err := p.NoteTask(human, id, "folded by a read first"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := h.refresh(); err != nil {
		t.Fatal(err)
	}
	h.tick()

	for {
		select {
		case frame := <-ch:
			if strings.Contains(string(frame), "folded by a read first") {
				return
			}
		default:
			t.Fatal("tick did not broadcast the event that a refresh had folded")
		}
	}
}

// TestHubWitnessSwitchesOffAWrongSavedStateAndTellsThePages checks that a tick
// compares the saved state, that a difference puts the file aside, renders the
// board file with the line and sends one refresh frame, and that the removal
// of the switch-off file sends one more and renders the board file again.
func TestHubWitnessSwitchesOffAWrongSavedStateAndTellsThePages(t *testing.T) {
	t.Setenv("ACS_FIXTURE_SAVED_STATE", "1")
	p, root, id := fixture(t)
	path := filepath.Join(root, board.SavedStateFile)
	// A command keeps a saved state that is less than 256 events behind, so
	// the file of the first command, which holds no task, goes first.
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	if err := p.NoteTask(human, id, "a note"); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("no saved state: %v", err)
	}
	s, header, err := board.DecodeState(data, version.Version)
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Order) == 0 {
		t.Fatal("the saved state holds no task")
	}
	s.Tasks[s.Order[0]].Title = "changed"
	if data, err = board.EncodeState(s, header); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}

	h, err := newHub(p)
	if err != nil {
		t.Fatal(err)
	}
	ch, cancel := h.subscribe()
	defer cancel()
	h.tick()
	bad := filepath.Join(root, board.SavedStateBadFile)
	if _, err := os.Stat(bad); err != nil {
		t.Fatalf("the saved state was not put aside: %v", err)
	}
	if n := framesOf(ch, refreshFrame); n != 1 {
		t.Errorf("%d refresh frames after the switch-off, want 1", n)
	}
	if board, err := os.ReadFile(p.BoardPath()); err != nil || !strings.Contains(string(board), "saved state is switched off") {
		t.Errorf("the board file has no line about the saved state: %v", err)
	}

	if err := os.Remove(bad); err != nil {
		t.Fatal(err)
	}
	h.tick()
	if n := framesOf(ch, refreshFrame); n != 1 {
		t.Errorf("%d refresh frames after the removal, want 1", n)
	}
	if board, _ := os.ReadFile(p.BoardPath()); strings.Contains(string(board), "saved state is switched off") {
		t.Error("the board file keeps the line after the removal")
	}
}

func framesOf(ch chan []byte, frame string) (n int) {
	for {
		select {
		case f := <-ch:
			if string(f) == frame {
				n++
			}
		default:
			return n
		}
	}
}
