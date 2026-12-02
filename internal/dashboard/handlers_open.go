package dashboard

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/ditrytus/acs/internal/board"
)

// An openRequest is the body of `POST /api/tasks/{id}/open`. It has no path:
// only a link that the task holds, or the task's working folder, can name what
// the server opens. Kind names a link. Workdir is [openFiles] or
// [openTerminal], and names the task's working folder. Path is only here so
// that the server can refuse a request that carries one.
type openRequest struct {
	Kind    string          `json:"kind"`
	Workdir string          `json:"workdir"`
	Path    json.RawMessage `json:"path"`
}

// The two ways to open a task's working folder.
const (
	openFiles    = "files"
	openTerminal = "terminal"
)

// handleOpen serves `POST /api/tasks/{id}/open`. It opens one link of a task,
// a file or a folder, with the default application of the system, or, for a
// body with a workdir, the task's working folder in the file manager or in a
// terminal ([Server.openWorkdir]). The server does this because a page cannot
// open a local file (D23). It records no event.
func (s *Server) handleOpen(w http.ResponseWriter, r *http.Request) {
	var in openRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	st, err := s.state()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	t, err := st.Task(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	if in.Workdir != "" {
		s.openWorkdir(w, r, t, in)
		return
	}
	link, ok := t.Links[in.Kind]
	if !ok {
		writeError(w, http.StatusConflict, fmt.Errorf("%s has no link of kind %q", t.ID, in.Kind))
		return
	}
	path, ok := linkPath(link)
	if !ok {
		writeError(w, http.StatusConflict, fmt.Errorf("the %s link is not a file link: %s", in.Kind, link))
		return
	}
	if err := checkOpenable(path); err != nil {
		writeError(w, http.StatusConflict, err)
		return
	}
	if err := s.open(path); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"path": path})
}

// openWorkdir answers a request to open the working folder of t. It refuses a
// request that has a kind or a path, since only the folder that the task
// records can be named.
func (s *Server) openWorkdir(w http.ResponseWriter, r *http.Request, t *board.Task, in openRequest) {
	switch {
	case in.Kind != "" || in.Path != nil:
		writeError(w, http.StatusBadRequest, errors.New("a request to open the working folder names no kind and no path"))
		return
	case in.Workdir != openFiles && in.Workdir != openTerminal:
		writeError(w, http.StatusBadRequest, fmt.Errorf("workdir must be %q or %q, not %q", openFiles, openTerminal, in.Workdir))
		return
	case t.Workdir == "":
		writeError(w, http.StatusConflict, fmt.Errorf("%s has no working folder", t.ID))
		return
	case !filepath.IsAbs(t.Workdir):
		writeError(w, http.StatusConflict, fmt.Errorf("the working folder is not an absolute path: %s", t.Workdir))
		return
	}
	if err := checkFolder(t.Workdir); err != nil {
		writeError(w, http.StatusConflict, err)
		return
	}
	var err error
	if in.Workdir == openFiles {
		err = s.open(t.Workdir)
	} else {
		// The request's own context ends when the page gives up, which
		// could be between the two calls that open and raise the terminal.
		// A backend that does not answer still ends after terminalWait.
		ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), s.terminalWait)
		defer cancel()
		err = s.openTerminal(ctx, t.ID+" folder", t.Workdir)
	}
	switch {
	case errors.Is(err, errNoTerminal):
		writeError(w, http.StatusConflict, err)
		return
	case err != nil:
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"path": t.Workdir})
}

// checkFolder returns an error that names dir when it is not a folder that
// exists.
func checkFolder(dir string) error {
	info, err := os.Stat(dir)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return fmt.Errorf("the folder does not exist: %s", dir)
	case err != nil:
		return err
	case !info.IsDir():
		return fmt.Errorf("not a folder: %s", dir)
	}
	return nil
}

// defaultTerminalWait is how long [Server.openWorkdir] gives a terminal to
// open.
const defaultTerminalWait = 10 * time.Second

// errNoTerminal is what [openTerminalWithSystem] returns on a system whose
// terminal the server does not know.
var errNoTerminal = errors.New("this system has no terminal that the dashboard knows")

// openableWorkdir returns the ways that the server can open the working
// folder of t, in the order [openFiles], [openTerminal]. It does not look for
// the folder. It is empty when t has no working folder, or one that is not an
// absolute path, which [Server.openWorkdir] refuses.
func (s *Server) openableWorkdir(t *board.Task) []string {
	if !filepath.IsAbs(t.Workdir) {
		return nil
	}
	ways := []string{openFiles}
	if s.canOpenTerminal() {
		ways = append(ways, openTerminal)
	}
	return ways
}

// defaultOpenTerminal opens a terminal at dir with the session backend of the
// project, or with the system's terminal application when the backend has
// none.
func (s *Server) defaultOpenTerminal(ctx context.Context, name, dir string) error {
	err := s.hub.project().OpenTerminal(ctx, name, dir)
	if !errors.Is(err, board.ErrNoTerminal) {
		return err
	}
	return s.openTerminalApp(dir)
}

// defaultCanOpenTerminal tells whether [Server.defaultOpenTerminal] has a
// terminal: the backend of the project has one, or the system has one that the
// server knows. A backend that cannot be chosen counts as no backend, as for
// [Server.defaultOpenTerminal].
func (s *Server) defaultCanOpenTerminal() bool {
	return s.hub.project().CanOpenTerminal() || s.hasTerminalApp()
}

// systemHasTerminal tells whether this system has a terminal application that
// the server knows: Terminal on macOS.
func systemHasTerminal() bool { return runtime.GOOS == "darwin" }

// openTerminalWithSystem opens the terminal application of the system at dir.
func openTerminalWithSystem(dir string) error {
	if !systemHasTerminal() {
		return errNoTerminal
	}
	return runOpener("open", "-a", "Terminal", dir)
}

// linkPath returns the local path that link names, if link is a file URL of
// an absolute path on this machine. A link with a query or a fragment is not
// one: its path alone can name a different file.
func linkPath(link string) (string, bool) {
	u, err := url.Parse(link)
	if err != nil || strings.ContainsAny(link, "?#") {
		return "", false
	}
	if u.Scheme != "file" || (u.Host != "" && u.Host != "localhost") || !filepath.IsAbs(u.Path) {
		return "", false
	}
	return u.Path, true
}

// openableLinks returns, sorted, the kinds of links that [Server.handleOpen]
// accepts as file links. It does not look for the files.
func openableLinks(links map[string]string) []string {
	var kinds []string
	for kind, link := range links {
		if _, ok := linkPath(link); ok {
			kinds = append(kinds, kind)
		}
	}
	slices.Sort(kinds)
	return kinds
}

func checkOpenable(path string) error {
	info, err := os.Stat(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return fmt.Errorf("the file does not exist: %s", path)
	case err != nil:
		return err
	case !info.Mode().IsRegular() && !info.IsDir():
		return fmt.Errorf("not a file or a folder: %s", path)
	}
	return nil
}

// SystemOpener returns the command that opens its one argument with the
// default application: open on macOS, xdg-open on other Unix systems.
func SystemOpener() string {
	if runtime.GOOS == "darwin" {
		return "open"
	}
	return "xdg-open"
}

// openerWait is how long [openWithSystem] waits for the opener to fail.
const openerWait = 5 * time.Second

// openWithSystem opens path with the system's default application. An opener
// that still runs after [openerWait] counts as a success, since xdg-open can
// run as long as the application that it starts.
func openWithSystem(path string) error {
	return runOpener(SystemOpener(), path)
}

// runOpener runs the command name with args, and waits for it as
// [openWithSystem] says.
func runOpener(name string, args ...string) error {
	// A file, not a pipe: the application inherits it, and a pipe would hold
	// Wait until the application ends.
	printed, err := os.CreateTemp("", "acs-open-*")
	if err != nil {
		return err
	}
	defer func() {
		_ = printed.Close()
		_ = os.Remove(printed.Name())
	}()
	cmd := exec.Command(name, args...)
	cmd.Stderr = printed
	if err := cmd.Start(); err != nil {
		return err
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		if err == nil {
			return nil
		}
		text, _ := os.ReadFile(printed.Name())
		return fmt.Errorf("%s: %w: %s", name, err, strings.TrimSpace(string(text)))
	case <-time.After(openerWait):
		return nil
	}
}
