package dashboard

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/ditrytus/acs/internal/board"
	"github.com/ditrytus/acs/internal/reexec"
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
	what, id string
	started  time.Time
	cut      *board.Cut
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

// begin adds a write, unless the process is about to be replaced, and reports
// whether a restart waits.
func (f *inFlight) begin(what, id string) (w *write, waiting, ok bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.closed {
		return nil, false, false
	}
	w = &write{what: what, id: id, started: time.Now(), cut: board.NewCut()}
	f.running = append(f.running, w)
	return w, f.waiting, true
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
		what = append(what, w.what+" "+w.id)
	}
	return what
}

// command returns the check or the script that a write of the task id runs.
func (f *inFlight) command(id string) (board.Command, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, w := range f.running {
		if c, ok := w.cut.Running(); ok && w.id == id {
			return c, true
		}
	}
	return board.Command{}, false
}

// refusal returns err, the error of the move of w, with the cause of a restart
// added. There are two such causes. A restart stopped the move. Or a restart
// waits while a command of the move reached its own time limit. refusal returns
// any other error as it is.
func (f *inFlight) refusal(w *write, limit time.Duration, err error) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	switch {
	case !w.stopped.IsZero() && errors.Is(err, board.ErrInterrupted):
		return fmt.Errorf("the dashboard restarts on a new version, and stopped the move, which passed the time limit of a check (%s): %w", limit, err)
	case f.waiting && errors.Is(err, board.ErrTimeLimit):
		return fmt.Errorf("the dashboard restarts on a new version, and the move passed a time limit: %w", err)
	}
	return err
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

// WatchExecutable restarts the dashboard when its binary is installed again,
// once no write from the page is in flight ([reexec.Watch]). The new process
// binds the same port, and the page's EventSource reconnects.
func (s *Server) WatchExecutable(ctx context.Context) {
	reexec.Watch(ctx, "acs dashboard", s.holdRestart)
}

// holdRestart returns when the process can be replaced: when no write from the
// page is in flight. A write that comes while it waits is served, and it waits
// for that one too. A write that works longer than the time limit of a check
// has its commands stopped. It also returns when each write that still runs was
// stopped [restartGrace] ago or more; the restart then cuts those writes. From
// its return no write starts, until release is called.
//
// waited reports whether a write was in flight. ok is false when the server
// ends; then the process must not be replaced.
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

// tracked counts the requests of next as writes that a restart waits for. The
// human reads the name of a write: what, then the task of the request.
func (s *Server) tracked(what string, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		wr, waiting, ok := s.writes.begin(what, r.PathValue("id"))
		if !ok {
			// The process can be replaced at once, so this answer goes out
			// whole too.
			held := &heldResponse{header: http.Header{}}
			writeError(held, http.StatusServiceUnavailable, errors.New("the dashboard restarts on a new version; send it again"))
			held.send(w)
			return
		}
		// The page reads the list of the writes again on each change of it.
		if waiting {
			s.hub.broadcast([]byte(refreshFrame))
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
