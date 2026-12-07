package board

import (
	"slices"
	"time"

	"github.com/ditrytus/acs/internal/eventlog"
)

// eventFacts are what the fold keeps of the events of one task for the
// readers that once scanned them: the sessions of the task, its stale mark, its
// open question and its last visible note. A reader of these facts asks
// [Task.Events] no more, so it needs no read of the log.
type eventFacts struct {
	spawns []spawnFact

	hasLast  bool
	lastSeq  int
	lastTime time.Time

	hasAsk bool
	ask    askFact

	hasNote bool
	note    string
}

// spawnFact is what [spawnRecord] holds, with no field that the fold of a spawn
// event leaves unset.
type spawnFact struct {
	agent, name, backend, ref, promptHash, resumedFrom string
	ackedHash                                          string
	ackedAt                                            time.Time
	closed                                             bool
	result                                             string
	seq                                                int
	spawnedAt, closedAt                                time.Time
}

// askFact is the last task.asked event of a task that decodes.
type askFact struct {
	seq      int
	actor    string
	question string
	kind     string
}

// record keeps e as an event of t: it adds e to the raw events and to the
// facts. Every fold of an event that [Task.Events] gives uses it.
func (t *Task) record(e eventlog.Event) {
	t.events = append(t.events, e)
	t.facts.apply(e)
}

// apply folds e, an event of the task, into f.
func (f *eventFacts) apply(e eventlog.Event) {
	f.hasLast, f.lastSeq, f.lastTime = true, e.Seq(), e.Time
	f.applySpawn(e)
	if e.ShortType() == TypeTaskAsked {
		var d TaskAsked
		if e.DecodeData(&d) == nil {
			f.hasAsk, f.ask = true, askFact{seq: e.Seq(), actor: e.Actor, question: d.Question, kind: d.Kind}
		}
	}
	if text, ok := noteText(e); ok {
		f.hasNote, f.note = true, text
	}
}

// applySpawn folds the spawn events: the same fold as [spawnRecords].
func (f *eventFacts) applySpawn(e eventlog.Event) {
	switch e.ShortType() {
	case TypeSessionSpawned:
		var d SessionSpawned
		_ = e.DecodeData(&d)
		f.spawns = append(f.spawns, spawnFact{
			agent: d.Agent, name: d.Name, backend: d.Backend, ref: d.Ref, promptHash: d.PromptHash, resumedFrom: resumedFrom(d),
			seq: e.Seq(), spawnedAt: e.Time,
		})
	case TypeSessionPromptAcked:
		var d SessionPromptAcked
		_ = e.DecodeData(&d)
		for i := len(f.spawns) - 1; i >= 0; i-- {
			if f.spawns[i].agent == d.Agent {
				f.spawns[i].ackedHash, f.spawns[i].ackedAt = d.NewHash, e.Time
				break
			}
		}
	case TypeSessionClosed:
		var d SessionClosed
		_ = e.DecodeData(&d)
		for i := range f.spawns {
			if sp := &f.spawns[i]; !sp.closed && sp.backend == d.Backend && sp.ref == d.Ref {
				sp.closed, sp.result, sp.closedAt = true, d.Result, e.Time
				break
			}
		}
	}
}

// spawnRecords returns a copy of each spawn record of the task, in the order
// of their events. A caller may change the copies.
func (f *eventFacts) spawnRecords() []*spawnRecord {
	out := make([]*spawnRecord, len(f.spawns))
	for i, sp := range f.spawns {
		out[i] = &spawnRecord{
			Session: Session{
				Agent: sp.agent, Name: sp.name, Backend: sp.backend, Ref: sp.ref, PromptHash: sp.promptHash,
				ResumedFrom: sp.resumedFrom, AckedHash: sp.ackedHash, AckedAt: sp.ackedAt, Closed: sp.closed, Result: sp.result,
			},
			seq: sp.seq, spawnedAt: sp.spawnedAt, closedAt: sp.closedAt,
		}
	}
	return out
}

func (f eventFacts) clone() eventFacts {
	f.spawns = slices.Clone(f.spawns)
	return f
}
