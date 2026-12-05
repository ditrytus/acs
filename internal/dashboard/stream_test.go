package dashboard

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/ditrytus/acs/internal/board"
)

// TestStreamDeliversWithinTwoSeconds checks the design's own bound: an event
// appended by another process reaches an open /api/stream connection within
// two seconds. It drives the hub's poll loop at a fast interval so the test
// itself stays quick; the design bound is 1 second in production, this test
// only proves the mechanism, not the production interval (see
// [TestNewHubDefaultsToAOneSecondInterval]).
func TestStreamDeliversWithinTwoSeconds(t *testing.T) {
	p, _, id := fixture(t)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	s, err := newServer(p, ln)
	if err != nil {
		t.Fatal(err)
	}
	s.hub.interval = 20 * time.Millisecond

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go s.hub.loop(ctx)
	go s.http.Serve(ln)
	defer s.http.Close()

	resp, err := http.Get(s.URL() + "/api/stream")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d", resp.StatusCode)
	}

	lines := make(chan string, 8)
	go func() {
		r := bufio.NewReader(resp.Body)
		for {
			line, err := r.ReadString('\n')
			if line != "" {
				lines <- line
			}
			if err != nil {
				close(lines)
				return
			}
		}
	}()

	// A different actor stands in for a CLI command run in another shell,
	// appending to the same log while the stream is already open.
	if err := p.NoteTask(board.Actor{Name: "human"}, id, "posted from another process"); err != nil {
		t.Fatal(err)
	}

	deadline := time.After(2 * time.Second)
	for {
		select {
		case line, open := <-lines:
			if !open {
				t.Fatal("the stream closed before delivering the event")
			}
			if strings.HasPrefix(line, "data: ") && strings.Contains(line, "posted from another process") {
				return
			}
		case <-deadline:
			t.Fatal("the stream did not deliver the event within 2 seconds")
		}
	}
}

// TestStreamSendsASignOfLife checks that a stream with no event to give sends,
// at the server's pace, a named frame that a page can see.
func TestStreamSendsASignOfLife(t *testing.T) {
	p, _, _ := fixture(t)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	s, err := newServer(p, ln)
	if err != nil {
		t.Fatal(err)
	}
	s.signOfLife = 20 * time.Millisecond
	go s.http.Serve(ln)
	defer s.http.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.URL()+"/api/stream", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	const want = "event: alive\ndata: {}\n\n"
	got := make([]byte, len(want))
	if _, err := io.ReadFull(resp.Body, got); err != nil {
		t.Fatalf("no sign of life: %v", err)
	}
	if string(got) != want {
		t.Fatalf("frame = %q, want %q", got, want)
	}
}

// TestNewServerPacesTheSignOfLife checks the pace of the sign of life, and that
// the page waits for three of them before it calls the stream silent.
func TestNewServerPacesTheSignOfLife(t *testing.T) {
	p, _, _ := fixture(t)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	s, err := newServer(p, ln)
	if err != nil {
		t.Fatal(err)
	}
	if s.signOfLife != 5*time.Second {
		t.Errorf("pace = %s, want 5s", s.signOfLife)
	}

	page, err := os.ReadFile("next/freshness.js")
	if err != nil {
		t.Fatal(err)
	}
	want := fmt.Sprintf("const SILENT_AFTER = %d;", (3 * s.signOfLife).Milliseconds())
	if !strings.Contains(string(page), want) {
		t.Errorf("next/freshness.js does not have %q", want)
	}
}
