package board

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
)

// refusalSuffix names a [RefusalRecord] file in [WaitDir], apart from the
// [WaitRecord] file of the same session that lives in the same directory.
const refusalSuffix = ".refusal.json"

// A RefusalRecord is what [Project.stopGuard] remembers about the last time
// it refused one session's Stop hook: the session's agent type's
// [WaitCursor] at that moment, and how many times in a row it has refused
// this session. The next Stop hook for the same session, still with no live
// wait, reads the cursor again and compares it against Cursor: a cursor
// that moved is real progress (the session ran `acs wait`, even one that
// returned at once because events were already pending); a cursor that did
// not move is the lapse the guard exists to catch.
type RefusalRecord struct {
	Session   string `json:"session"`
	Cursor    int    `json:"cursor"`
	HasCursor bool   `json:"has_cursor"`
	Count     int    `json:"count"`
}

// refusalRecordPath returns the file that records session's last Stop
// refusal.
func (p *Project) refusalRecordPath(session string) string {
	return filepath.Join(p.Root, PromptDir, WaitDir, session+refusalSuffix)
}

// readRefusalRecord returns the [RefusalRecord] stored for session. ok is
// false, with no error, when session is empty or has none stored.
func (p *Project) readRefusalRecord(session string) (rec RefusalRecord, ok bool, err error) {
	if session == "" {
		return RefusalRecord{}, false, nil
	}
	data, err := os.ReadFile(p.refusalRecordPath(session))
	if errors.Is(err, os.ErrNotExist) {
		return RefusalRecord{}, false, nil
	}
	if err != nil {
		return RefusalRecord{}, false, err
	}
	if err := json.Unmarshal(data, &rec); err != nil {
		return RefusalRecord{}, false, err
	}
	return rec, true, nil
}

// writeRefusalRecord stores rec, replacing any record already stored for
// rec.Session. It does nothing when rec.Session is empty: there is no
// session for a later Stop hook to ever look this up by.
func (p *Project) writeRefusalRecord(rec RefusalRecord) error {
	if rec.Session == "" {
		return nil
	}
	dir := filepath.Join(p.Root, PromptDir, WaitDir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if err := ensureIgnored(p.Root, PromptDir); err != nil {
		return err
	}
	data, err := json.Marshal(rec)
	if err != nil {
		return err
	}
	return os.WriteFile(p.refusalRecordPath(rec.Session), data, 0o644)
}

// clearRefusalRecord removes the [RefusalRecord] stored for session, if
// there is one. [Project.stopGuard] calls it once a live wait passes a stop
// through, and once it gives up, so that a later, unrelated refusal never
// starts from a stale count or cursor. An empty session does nothing.
func (p *Project) clearRefusalRecord(session string) error {
	if session == "" {
		return nil
	}
	err := os.Remove(p.refusalRecordPath(session))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}
