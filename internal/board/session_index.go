package board

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// sessionIndexPath returns the file of the session index for session. The
// index is in the state directory of the person, ~/.local/state or an
// absolute XDG_STATE_HOME. It has one file for each session, which holds the
// root of the board with the session's [SessionRecord]. The index exists for a
// hook with no ACS_BOARD that runs in a worktree: a walk up from there finds
// no acs.yaml, so only the index leads to the board.
func sessionIndexPath(session string) (string, error) {
	if session == "" || session != filepath.Base(session) || session == ".." || session == "." {
		return "", fmt.Errorf("session ID %q is not a file name", session)
	}
	state := os.Getenv("XDG_STATE_HOME")
	if !filepath.IsAbs(state) {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		state = filepath.Join(home, ".local", "state")
	}
	return filepath.Join(state, "acs", "sessions", session), nil
}

// indexedBoard returns the board root that the index holds for session. ok is
// false when it holds none.
func indexedBoard(session string) (root string, ok bool) {
	path, err := sessionIndexPath(session)
	if err != nil {
		return "", false
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", false
	}
	root = strings.TrimSpace(string(data))
	return root, root != ""
}

// indexedBoardRoot returns the board root that the index holds for session,
// when that root is an absolute path with an acs.yaml. An entry for a board
// that is gone, or a damaged one, gives ok false.
func indexedBoardRoot(session string) (root string, ok bool) {
	root, ok = indexedBoard(session)
	if !ok || !filepath.IsAbs(root) {
		return "", false
	}
	if _, err := os.Stat(filepath.Join(root, ConfigFile)); err != nil {
		return "", false
	}
	return root, true
}

// indexSession makes the index name p as the board of session. A failure
// prints a warning only: the entry serves a later resume, not the caller.
func (p *Project) indexSession(session string) {
	if root, ok := indexedBoard(session); ok && root == p.Root {
		return
	}
	err := func() error {
		path, err := sessionIndexPath(session)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		return writeFileAtomic(filepath.Dir(path), path, []byte(p.Root+"\n"))
	}()
	if err != nil {
		fmt.Fprintf(os.Stderr, "acs: indexing session %s: %v\n", session, err)
	}
}

// unindexSession removes the index entry of session, if it names p. An entry
// that names another board stays: a copy of a board holds the same records.
func (p *Project) unindexSession(session string) error {
	if root, ok := indexedBoard(session); !ok || root != p.Root {
		return nil
	}
	path, err := sessionIndexPath(session)
	if err != nil {
		return err
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}
