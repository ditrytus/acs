package dashboard

import (
	"log"
	"time"

	"github.com/ditrytus/acs/internal/board"
)

// A relayView says whether the relay of the board runs, and when the last
// poll pass ended, or started while it still runs. LastPass is nil while no
// pass is recorded.
type relayView struct {
	Running  bool       `json:"running"`
	LastPass *time.Time `json:"last_pass,omitempty"`
}

func relayOf(p *board.Project) (relayView, error) {
	_, live, err := p.LiveRelay()
	if err != nil {
		return relayView{}, err
	}
	v := relayView{Running: live}
	pass, _, ok, err := p.LastPoll()
	if err != nil || !ok {
		return v, err
	}
	at := pass.Ended
	if at.IsZero() {
		at = pass.Started
	}
	v.LastPass = &at
	return v, nil
}

// relayChanged reports whether the relay started or stopped, or a pass ended,
// since the last call. Neither writes an event, so the pages learn of it from
// this. Only [hub.tick] and [newHub] call it, never both at once.
func (h *hub) relayChanged() bool {
	v, err := relayOf(h.project())
	if err != nil {
		log.Printf("acs dashboard: warning: could not read the relay: %v", err)
		return false
	}
	var pass time.Time
	if v.LastPass != nil {
		pass = *v.LastPass
	}
	changed := v.Running != h.relayRunning || !pass.Equal(h.relayPass)
	h.relayRunning, h.relayPass = v.Running, pass
	return changed
}
