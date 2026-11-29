package board

import (
	"sync"

	"github.com/ditrytus/acs/internal/eventlog"
)

// A keptState is the last state that a project read or wrote, with the
// version of the log that it is the fold of.
type keptState struct {
	mu      sync.Mutex
	state   *State
	version eventlog.Version
}

func (k *keptState) set(s *State, v eventlog.Version) {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.state, k.version = s, v
}

// current returns the kept state if it is the fold of version v, else nil.
func (k *keptState) current(v eventlog.Version) *State {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.version != v {
		return nil
	}
	return k.state
}

func (k *keptState) last() *State {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.state
}

// KeepState makes p keep the state that it reads or writes, so that one
// command decodes the log as few times as it can. Callers then share one
// [State] and must not change it. A process that serves many requests, such
// as the dashboard, must not use it.
func (p *Project) KeepState() {
	if p.kept == nil {
		p.kept = &keptState{}
	}
}

// latest returns the state that p last read or wrote, also when a different
// process added events since then: it is for what a command reports about
// its own write. With no kept state, it is [Project.State].
func (p *Project) latest() (*State, error) {
	if p.kept != nil {
		if s := p.kept.last(); s != nil {
			return s, nil
		}
	}
	return p.State()
}
