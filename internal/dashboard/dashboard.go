// Package dashboard serves one ACS project as an HTTP JSON API, plus one
// server-sent event stream, for `acs dashboard`. It is the human's own
// window onto the project: every read and write goes through the same
// exported functions of [github.com/ditrytus/acs/internal/board] that the
// CLI uses, so the API and the CLI can never drift, and the dashboard never
// reaches into the log or the fold directly. The wiki decision behind this
// (D23) explains why the dashboard is a small server inside the acs binary,
// on the loopback address, with no tokens, rather than a separate tool.
package dashboard

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"time"

	"github.com/ditrytus/acs/internal/board"
)

// A Server is one dashboard, bound to one loopback port, for one project.
type Server struct {
	listener net.Listener
	origin   string
	http     *http.Server
	hub      *hub

	// signOfLife is [signOfLifeInterval]; a test makes it shorter.
	signOfLife time.Duration

	// writes holds the writes from the page that run now; a restart waits for
	// them.
	writes inFlight

	// changes is what [Server.handleTaskList] compares a `since` with.
	changes changeLog

	// started is when this Server was built: a new, later time after
	// [Server.WatchExecutable] restarts the process, until the binary carries a
	// version a running dashboard can show instead (see [Server.projectView]).
	started time.Time

	// focus is [board.Project.Focus] by default; a test overrides it to
	// exercise [Server.handleFocus] without a real [board.Backend] — the
	// same reasoning [board.Project]'s own backendByName test seam uses.
	focus func(ctx context.Context, t *board.Task, agent string) error

	// focusProject is [board.Project.FocusProject] by default: [Server.focus]'s
	// own analogue for a project-scope agent type, which has no task
	// (ACS-124).
	focusProject func(ctx context.Context, s *board.State, agent string) error

	// open is [openWithSystem] by default; a test replaces it, so that no
	// test opens a window.
	open func(path string) error

	// openTerminal is [Server.defaultOpenTerminal] by default, and
	// canOpenTerminal is [Server.defaultCanOpenTerminal]; a test replaces
	// them, so that no test opens a terminal.
	openTerminal    func(ctx context.Context, name, dir string) error
	canOpenTerminal func() bool

	// openTerminalApp is [openTerminalWithSystem] by default: what
	// [Server.defaultOpenTerminal] uses when the session backend has no
	// terminal. A test replaces it. hasTerminalApp is [systemHasTerminal].
	openTerminalApp func(dir string) error
	hasTerminalApp  func() bool

	// terminalWait is [defaultTerminalWait]; a test shortens it.
	terminalWait time.Duration
}

// New returns a dashboard for p, listening on 127.0.0.1:port. Port 0 asks
// the operating system for a free port, which the caller reads back from
// [Server.URL].
func New(p *board.Project, port int) (*Server, error) {
	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		return nil, &ListenError{Port: port, Err: err}
	}
	return newServer(p, ln)
}

// ListenError is the error of [New] when the port cannot be bound, as opposed
// to an error from reading the board.
type ListenError struct {
	Port int
	Err  error
}

// Error returns the text of the listen error.
func (e *ListenError) Error() string { return e.Err.Error() }

// Unwrap returns the error that the listen gave.
func (e *ListenError) Unwrap() error { return e.Err }

// newServer builds a [Server] around an already-bound listener, so a test
// can hand it an ephemeral port and inspect its address.
func newServer(p *board.Project, ln net.Listener) (*Server, error) {
	h, err := newHub(p)
	if err != nil {
		ln.Close()
		return nil, err
	}
	addr := ln.Addr().(*net.TCPAddr)
	s := &Server{
		listener: ln,
		origin:   Address(addr.Port),
		hub:      h,
		started:  time.Now(),
		open:     openWithSystem,

		signOfLife: signOfLifeInterval,

		terminalWait: defaultTerminalWait,
		writes:       inFlight{grace: restartGrace},
	}
	s.openTerminal, s.canOpenTerminal = s.defaultOpenTerminal, s.defaultCanOpenTerminal
	s.openTerminalApp, s.hasTerminalApp = openTerminalWithSystem, systemHasTerminal
	s.changes.reader.Mark = h.markGone
	s.focus = func(ctx context.Context, t *board.Task, agent string) error {
		return h.project().Focus(ctx, t, agent)
	}
	s.focusProject = func(ctx context.Context, st *board.State, agent string) error {
		return h.project().FocusProject(ctx, st, agent)
	}
	s.http = &http.Server{Handler: guard(s.origin)(freshPrompts(h, s.routes()))}
	return s, nil
}

// freshPrompts makes each request one unit of work for the prompt cache of the
// project: a prose file can change while the dashboard runs, and no reload of
// the project follows from that.
func freshPrompts(h *hub, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h.project().ResetPromptCache()
		next.ServeHTTP(w, r)
	})
}

// URL returns the address the dashboard listens on: the line `acs
// dashboard` prints for the human to open.
func (s *Server) URL() string { return s.origin }

// Run serves the dashboard until ctx is canceled, then shuts it down
// gracefully. It returns nil on a clean shutdown, or the error that stopped
// the server if it was not a clean shutdown.
func (s *Server) Run(ctx context.Context) error {
	go s.hub.loop(ctx)

	errCh := make(chan error, 1)
	go func() { errCh <- s.http.Serve(s.listener) }()

	select {
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return s.http.Shutdown(shutdownCtx)
	case err := <-errCh:
		if err == http.ErrServerClosed {
			return nil
		}
		return err
	}
}

// routes builds the dashboard's route table: the page, the redirect from the
// root address to it, the read endpoints and the write endpoints. [guard] wraps
// the whole table, in [newServer].
func (s *Server) routes() *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", handleRoot)
	mux.Handle("GET /next/", http.StripPrefix("/next/", http.FileServerFS(nextFS)))
	mux.HandleFunc("GET /next/manifest.webmanifest", s.handleNextManifest)
	mux.HandleFunc("GET "+iconPath, s.handleNextIcon)
	mux.HandleFunc("GET /api/project", s.handleProject)
	mux.HandleFunc("GET /api/workflows", s.handleWorkflows)
	mux.HandleFunc("GET /api/tasks", s.handleTaskList)
	mux.HandleFunc("GET /api/tasks/{id}", s.handleTaskDetail)
	mux.HandleFunc("GET /api/tasks/{id}/running", s.handleRunning)
	mux.HandleFunc("GET /api/events", s.handleEvents)
	mux.HandleFunc("GET /api/needs-you", s.handleNeedsYou)
	mux.HandleFunc("GET /api/stream", s.handleStream)
	mux.HandleFunc("POST /api/tasks/{id}/move", s.tracked("the move of", s.handleMove))
	mux.HandleFunc("POST /api/tasks/{id}/answer", s.tracked("the answer on", s.handleAnswer))
	mux.HandleFunc("POST /api/tasks/{id}/ack", s.tracked("the acknowledgement on", s.handleAck))
	mux.HandleFunc("POST /api/tasks/{id}/reject", s.tracked("the rejection on", s.handleReject))
	mux.HandleFunc("POST /api/tasks/{id}/note", s.tracked("the note on", s.handleNote))
	mux.HandleFunc("POST /api/tasks/{id}/priority", s.tracked("the priority change of", s.handlePriority))
	mux.HandleFunc("POST /api/tasks/{id}/open", s.handleOpen)
	mux.HandleFunc("POST /api/sessions/focus", s.handleFocus)
	return mux
}

// sequenceHeader names the last event of the state a read was answered from.
const sequenceHeader = "X-Acs-Sequence"

// readState is [Server.state] for a read whose answer the page draws: it
// also names the state's last event in [sequenceHeader].
func (s *Server) readState(w http.ResponseWriter) (*board.State, error) {
	st, err := s.state()
	if err != nil {
		return st, err
	}
	if seq := st.LastSeq(); seq > 0 {
		w.Header().Set(sequenceHeader, strconv.Itoa(seq))
	}
	return st, nil
}

// state returns the cached, folded state of the project, refreshed if the
// log file changed since the last read. Every read handler calls this
// instead of [board.Project.State], so a burst of requests folds the log at
// most once a second; see [hub].
func (s *Server) state() (*board.State, error) {
	st, _, err := s.hub.refresh()
	return st, err
}
