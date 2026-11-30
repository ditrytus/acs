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

// keepAliveInterval is how often an idle [Server.handleStream] connection
// writes a comment line, to keep it open through a proxy or a load
// balancer's own idle timeout.
const keepAliveInterval = 20 * time.Second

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
// shows changed with no event in the log: a session's heartbeat, or a task
// that turned stale on the clock alone. The page loads its views again.
const refreshFrame = "event: refresh\ndata: {}\n\n"

// A fileSig is the size and modification time of one project source file,
// or the zero value for a file that cannot be read.
type fileSig struct {
	size    int64
	modTime time.Time
}

func statSig(path string) fileSig {
	info, err := os.Stat(path)
	if err != nil {
		return fileSig{}
	}
	return fileSig{size: info.Size(), modTime: info.ModTime()}
}

// A hub holds the one cached, folded [board.State] of a project, refreshed
// from the log file's own size and modification time, and fans out newly
// appended events to every open [Server.handleStream] connection. It is the
// dashboard's only state beyond the log itself (D23): every read handler
// reads through it instead of refolding the log on each request, and
// [hub.loop] is the one background watcher that notices a change made by a
// different process, such as a CLI command run in another shell.
type hub struct {
	mu      sync.Mutex
	proj    *board.Project
	sources map[string]fileSig
	loadErr string

	// sessionsDir and sessionFiles are the signatures of the session record
	// directory and of the files in it, where each session's heartbeat is.
	// nextStale is the earliest moment a task can turn stale on the clock
	// alone; staleKnown is false until it was computed.
	sessionsDir  fileSig
	sessionFiles map[string]fileSig
	nextStale    time.Time
	staleKnown   bool

	state   *board.State
	size    int64
	modTime time.Time
	subs    map[chan []byte]struct{}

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

	// processGone is [board.Project.ProcessGone], so that a test can
	// answer for the process table.
	processGone func(p *board.Project, proc board.SessionProcess, seenAlive bool) bool
}

// newHub returns a hub for p, primed with one fold of the current log.
func newHub(p *board.Project) (*hub, error) {
	h := &hub{
		proj: p, sources: sourceSigs(p), subs: map[chan []byte]struct{}{}, interval: defaultPollInterval,
		gone: map[board.SessionProcess]time.Time{}, alive: map[board.SessionProcess]bool{},
		processGone: (*board.Project).ProcessGone,
		newWatch:    newFileWatch,
		noPoll:      version.Build == version.Dev && p.Config.Fixture && os.Getenv(noPollEnv) == "1",
	}
	h.sessionsDir, h.sessionFiles = h.sessionSigs()
	state, _, err := h.refresh()
	if err != nil {
		return nil, err
	}
	h.sent = len(state.Events)
	h.listProcesses(state)
	h.checkProcesses()
	return h, nil
}

// sessionSigs returns the signature of the session record directory, and
// of each session file in it ([board.SessionIDFromRecordName]). The caller holds
// h.mu, or h is not shared yet.
func (h *hub) sessionSigs() (fileSig, map[string]fileSig) {
	dir := board.SessionRecordsDir(h.proj.Root)
	files := map[string]fileSig{}
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if _, ok := board.SessionIDFromRecordName(e.Name()); ok && !e.IsDir() {
			files[e.Name()] = statSig(filepath.Join(dir, e.Name()))
		}
	}
	return statSig(dir), files
}

// activityChanged reports whether a session file changed since the last
// call. It reads the files' own signatures only when the directory's did
// change: a heartbeat is written with a rename, which always changes it.
func (h *hub) activityChanged() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	dir := board.SessionRecordsDir(h.proj.Root)
	if statSig(dir) == h.sessionsDir {
		return false
	}
	var files map[string]fileSig
	h.sessionsDir, files = h.sessionSigs()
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
	_, h.nextStale = h.proj.Stale(state, now)
	h.staleKnown = true
	return fire
}

func sourceSigs(p *board.Project) map[string]fileSig {
	sigs := map[string]fileSig{}
	for _, path := range p.SourceFiles() {
		sigs[path] = statSig(path)
	}
	return sigs
}

// project returns the current project. It is replaced when a source file
// of the project changes, so a caller reads it through here on each use
// instead of holding one.
func (h *hub) project() *board.Project {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.proj
}

// sourcesChanged reports whether any file the project was loaded from
// differs in size or modification time from when it was loaded.
func (h *hub) sourcesChanged() bool {
	for path, sig := range h.sources {
		if statSig(path) != sig {
			return true
		}
	}
	return false
}

// reloadProject loads the project again from its root, and reports whether
// it replaced h.proj. A failed load keeps the last good project and logs
// the error once for each distinct text; the next call tries again. The
// caller holds h.mu.
func (h *hub) reloadProject() bool {
	p, err := board.Load(h.proj.Root)
	if err != nil {
		if msg := err.Error(); msg != h.loadErr {
			h.loadErr = msg
			log.Printf("acs dashboard: warning: could not reload the project, keeping the last good one: %v", err)
		}
		return false
	}
	h.loadErr = ""
	h.proj = p
	h.sources = sourceSigs(p)
	return true
}

// refresh returns the current cached state, reloading the project first if
// a file it was loaded from changed, and the state if the log file's size
// or modification time changed since the last call. from is the
// number of events the previous state had, so a caller that wants only the
// newly appended events can read state.Events[from:] without the hub
// needing to spell out the event type itself.
func (h *hub) refresh() (state *board.State, from int, err error) {
	h.mu.Lock()
	defer h.mu.Unlock()

	reloaded := h.state != nil && h.sourcesChanged() && h.reloadProject()
	info, statErr := os.Stat(h.proj.Log.Path())
	if !reloaded && statErr == nil && h.state != nil && info.Size() == h.size && info.ModTime().Equal(h.modTime) {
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
	h.sent = len(state.Events)
	h.mu.Unlock()

	newEvents := from < len(state.Events)
	beat := h.activityChanged()
	// A replaced log can have as many events as the one before it, or fewer,
	// so newEvents does not show it. A new fold gives a new state, also when
	// a read handler did the fold.
	if state != h.liveState || beat {
		h.listProcesses(state)
	}
	died := h.checkProcesses()
	if h.staleDue(state, newEvents || beat) || beat || died {
		h.broadcast([]byte(refreshFrame))
	}
	if !newEvents {
		return
	}
	for _, v := range eventViews(h.project(), state, from) {
		h.broadcast(sseFrame(v))
	}
}

// listProcesses builds the list of processes that [hub.checkProcesses]
// looks up. Only [hub.tick] and [newHub] call it, never both at once.
func (h *hub) listProcesses(state *board.State) {
	live := h.project().LiveSessionProcesses(state)
	h.mu.Lock()
	h.live, h.liveState = live, state
	h.mu.Unlock()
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
			v.ProcessGone, v.ProcessGoneSince = true, since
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
func (s *Server) taskView(st *board.State, t *board.Task, a *board.Actor) board.TaskView {
	v := s.hub.project().TaskView(st, t, a)
	s.hub.markGone(v.Sessions)
	return v
}
