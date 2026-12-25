package dashboard

import (
	"context"
	"log"
	"maps"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/ditrytus/acs/internal/board"
	"github.com/ditrytus/acs/internal/version"
)

// defaultPollInterval is how often [hub.loop] checks the log file's size
// and modification time with no file event to prompt it, the design's own
// bound: "at an interval of 1 second or less". A test lowers a hub's
// interval field so it does not have to wait a full second for [hub.loop]
// to notice a change.
const defaultPollInterval = time.Second

// settleDelay is how long [hub.loop] waits after a file event before it
// looks, so that the events of one write cost one look.
const settleDelay = 20 * time.Millisecond

// noPollEnv is the environment variable that switches off the periodic look
// of a development build on a fixture project, so that a scenario can show
// what the dashboard notices without it.
const noPollEnv = "ACS_FIXTURE_NO_POLL"

// signOfLifeInterval is how often a [Server.handleStream] connection sends the
// frame "alive". The page takes a stream with no frame for three of these
// intervals as a server that does not answer. The frame also keeps an idle
// connection open through a proxy.
const signOfLifeInterval = 5 * time.Second

// subscriberBuffer is how many pending SSE frames a subscriber channel
// holds before [hub.broadcast] drops a frame rather than block. A client
// slow enough to fill it misses events until it reconnects; that is an
// accepted limit of this first step, not a promise of delivery.
const subscriberBuffer = 32

// projectFrame is the SSE frame [hub.refresh] broadcasts after it reloads
// the project: a named event, so a page's default message handler, which
// reads every unnamed frame as a log event, does not see it.
const projectFrame = "event: project\ndata: {}\n\n"

// refreshFrame is the SSE frame [hub.loop] broadcasts when something a page
// shows changed with no event in the log: a session's heartbeat, a task
// that turned stale on the clock alone, or the switch-off file of the saved
// state that appeared or went. The page loads its views again.
const refreshFrame = "event: refresh\ndata: {}\n\n"

// A hub holds the one cached, folded [board.State] of a project, refreshed
// from the log file's own size and modification time, and fans out newly
// appended events to every open [Server.handleStream] connection. It is the
// dashboard's only state beyond the log itself (D23): every read handler
// reads through it instead of refolding the log on each request, and
// [hub.loop] is the one background watcher that notices a change made by a
// different process, such as a CLI command run in another shell.
type hub struct {
	mu       sync.Mutex
	proj     *board.Project
	reloader *board.Reloader

	// sessionFiles holds the signature of each session record file, where
	// each session's heartbeat is.
	// nextStale is the earliest moment a task can turn stale on the clock
	// alone; staleKnown is false until it was computed.
	sessionFiles map[string]board.FileSig
	nextStale    time.Time
	staleKnown   bool

	state *board.State
	// folded is the project that state was folded with.
	folded *board.Project
	// follower reads the log from where its last read stopped. It belongs to
	// proj, so a reload of the project replaces it.
	follower *board.Follower
	size     int64
	modTime  time.Time
	subs     map[chan []byte]struct{}

	// witness compares the saved state with the state about once a minute. Only
	// [hub.tick] uses it. switchedOff is what the last tick saw of the
	// switch-off file.
	witness     board.SavedStateWitness
	switchedOff bool

	// sent is the number of events of state that [hub.loop] has broadcast,
	// or that were in the log when the hub started. A read handler can fold
	// a new event before the loop does; counting here, not in refresh, is
	// what keeps that event from being lost to the subscribers.
	sent int

	interval time.Duration
	noPoll   bool

	// newWatch is [newFileWatch], so that a test can make the watch fail.
	newWatch func(p *board.Project) (*fileWatch, error)

	// live is the recorded process of each live session of liveState. gone
	// holds, for each of them that no longer runs, when the hub first saw
	// that. alive holds each of them that ran at the last look.
	live      []board.SessionProcess
	liveState *board.State
	gone      map[board.SessionProcess]time.Time
	alive     map[board.SessionProcess]bool

	// relayRunning and relayPass are what [hub.relayChanged] saw last.
	relayRunning bool
	relayPass    time.Time
	relayFailed  string

	// processGone is [board.Project.ProcessGone], so that a test can
	// answer for the process table.
	processGone func(p *board.Project, proc board.SessionProcess, seenAlive bool) bool
}

// newHub returns a hub for p, primed with one fold of the current log.
func newHub(p *board.Project) (*hub, error) {
	h := &hub{
		proj: p, reloader: board.NewReloader(p), subs: map[chan []byte]struct{}{}, interval: defaultPollInterval,
		gone: map[board.SessionProcess]time.Time{}, alive: map[board.SessionProcess]bool{},
		processGone: (*board.Project).ProcessGone,
		newWatch:    newFileWatch,
		noPoll:      version.Build == version.Dev && p.Config.Fixture && os.Getenv(noPollEnv) == "1",
	}
	h.sessionFiles = h.sessionSigs()
	state, _, err := h.refresh()
	if err != nil {
		return nil, err
	}
	h.sent = state.EventCount()
	if err := h.listProcesses(state); err != nil {
		return nil, err
	}
	h.checkProcesses()
	h.relayChanged()
	return h, nil
}

// sessionSigs returns the signature of each session file in the session
// record directory ([board.SessionIDFromRecordName]). The caller holds h.mu,
// or h is not shared yet.
func (h *hub) sessionSigs() map[string]board.FileSig {
	dir := board.SessionRecordsDir(h.proj.Root)
	files := map[string]board.FileSig{}
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if _, ok := board.SessionIDFromRecordName(e.Name()); ok && !e.IsDir() {
			files[e.Name()] = board.StatSig(filepath.Join(dir, e.Name()))
		}
	}
	return files
}

// activityChanged reports whether a session file changed since the last
// call. It reads each file's signature on each call, and does not trust the
// directory's: a write that lands during a look, or in the same step of the
// file system's clock, leaves the directory's signature as the hub saw it.
func (h *hub) activityChanged() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	files := h.sessionSigs()
	changed := !maps.Equal(files, h.sessionFiles)
	h.sessionFiles = files
	return changed
}

// staleDue reports whether a task turned stale on the clock alone since the
// last call: the moment [board.Project.Stale] named has passed. reset says
// that the log or a heartbeat changed, so that moment is not known any more;
// it is computed again, and nothing is reported.
func (h *hub) staleDue(state *board.State, reset bool) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	if reset {
		h.nextStale, h.staleKnown = time.Time{}, false
	}
	now := h.proj.Log.Now()
	if h.staleKnown && (h.nextStale.IsZero() || now.Before(h.nextStale)) {
		return false
	}
	fire := h.staleKnown
	var next time.Time
	_, next = h.proj.Stale(state, now)
	h.nextStale, h.staleKnown = next, true
	return fire
}

// project returns the current project. It is replaced when a source file
// of the project changes, so a caller reads it through here on each use
// instead of holding one.
func (h *hub) project() *board.Project {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.proj
}

// reloadProject loads the project again from its root if a source file of
// it changed, and reports whether it replaced h.proj. A failed load keeps
// the last good project and logs the error once for each distinct text. The
// caller holds h.mu.
func (h *hub) reloadProject() bool {
	p, err := h.reloader.Reload(h.proj)
	if err != nil {
		log.Printf("acs dashboard: warning: could not reload the project, keeping the last good one: %v", err)
	}
	reloaded := p != h.proj
	h.proj = p
	return reloaded
}

// refresh returns the current cached state, reloading the project first if
// a file it was loaded from changed, and the state if the log file's size
// or modification time changed since the last call. [board.Follower.Next]
// reads only the new events, or the whole log in the cases that it names.
// from is the
// number of events the previous state had, so a caller that wants only the
// newly appended events can read state.Events[from:] without the hub
// needing to spell out the event type itself.
func (h *hub) refresh() (state *board.State, from int, err error) {
	h.mu.Lock()
	defer h.mu.Unlock()

	reloaded := h.state != nil && h.reloadProject()
	info, statErr := os.Stat(h.proj.Log.Path())
	if !reloaded && statErr == nil && h.state != nil && info.Size() == h.size && info.ModTime().Equal(h.modTime) {
		return h.state, h.state.EventCount(), nil
	}

	if reloaded || h.follower == nil {
		h.follower = h.proj.Follow()
	}
	newState, err := h.follower.Next()
	if err != nil {
		if h.state != nil {
			// Keep serving the last good state: a transient read error (for
			// example a write in flight) must not turn every request into a
			// failure.
			return h.state, h.state.EventCount(), nil
		}
		return nil, 0, err
	}

	from = 0
	if h.state != nil {
		from = h.state.EventCount()
	}
	h.state, h.folded = newState, h.proj
	if statErr == nil {
		h.size, h.modTime = info.Size(), info.ModTime()
	}
	if reloaded {
		h.send([]byte(projectFrame))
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
	h.send(frame)
}

// send is [hub.broadcast] for a caller that holds h.mu.
func (h *hub) send(frame []byte) {
	for ch := range h.subs {
		select {
		case ch <- frame:
		default:
		}
	}
}

// loop refreshes h when the system reports that the log or a session record
// changed, and at its interval in any case, until ctx is canceled. It
// broadcasts one SSE frame for each event a refresh finds new. It is the only
// thing that notices a log change with no HTTP request to trigger it, so an
// SSE subscriber sees a CLI command's event with no read endpoint involved.
// With no file watch, the interval alone drives it, also where the periodic
// look is switched off.
func (h *hub) loop(ctx context.Context) {
	var look <-chan time.Time
	startLooking := func() {
		if look != nil {
			return
		}
		ticker := time.NewTicker(h.interval)
		context.AfterFunc(ctx, ticker.Stop)
		look = ticker.C
	}
	if !h.noPoll {
		startLooking()
	}
	var changed <-chan struct{}
	watch, err := h.newWatch(h.project())
	if err != nil {
		log.Printf("acs dashboard: warning: could not watch the files, looking once a second: %v", err)
		startLooking()
	} else {
		defer watch.close()
		changed = watch.changed
		// For a change made before the watch started.
		h.tick()
	}
	var settled <-chan time.Time
	for {
		select {
		case <-ctx.Done():
			return
		case <-changed:
			if settled == nil {
				settled = time.After(settleDelay)
			}
			continue
		case <-settled:
			settled = nil
		case <-look:
		}
		if watch != nil && !watch.watchSessions() {
			startLooking()
		}
		h.tick()
	}
}

// tick is one pass of [hub.loop]: it refreshes h and broadcasts the frames
// for what is new since the last pass.
func (h *hub) tick() {
	state, _, err := h.refresh()
	if err != nil || state == nil {
		return
	}
	h.mu.Lock()
	from := h.sent
	h.sent = state.EventCount()
	h.mu.Unlock()

	newEvents := from < state.EventCount()
	h.witnessSavedState()
	beat := h.activityChanged()
	// A replaced log can have as many events as the one before it, or fewer,
	// so newEvents does not show it. A new fold gives a new state, also when
	// a read handler did the fold.
	if state != h.liveState || beat {
		if err := h.listProcesses(state); err != nil {
			log.Printf("acs dashboard: warning: could not list the session processes: %v", err)
		}
	}
	died := h.checkProcesses()
	relay := h.relayChanged()
	if h.staleDue(state, newEvents || beat) || beat || died || relay {
		h.broadcast([]byte(refreshFrame))
	}
	if !newEvents {
		return
	}
	views, err := eventViews(h.project(), state, from)
	if err != nil {
		log.Printf("acs dashboard: warning: could not read the new events: %v", err)
		h.mu.Lock()
		h.sent = from
		h.mu.Unlock()
		return
	}
	for _, v := range views {
		h.broadcast(sseFrame(v))
	}
}

// witnessSavedState compares the saved state with the state of the hub, and
// tells the pages to read again when the switch-off file appears or goes. It
// uses the project that the state was folded with, so that a reload of the
// project in between cannot make two profiles meet. A difference appends an
// event, which the next tick finds.
func (h *hub) witnessSavedState() {
	h.mu.Lock()
	state, p := h.state, h.folded
	h.mu.Unlock()
	if state == nil || p == nil {
		return
	}
	if _, err := h.witness.Check(p, state, time.Now()); err != nil {
		log.Printf("acs dashboard: warning: could not compare the saved state: %v", err)
	}
	off := p.SavedStateSwitchedOff()
	h.mu.Lock()
	changed := off != h.switchedOff
	h.switchedOff = off
	h.mu.Unlock()
	if !changed {
		return
	}
	if err := p.RenderAfterSavedStateChange(); err != nil {
		log.Printf("acs dashboard: warning: render: %v", err)
	}
	h.broadcast([]byte(refreshFrame))
}

// listProcesses builds the list of processes that [hub.checkProcesses]
// looks up. Only [hub.tick] and [newHub] call it, never both at once.
func (h *hub) listProcesses(state *board.State) error {
	live, err := h.project().LiveSessionProcesses(state)
	if err != nil {
		return err
	}
	h.mu.Lock()
	h.live, h.liveState = live, state
	h.mu.Unlock()
	return nil
}

// checkProcesses asks whether the process of each live session runs, and
// reports whether that answer changed for any of them since the last call.
// A process that is gone stays gone, because no later process has both its
// pid and its start time, so it is not looked up again. A session that is no
// longer live is forgotten, which is no change: the event that ended it has
// its own frame. Only [hub.tick] and [newHub] call
// it, never both at once.
func (h *hub) checkProcesses() bool {
	h.mu.Lock()
	p, live, wasGone, wasAlive := h.proj, h.live, h.gone, h.alive
	h.mu.Unlock()

	// The lookups run with no lock held, so that a read handler never waits
	// for them.
	gone, alive := map[board.SessionProcess]time.Time{}, map[board.SessionProcess]bool{}
	changed := false
	for _, proc := range live {
		if since, ok := wasGone[proc]; ok {
			gone[proc] = since
			continue
		}
		if h.processGone(p, proc, wasAlive[proc]) {
			gone[proc], changed = p.Log.Now(), true
		} else {
			alive[proc] = true
		}
	}

	h.mu.Lock()
	h.gone, h.alive = gone, alive
	h.mu.Unlock()
	return changed
}

// markGone sets [board.SessionView.ProcessGone] and its time on each of
// views whose process the last look of the hub did not find.
func (h *hub) markGone(views []board.SessionView) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for i := range views {
		v := &views[i]
		since, gone := h.gone[v.Process]
		if gone && board.SessionIsLive(v.State) {
			v.MarkGone(since)
		}
	}
}

// markGoneWaiting sets [board.WaitingView.ProcessGone] on each of waiting
// whose process the last look of the hub did not find.
func (h *hub) markGoneWaiting(waiting []board.WaitingView) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for i := range waiting {
		_, waiting[i].ProcessGone = h.gone[waiting[i].Process]
	}
}

// taskView is [board.Project.TaskView] with the sessions marked whose
// process the hub did not find.
func (s *Server) taskView(st *board.State, t *board.Task, a *board.Actor) (board.TaskView, error) {
	v, err := s.hub.project().TaskView(st, t, a)
	if err != nil {
		return board.TaskView{}, err
	}
	s.hub.markGone(v.Sessions)
	return v, nil
}

// taskListView is [Server.taskView] for a list: with no actor, and made by
// [board.Project.TaskViewWithoutHistory].
func (s *Server) taskListView(st *board.State, t *board.Task) (board.TaskView, error) {
	v, err := s.hub.project().TaskViewWithoutHistory(st, t, nil)
	if err != nil {
		return board.TaskView{}, err
	}
	s.hub.markGone(v.Sessions)
	return v, nil
}
