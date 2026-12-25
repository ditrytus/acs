package board

import (
	"slices"
	"time"

	"github.com/ditrytus/acs/internal/eventlog"
)

// eventFacts are what the fold keeps of the events of one task for the readers
// of its sessions, of whether it is stale, of its open question and of its last
// visible note, so that they need no raw event.
type eventFacts struct {
	spawns []spawnFact

	hasLast  bool
	lastSeq  int
	lastTime time.Time

	ask  askFact
	note string

	// failed holds the last failed action of each triggered move, by the
	// trigger, the target and the transition.
	failed []failedFact
}

// failedFact is the last failed action of one triggered move that the task
// recorded.
type failedFact struct {
	seq                                   int
	at                                    time.Time
	action, on, to, transition, errOutput string
}

// spawnFact holds the fields of a [spawnRecord] that the fold of the spawn,
// prompt-acked and closed events sets.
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
	// A delivery that the engine failed is no activity of the task, so its
	// retries do not hide a silent one.
	if !failedDelivery(e) {
		f.hasLast, f.lastSeq, f.lastTime = true, e.Seq(), e.Time
	}
	f.applySpawn(e)
	if e.ShortType() == TypeTaskAsked {
		var d TaskAsked
		if e.DecodeData(&d) == nil {
			f.ask = askFact{seq: e.Seq(), actor: e.Actor, question: d.Question, kind: d.Kind}
		}
	}
	if e.ShortType() == TypeActionRan {
		var d ActionRan
		if e.DecodeData(&d) == nil && !d.Pass && d.On != "" {
			nf := failedFact{seq: e.Seq(), at: e.Time, action: d.Action, on: d.On, to: d.To, transition: d.Transition, errOutput: d.Error}
			if i := slices.IndexFunc(f.failed, func(o failedFact) bool { return o.sameMove(nf) }); i >= 0 {
				f.failed[i] = nf
			} else {
				f.failed = append(f.failed, nf)
			}
		}
	}
	if text, ok := noteText(e); ok {
		f.note = text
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

// sameMove reports whether o is a failure of the same triggered move as f.
func (f failedFact) sameMove(o failedFact) bool {
	return f.on == o.on && f.to == o.to && f.transition == o.transition
}

func (f eventFacts) clone() eventFacts {
	f.failed = slices.Clone(f.failed)
	f.spawns = slices.Clone(f.spawns)
	return f
}
