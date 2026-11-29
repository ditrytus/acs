package dashboard

import (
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
)

// An openRequest is the body of `POST /api/tasks/{id}/open`. It has no path:
// only a link that the task holds can name what the server opens.
type openRequest struct {
	Kind string `json:"kind"`
}

// handleOpen serves `POST /api/tasks/{id}/open`. It opens one link of a task,
// a file or a folder, with the default application of the system. The server
// does this because a page cannot open a local file (D23). It records no event.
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
	name := SystemOpener()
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
	cmd := exec.Command(name, path)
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
