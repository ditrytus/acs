package dashboard

import (
	"errors"
	"log"
	"time"

	"github.com/ditrytus/acs/internal/board"
)

// A relayView says whether the relay of the board runs. LastPass is the time
// when the last poll pass ended. While a pass runs, it is the time when that
// pass started. It is nil when no pass is recorded.
type relayView struct {
	Running  bool       `json:"running"`
	LastPass *time.Time `json:"last_pass,omitempty"`
}

// relayOf never fails the view: a record that cannot be read counts as no
// relay, or as no pass, and err says why.
func relayOf(p *board.Project) (relayView, error) {
	_, live, lerr := p.LiveRelay()
	v := relayView{Running: live}
	pass, _, ok, perr := p.LastPoll()
	if err := errors.Join(lerr, perr); !ok {
		return v, err
	}
	at := pass.Ended
	if at.IsZero() {
		at = pass.Started
	}
	v.LastPass = &at
	return v, lerr
}

// relayChanged reports whether the relay started or stopped, or a pass ended,
// since the last call. Neither writes an event, so the pages learn of it from
// this. Only [hub.tick] and [newHub] call it, never both at once.
func (h *hub) relayChanged() bool {
	v, err := relayOf(h.project())
	failed := ""
	if err != nil {
		failed = err.Error()
	}
	if failed != "" && failed != h.relayFailed {
		log.Printf("acs dashboard: warning: could not read the relay: %s", failed)
	}
	h.relayFailed = failed
	var pass time.Time
	if v.LastPass != nil {
		pass = *v.LastPass
	}
	changed := v.Running != h.relayRunning || !pass.Equal(h.relayPass)
	h.relayRunning, h.relayPass = v.Running, pass
	return changed
}
