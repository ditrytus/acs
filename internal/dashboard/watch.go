package dashboard

import (
	"errors"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"slices"

	"github.com/ditrytus/acs/internal/board"
	"github.com/fsnotify/fsnotify"
)

// A fileWatch reports by the system's file events that the log or a session
// record changed.
type fileWatch struct {
	watcher     *fsnotify.Watcher
	logName     string
	sessionsDir string

	// changed holds at most one value: a change that no one took yet.
	changed chan struct{}

	// failed is the text of the last error that was logged.
	failed string
}

// newFileWatch watches the directory of p's log, and the session record
// directory of p when it exists; [fileWatch.watchSessions] adds one that is
// made later. The caller must close the watch.
func newFileWatch(p *board.Project) (*fileWatch, error) {
	watcher, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, err
	}
	w := &fileWatch{
		watcher:     watcher,
		logName:     filepath.Base(p.Log.Path()),
		sessionsDir: filepath.Join(p.Root, board.PromptDir, board.SessionRecordDir),
		changed:     make(chan struct{}, 1),
	}
	if err := watcher.Add(filepath.Dir(p.Log.Path())); err != nil {
		_ = watcher.Close()
		return nil, err
	}
	if err := w.addSessions(); err != nil {
		_ = watcher.Close()
		return nil, err
	}
	go w.forward()
	return w, nil
}

// addSessions watches the session record directory, unless it is watched
// already or does not exist.
func (w *fileWatch) addSessions() error {
	if slices.Contains(w.watcher.WatchList(), w.sessionsDir) {
		return nil
	}
	if _, err := os.Stat(w.sessionsDir); errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return w.watcher.Add(w.sessionsDir)
}

// watchSessions is [fileWatch.addSessions] for a watch that already runs: it
// logs an error once for each distinct text.
func (w *fileWatch) watchSessions() {
	err := w.addSessions()
	if err == nil {
		return
	}
	if msg := err.Error(); msg != w.failed {
		w.failed = msg
		log.Printf("acs dashboard: warning: could not watch the session records, looking once a second: %v", err)
	}
}

// forward drains the watcher until it is closed, so that the watcher never
// waits for a tick to end.
func (w *fileWatch) forward() {
	for {
		select {
		case e, ok := <-w.watcher.Events:
			if !ok {
				return
			}
			if !w.concerns(e.Name) {
				continue
			}
		case err, ok := <-w.watcher.Errors:
			if !ok {
				return
			}
			// An error can mean that events were lost, so look anyway.
			log.Printf("acs dashboard: warning: file watch: %v", err)
		}
		select {
		case w.changed <- struct{}{}:
		default:
		}
	}
}

// concerns reports whether path names the log or a session record.
func (w *fileWatch) concerns(path string) bool {
	name := filepath.Base(path)
	if name == w.logName {
		return true
	}
	_, record := board.SessionIDFromRecordName(name)
	return record && filepath.Base(filepath.Dir(path)) == board.SessionRecordDir
}

func (w *fileWatch) close() {
	_ = w.watcher.Close()
}
