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

// newFileWatch watches the directory of p's log and the session records of
// p ([fileWatch.addSessions]). The caller must close the watch.
func newFileWatch(p *board.Project) (*fileWatch, error) {
	watcher, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, err
	}
	w := &fileWatch{
		watcher:     watcher,
		logName:     filepath.Base(p.Log.Path()),
		sessionsDir: board.SessionRecordsDir(p.Root),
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

// addSessions watches the session record directory. While that directory does
// not exist, it watches the directory above it, when there is one, to see it
// made; the watch of the log's directory sees that one made. The directory
// above is not watched otherwise: it holds many files, and on some systems
// a watch opens each file of its directory.
func (w *fileWatch) addSessions() error {
	watched := w.watcher.WatchList()
	if slices.Contains(watched, w.sessionsDir) {
		return nil
	}
	parent := filepath.Dir(w.sessionsDir)
	if !exists(w.sessionsDir) {
		if !slices.Contains(watched, parent) {
			if err := w.watcher.Add(parent); err != nil && !errors.Is(err, fs.ErrNotExist) {
				return err
			}
		}
		// It can be made before the watch of its parent starts.
		if !exists(w.sessionsDir) {
			return nil
		}
	}
	if slices.Contains(w.watcher.WatchList(), parent) {
		if err := w.watcher.Remove(parent); err != nil {
			return err
		}
	}
	return w.watcher.Add(w.sessionsDir)
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return !errors.Is(err, fs.ErrNotExist)
}

// watchSessions is [fileWatch.addSessions] for a watch that already runs: it
// logs an error once for each distinct text, and reports whether the session
// records are watched or do not exist yet.
func (w *fileWatch) watchSessions() bool {
	err := w.addSessions()
	if err == nil {
		return true
	}
	if msg := err.Error(); msg != w.failed {
		w.failed = msg
		log.Printf("acs dashboard: warning: could not watch the session records, looking once a second: %v", err)
	}
	return false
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

// concerns reports whether path names the log, a session record, or a
// directory that holds the session records.
func (w *fileWatch) concerns(path string) bool {
	name := filepath.Base(path)
	if name == w.logName || name == board.PromptDir || name == board.SessionRecordDir {
		return true
	}
	_, record := board.SessionIDFromRecordName(name)
	return record && filepath.Base(filepath.Dir(path)) == board.SessionRecordDir
}

func (w *fileWatch) close() {
	_ = w.watcher.Close()
}
