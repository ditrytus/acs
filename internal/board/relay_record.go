package board

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// RelayAgent names the relay in the output of [Project.Up], and gives the name
// of its tab in the project's workspace.
const RelayAgent = "relay"

// ErrRelayRuns means that a relay already runs for the board.
var ErrRelayRuns = errors.New("a relay already runs for this board")

// A RelayRecord is the fact that one `acs relay` process runs for the board.
// [Project.RecordRelay] writes it, and [Project.LiveRelay] treats it as
// absent once its process is gone or a different one holds its pid, as a
// [WaitRecord] does.
type RelayRecord struct {
	Project string    `json:"project"`
	PID     int       `json:"pid"`
	Started time.Time `json:"started"`
}

func (p *Project) relayRecordPath() string {
	return filepath.Join(p.Root, PromptDir, RelayAgent, RelayAgent+".json")
}

// RecordRelay records that the running process is the relay of the board, and
// returns a function that removes the record. It returns [ErrRelayRuns], with
// the process and the start time of the other relay, while one runs. A record
// of the running process itself is replaced: a relay that restarts in place
// keeps its process.
func (p *Project) RecordRelay() (release func(), err error) {
	if err := p.checkLiveBoard(); err != nil {
		return nil, err
	}
	path := p.relayRecordPath()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	if err := ensureIgnored(p.Root, PromptDir); err != nil {
		return nil, err
	}
	pid := os.Getpid()
	err = withSpawnLock(p.Root, "", RelayAgent, func() error {
		rec, live, err := p.LiveRelay()
		if err != nil {
			return err
		}
		if live && rec.PID != pid {
			return fmt.Errorf("%w (pid %d, started %s)", ErrRelayRuns, rec.PID, rec.Started.UTC().Format(time.RFC3339))
		}
		started, ok, err := p.processStartTime(pid)
		if err != nil {
			return err
		}
		if !ok {
			return fmt.Errorf("could not read this process's own start time (pid %d)", pid)
		}
		data, err := json.Marshal(RelayRecord{Project: p.Config.Name, PID: pid, Started: started})
		if err != nil {
			return err
		}
		return writeFileAtomic(filepath.Dir(path), path, data)
	})
	if err != nil {
		return nil, err
	}
	return p.RemoveRelayRecord, nil
}

// LiveRelay returns the record of the relay of the board. ok is false when no
// relay runs, also for a record that cannot be decoded: [Project.RecordRelay]
// then replaces it.
func (p *Project) LiveRelay() (RelayRecord, bool, error) {
	rec, ok, err := p.readRelayRecord()
	if err != nil || !ok || !p.waitRecordLive(WaitRecord{PID: rec.PID, Started: rec.Started}) {
		return RelayRecord{}, false, err
	}
	return rec, true, nil
}

// RemoveRelayRecord removes the record of the relay, if it is the running
// process.
func (p *Project) RemoveRelayRecord() {
	if rec, ok, err := p.readRelayRecord(); err == nil && ok && rec.PID == os.Getpid() {
		_ = os.Remove(p.relayRecordPath())
	}
}

func (p *Project) readRelayRecord() (rec RelayRecord, ok bool, err error) {
	data, err := os.ReadFile(p.relayRecordPath())
	if errors.Is(err, os.ErrNotExist) {
		return RelayRecord{}, false, nil
	}
	if err != nil {
		return RelayRecord{}, false, err
	}
	if json.Unmarshal(data, &rec) != nil {
		return RelayRecord{}, false, nil
	}
	return rec, true, nil
}
