package dashboard

import (
	"context"
	"os"
	"sync"
	"time"

	"github.com/ditrytus/acs/internal/board"
)

// defaultPollInterval is how often [hub.loop] checks the log file's size
// and modification time, the design's own bound: "at an interval of 1
// second or less". A test lowers a hub's interval field so it does not
// have to wait a full second for [hub.loop] to notice a change.
const defaultPollInterval = time.Second

// keepAliveInterval is how often an idle [Server.handleStream] connection
// writes a comment line, to keep it open through a proxy or a load
// balancer's own idle timeout.
const keepAliveInterval = 20 * time.Second

// subscriberBuffer is how many pending SSE frames a subscriber channel
// holds before [hub.broadcast] drops a frame rather than block. A client
// slow enough to fill it misses events until it reconnects; that is an
// accepted limit of this first step, not a promise of delivery.
const subscriberBuffer = 32

// A hub holds the one cached, folded [board.State] of a project, refreshed
// from the log file's own size and modification time, and fans out newly
// appended events to every open [Server.handleStream] connection. It is the
// dashboard's only state beyond the log itself (D23): every read handler
// reads through it instead of refolding the log on each request, and
// [hub.loop] is the one background watcher that notices a change made by a
// different process, such as a CLI command run in another shell.
type hub struct {
	proj *board.Project

	mu      sync.Mutex
	state   *board.State
	size    int64
	modTime time.Time
	subs    map[chan []byte]struct{}

	interval time.Duration
}

// newHub returns a hub for p, primed with one fold of the current log.
func newHub(p *board.Project) (*hub, error) {
	h := &hub{proj: p, subs: map[chan []byte]struct{}{}, interval: defaultPollInterval}
	if _, _, err := h.refresh(); err != nil {
		return nil, err
	}
	return h, nil
}

// refresh returns the current cached state, reloading it first if the log
// file's size or modification time changed since the last call. from is the
// number of events the previous state had, so a caller that wants only the
// newly appended events can read state.Events[from:] without the hub
// needing to spell out the event type itself.
func (h *hub) refresh() (state *board.State, from int, err error) {
	h.mu.Lock()
	defer h.mu.Unlock()

	info, statErr := os.Stat(h.proj.Log.Path())
	if statErr == nil && h.state != nil && info.Size() == h.size && info.ModTime().Equal(h.modTime) {
		return h.state, len(h.state.Events), nil
	}

	newState, err := h.proj.State()
	if err != nil {
		if h.state != nil {
			// Keep serving the last good state: a transient read error (for
			// example a write in flight) must not turn every request into a
			// failure.
			return h.state, len(h.state.Events), nil
		}
		return nil, 0, err
	}

	from = 0
	if h.state != nil {
		from = len(h.state.Events)
	}
	h.state = newState
	if statErr == nil {
		h.size, h.modTime = info.Size(), info.ModTime()
	}
	return newState, from, nil
}

// subscribe registers a new SSE subscriber and returns its channel and the
// function that unregisters it. The caller must call cancel exactly once,
// typically in a defer, when its connection ends.
func (h *hub) subscribe() (ch chan []byte, cancel func()) {
	ch = make(chan []byte, subscriberBuffer)
	h.mu.Lock()
	h.subs[ch] = struct{}{}
	h.mu.Unlock()
	return ch, func() {
		h.mu.Lock()
		delete(h.subs, ch)
		h.mu.Unlock()
		close(ch)
	}
}

// broadcast sends frame to every current subscriber, without blocking on a
// slow one; see [subscriberBuffer].
func (h *hub) broadcast(frame []byte) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for ch := range h.subs {
		select {
		case ch <- frame:
		default:
		}
	}
}

// loop refreshes h at its interval until ctx is canceled, broadcasting one
// SSE frame for each event the refresh finds new. It is the only thing that
// notices a log change with no HTTP request to trigger it, so an SSE
// subscriber sees a CLI command's event with no read endpoint involved.
func (h *hub) loop(ctx context.Context) {
	ticker := time.NewTicker(h.interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			state, from, err := h.refresh()
			if err != nil || state == nil || from >= len(state.Events) {
				continue
			}
			for _, v := range eventViews(h.proj, state, from) {
				h.broadcast(sseFrame(v))
			}
		}
	}
}
