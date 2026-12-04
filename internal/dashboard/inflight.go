package dashboard

import (
	"bytes"
	"context"
	"errors"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/ditrytus/acs/internal/board"
)

// restartGrace is how long a restart still waits for a write after it stopped
// the commands of that write. In that time the write records what ran and
// answers the page. Only work that no stop reaches, such as a built-in action,
// takes longer. The restart cuts that work.
const restartGrace = time.Minute

// holdPoll is the longest time between two looks of a restart that waits.
const holdPoll = 100 * time.Millisecond

// A write is one write from the page, from its request to the end of its
// answer.
type write struct {
	what    string
	started time.Time
	cut     *board.Cut
	// stopped is when a restart stopped the commands of the write.
	stopped time.Time
}

// worked is the time that the write took, without the waits that its checks
// reported: what the limit of a check counts.
func (w *write) worked() time.Duration { return time.Since(w.started) - w.cut.Waited() }

// inFlight is the writes from the page that run, and what a restart on a new
// binary does with them.
type inFlight struct {
	// grace is [restartGrace]; a test shortens it.
	grace time.Duration

	mu      sync.Mutex
	running []*write
	// waiting says that a restart waits for the writes, and closed that the
	// process is about to be replaced, so that no write can start.
	waiting, closed bool
}

// begin adds a write, unless the process is about to be replaced.
func (f *inFlight) begin(what string) (*write, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.closed {
		return nil, false
	}
	w := &write{what: what, started: time.Now(), cut: board.NewCut()}
	f.running = append(f.running, w)
	return w, true
}

// end removes w, and reports whether a restart waits.
func (f *inFlight) end(w *write) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.running = slices.DeleteFunc(f.running, func(other *write) bool { return other == w })
	return f.waiting
}

// waitsFor names the writes that a restart waits for; it is empty while no
// restart waits.
func (f *inFlight) waitsFor() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.waiting {
		return nil
	}
	var what []string
	for _, w := range f.running {
		what = append(what, w.what)
	}
	return what
}

// overdue reports whether a restart waits and w has worked for limit or more.
func (f *inFlight) overdue(w *write, limit time.Duration) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.waiting && w.worked() >= limit
}

// look stops the commands of each write that worked for limit or more. It
// reports whether the restart has nothing more to wait for: no write runs, or
// each that runs was stopped f.grace ago. From then no write can begin.
func (f *inFlight) look(limit time.Duration) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	done := true
	for _, w := range f.running {
		if w.stopped.IsZero() && w.worked() >= limit {
			w.cut.Stop()
			w.stopped = time.Now()
		}
		if w.stopped.IsZero() || time.Since(w.stopped) < f.grace {
			done = false
		}
	}
	if done {
		f.closed = true
	} else {
		f.waiting = true
	}
	return done
}

func (f *inFlight) reopen() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.waiting, f.closed = false, false
}

// holdRestart returns when the process can be replaced: when no write from the
// page is in flight. A write that comes while it waits is served, and it waits
// for that one too. A write that works longer than the time limit of a check
// has its commands stopped. From its return no write starts, until release is
// called. waited says that a write was in flight, and a false ok that the
// server ends, so that nothing must replace it.
//
// The other work of the server needs no wait: its background loop and its
// reads change nothing, and a window that a request opens stays open.
func (s *Server) holdRestart(ctx context.Context) (release func(), waited, ok bool) {
	release = func() {
		s.writes.reopen()
		s.hub.broadcast([]byte(refreshFrame))
	}
	limit := s.hub.project().CheckLimit()
	if s.writes.look(limit) {
		return release, false, true
	}
	s.hub.broadcast([]byte(refreshFrame))
	tick := time.NewTicker(min(limit/20+time.Millisecond, holdPoll))
	defer tick.Stop()
	for !s.writes.look(limit) {
		select {
		case <-ctx.Done():
		case <-board.Interrupted():
		case <-tick.C:
			continue
		}
		release()
		return release, true, false
	}
	return release, true, true
}

type writeKey struct{}

// writeOf returns the write that [Server.tracked] made for r.
func writeOf(r *http.Request) *write { return r.Context().Value(writeKey{}).(*write) }

// A heldResponse keeps an answer until the handler ends, so that it goes out
// whole and with its length.
type heldResponse struct {
	header http.Header
	status int
	body   bytes.Buffer
}

func (h *heldResponse) Header() http.Header { return h.header }

func (h *heldResponse) WriteHeader(status int) {
	if h.status == 0 {
		h.status = status
	}
}

func (h *heldResponse) Write(b []byte) (int, error) {
	h.WriteHeader(http.StatusOK)
	return h.body.Write(b)
}

func (h *heldResponse) send(w http.ResponseWriter) {
	maps.Copy(w.Header(), h.header)
	w.Header().Set("Content-Length", strconv.Itoa(h.body.Len()))
	h.WriteHeader(http.StatusOK)
	w.WriteHeader(h.status)
	_, _ = w.Write(h.body.Bytes())
	// A restart replaces the process as soon as the write ends, so the answer
	// must have left the buffer of the server by then.
	_ = http.NewResponseController(w).Flush()
}

// tracked counts the requests of next as writes that a restart waits for. what
// and the task of the request name the write to the human.
func (s *Server) tracked(what string, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		wr, ok := s.writes.begin(what + " " + r.PathValue("id"))
		if !ok {
			writeError(w, http.StatusServiceUnavailable, errors.New("the dashboard restarts on a new version; send it again"))
			return
		}
		defer func() {
			if s.writes.end(wr) {
				s.hub.broadcast([]byte(refreshFrame))
			}
		}()
		held := &heldResponse{header: http.Header{}}
		next(held, r.WithContext(context.WithValue(r.Context(), writeKey{}, wr)))
		held.send(w)
	}
}
