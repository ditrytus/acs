package board

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// A PollPass is the record of one polling pass: what it did, or what it
// reached before something ended it. The engine keeps the record of the last
// pass beside the board, not in the log ([Project.LastPoll]).
type PollPass struct {
	// By is the command that ran the pass.
	By string `json:"by"`
	// PID and ProcessStarted name the process of the pass. They tell a pass
	// that still runs from one that was cut short.
	PID            int       `json:"pid"`
	ProcessStarted time.Time `json:"process_started"`
	Started        time.Time `json:"started"`
	// Ended is zero until the pass ends.
	Ended time.Time `json:"ended,omitzero"`
	// Probes is how many probes ran, a failed one included, and Fired how
	// many of them exited 0.
	Probes int        `json:"probes"`
	Fired  int        `json:"fired"`
	Moves  []PollMove `json:"moves,omitempty"`
	Errors []string   `json:"errors,omitempty"`
	// Held lists the moves that wait for room or for an open item.
	Held []PollHeld `json:"held,omitempty"`
	// Dropped lists the moves that the pass did not make, because the task
	// changed status after the pass read it.
	Dropped []PollDropped `json:"dropped,omitempty"`
}

// A PollHeld is a move whose probe fired and that only limits refuse, at
// least one of them a named limit, or that an open item holds.
type PollHeld struct {
	ID     string `json:"id"`
	From   string `json:"from"`
	To     string `json:"to"`
	On     string `json:"on"`
	Reason string `json:"reason"`
	ByItem bool   `json:"by_item,omitempty"`
}

// String returns the line that reports h.
func (h PollHeld) String() string {
	waits := "waits for room"
	if h.ByItem {
		waits = "held by an item"
	}
	return fmt.Sprintf("%s: %s: %s -> %s (on %s): %s", h.ID, waits, h.From, h.To, h.On, h.Reason)
}

// A PollDropped is a move whose probe fired for a task that changed status
// after the pass read it.
type PollDropped struct {
	ID   string `json:"id"`
	From string `json:"from"`
	To   string `json:"to"`
	On   string `json:"on"`
}

// String returns the line that reports d.
func (d PollDropped) String() string {
	return fmt.Sprintf("%s: not moved: %s -> %s (on %s): the task changed status after the pass read it", d.ID, d.From, d.To, d.On)
}

// Summary returns the one line that sums up the pass. A pass that did not end
// has no duration.
func (r PollPass) Summary() string {
	took := ""
	if !r.Ended.IsZero() {
		took = fmt.Sprintf(" in %.1fs", r.Ended.Sub(r.Started).Seconds())
	}
	items := 0
	for _, h := range r.Held {
		if h.ByItem {
			items++
		}
	}
	room := len(r.Held) - items
	waits := "moves wait"
	if room == 1 {
		waits = "move waits"
	}
	line := fmt.Sprintf("poll: %s%s, %s, %s, %d %s for room",
		countOf(r.Probes, "probe"), took, countOf(len(r.Moves), "move"), countOf(len(r.Errors), "error"), room, waits)
	if items > 0 {
		line += fmt.Sprintf(", %d held by items", items)
	}
	return line
}

func countOf(n int, noun string) string {
	if n != 1 {
		noun += "s"
	}
	return fmt.Sprintf("%d %s", n, noun)
}

// pollRecordPath is the file of the record of the last polling pass.
func (p *Project) pollRecordPath() string {
	return filepath.Join(p.Root, PromptDir, "poll", "last.json")
}

// LastPoll returns the record of the last polling pass, whoever ran it.
// running reports whether that pass still runs: a record with no end whose
// process is gone is a pass that was cut short. ok is false when no pass is
// recorded.
func (p *Project) LastPoll() (pass PollPass, running, ok bool, err error) {
	pass, ok, err = p.readPollRecord()
	if err != nil || !ok {
		return PollPass{}, false, false, err
	}
	running = pass.Ended.IsZero() && p.waitRecordLive(WaitRecord{PID: pass.PID, Started: pass.ProcessStarted})
	return pass, running, true, nil
}

// readPollRecord reads the record of the last pass. ok is false when there is
// none.
func (p *Project) readPollRecord() (pass PollPass, ok bool, err error) {
	data, err := os.ReadFile(p.pollRecordPath())
	if errors.Is(err, os.ErrNotExist) {
		return PollPass{}, false, nil
	}
	if err != nil {
		return PollPass{}, false, err
	}
	if err := json.Unmarshal(data, &pass); err != nil {
		return PollPass{}, false, fmt.Errorf("%s: %w", p.pollRecordPath(), err)
	}
	return pass, true, nil
}

// writePollRecord writes pass as the record of the last pass. It does not
// overwrite the record of a pass of a different process that started later. A
// development build writes nothing to a board that it must not write to.
func (p *Project) writePollRecord(pass PollPass) error {
	if p.checkLiveBoard() != nil {
		return nil
	}
	if last, ok, err := p.readPollRecord(); err == nil && ok && last.PID != pass.PID && last.Started.After(pass.Started) {
		return nil
	}
	path := p.pollRecordPath()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	if err := ensureIgnored(p.Root, PromptDir); err != nil {
		return err
	}
	data, err := json.Marshal(pass)
	if err != nil {
		return err
	}
	return writeFileAtomic(filepath.Dir(path), path, data)
}
