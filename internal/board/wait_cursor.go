package board

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// CursorDir is the directory, relative to [PromptDir], where the engine
// stores each agent type's wait cursor: the last sequence that a plain
// `acs wait` printed for it. The cursor is keyed by agent type, not by
// session, so a fresh session of that type continues where an earlier
// session of the same type stopped, even after a crash or a context
// compaction lost the number.
const CursorDir = "cursors"

// A WaitCursor is the last sequence that `acs wait` printed for one agent
// type of one project.
type WaitCursor struct {
	Sequence int `json:"sequence"`
}

// cursorPath returns the file that stores agent's wait cursor.
func (p *Project) cursorPath(agent string) string {
	return filepath.Join(p.Root, PromptDir, CursorDir, agent+".json")
}

// ReadCursor returns the wait cursor stored for agent. ok is false, with no
// error, when agent has none stored yet.
func (p *Project) ReadCursor(agent string) (seq int, ok bool, err error) {
	data, err := os.ReadFile(p.cursorPath(agent))
	if errors.Is(err, os.ErrNotExist) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, err
	}
	var c WaitCursor
	if err := json.Unmarshal(data, &c); err != nil {
		return 0, false, err
	}
	return c.Sequence, true, nil
}

// WriteCursor stores seq as agent's wait cursor, replacing any earlier
// value. It writes a temporary file beside the cursor and renames it into
// place, so a concurrent [Project.ReadCursor] never sees a partial file.
func (p *Project) WriteCursor(agent string, seq int) error {
	dir := filepath.Join(p.Root, PromptDir, CursorDir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if err := ensureIgnored(p.Root, PromptDir); err != nil {
		return err
	}
	data, err := json.Marshal(WaitCursor{Sequence: seq})
	if err != nil {
		return err
	}
	return writeFileAtomic(dir, p.cursorPath(agent), data)
}

// writeFileAtomic writes data to a temporary file in dir and renames it to
// path, so a concurrent reader never sees a partial file.
func writeFileAtomic(dir, path string, data []byte) error {
	return writeFileAtomicPrefix(dir, ".tmp-", path, data)
}

// writeFileAtomicPrefix is [writeFileAtomic] with a name for the temporary
// file that starts with prefix.
func writeFileAtomicPrefix(dir, prefix, path string, data []byte) error {
	tmp, err := os.CreateTemp(dir, prefix+"*")
	if err != nil {
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		_ = os.Remove(tmp.Name())
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmp.Name())
		return err
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		_ = os.Remove(tmp.Name())
		return err
	}
	return nil
}

// CursorStatus returns agent's stored wait cursor, how many events in the
// log follow it, and how many of those are waking events for agent
// ([Project.classifyEvent]) rather than quiet ones. ok is false, with no
// error, when agent has no cursor stored yet; waiting and waking are then
// meaningless.
func (p *Project) CursorStatus(agent string) (seq int, ok bool, waiting int, waking int, err error) {
	seq, ok, err = p.ReadCursor(agent)
	if err != nil || !ok {
		return seq, ok, 0, 0, err
	}
	events, err := p.Log.ReadAll()
	if err != nil {
		return 0, false, 0, 0, p.explain(err)
	}
	tail := eventsAfter(events, seq)
	n, err := p.countWaking(events, tail, agent)
	if err != nil {
		return 0, false, 0, 0, p.explain(err)
	}
	return seq, true, len(tail), n, nil
}

// ResetCursor sets a's own wait cursor to seq, or, with clear true, removes
// it, so the next plain `acs wait` of a's agent type behaves as if it had
// never run. It also forgets which stale tasks a wait already reported, so
// the next wait reports each of them again. Only a human may reset a cursor: an agent type's cursor tracks
// what its own sessions have been shown, and a session correcting its own
// history would defeat the point of storing it.
func (p *Project) ResetCursor(a Actor, seq int, clear bool) error {
	if !a.IsHuman() {
		return fmt.Errorf("only a human can reset a wait cursor; you are %s", a.Name)
	}
	if err := os.Remove(p.stalePath(a.Name)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if clear {
		err := os.Remove(p.cursorPath(a.Name))
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	return p.WriteCursor(a.Name, seq)
}
