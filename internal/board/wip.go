package board

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
)

// AgentCounts returns, for each agent type of the profile that has at least
// one task in a status that it owns in state s, the number of those tasks.
// It is the count that a move is checked against for the limit of the
// type: a task that waits is not counted.
func (p *Project) AgentCounts(s *State) map[string]int {
	counts := map[string]int{}
	for _, name := range p.Profile.AgentNames() {
		if n := len(workLimit{has: p.ownedBy(name), waits: p.waits}.holding(s)); n > 0 {
			counts[name] = n
		}
	}
	return counts
}

// A LimitCount is how full one limit of the profile is. Tasks holds the IDs
// of the tasks that hold a slot, and Count is their number.
type LimitCount struct {
	Name  string   `json:"name"`
	Max   int      `json:"max"`
	Count int      `json:"count"`
	Tasks []string `json:"tasks"`
}

// LimitCounts returns how full each limit of the profile is in state s: the
// named limits, and the limits of the agent types, each group by name. The
// tasks that it counts are the tasks that a move is checked against: a task
// that waits is not one of them.
func (p *Project) LimitCounts(s *State) (named, agents []LimitCount) {
	for _, l := range p.workLimits() {
		tasks := l.holding(s)
		if tasks == nil {
			// The JSON of a limit that holds no task has an empty list, not null.
			tasks = []string{}
		}
		c := LimitCount{Name: l.name, Max: l.max, Count: len(tasks), Tasks: tasks}
		if l.agent {
			agents = append(agents, c)
		} else {
			named = append(named, c)
		}
	}
	return named, agents
}

// ownedBy returns the set of the statuses that the agent type name owns, in
// every workflow.
func (p *Project) ownedBy(name string) func(workflow, status string) bool {
	return func(workflow, status string) bool {
		w := p.Profile.Workflows[workflow]
		return w != nil && w.Statuses[status].Owner == name
	}
}

// A workLimit is a maximum of tasks over a set of statuses: a named limit of
// the profile ([profile.Limit]), or the limit of an agent type, whose set is
// the statuses that the type owns in every workflow.
type workLimit struct {
	name  string
	agent bool
	max   int
	has   func(workflow, status string) bool
	waits func(*Task) bool
}

// waits reports whether t waits: for an item that keeps it in its status, or in
// an interrupt status.
func (p *Project) waits(t *Task) bool { return t.ReturnTo != "" || len(p.HeldBy(t)) > 0 }

// workLimits returns each limit of the profile: the agent limits first, then
// the named limits, each group by name.
func (p *Project) workLimits() []workLimit {
	var out []workLimit
	for _, name := range slices.Sorted(maps.Keys(p.Profile.Agents)) {
		limit := p.Profile.Agents[name].Limit
		if limit == nil {
			continue
		}
		out = append(out, workLimit{name: name, agent: true, max: *limit, has: p.ownedBy(name), waits: p.waits})
	}
	for _, name := range slices.Sorted(maps.Keys(p.Profile.Limits)) {
		l := p.Profile.Limits[name]
		out = append(out, workLimit{name: name, max: int(l.Max), has: l.Has, waits: p.waits})
	}
	return out
}

// counts reports whether task t takes a slot of l. A task that waits takes
// none, because no agent works on it. It takes its slot again when the wait
// ends, whether or not l has room.
func (l workLimit) counts(t *Task) bool {
	return !l.waits(t) && l.has(t.Workflow, t.Status)
}

func (l workLimit) holding(s *State) []string {
	var ids []string
	for _, id := range s.Order {
		if l.counts(s.Tasks[id]) {
			ids = append(ids, id)
		}
	}
	return ids
}

func (l workLimit) refusal(holding []string) error {
	format := "limit %s is full (%d of %d): %s"
	if l.agent {
		format = "%s is at its limit (%d of %d): %s"
	}
	return fmt.Errorf(format, l.name, len(holding), l.max, strings.Join(holding, ", "))
}

// entered returns the limits whose set a move of task t into status to
// enters. A move inside a set does not enter it.
func (p *Project) entered(t *Task, to string) []workLimit {
	var out []workLimit
	for _, l := range p.workLimits() {
		if l.has(t.Workflow, to) && !l.counts(t) {
			out = append(out, l)
		}
	}
	return out
}

// full returns the limits that refuse a move of task t into status to.
func (p *Project) full(s *State, t *Task, to string) []workLimit {
	var out []workLimit
	for _, l := range p.entered(t, to) {
		if len(l.holding(s)) >= l.max {
			out = append(out, l)
		}
	}
	return out
}

// refusals returns the refusal of each of the full limits. The limits apply to
// the actors coordinator, system and the agent types; a human's move skips
// them.
func refusals(s *State, full []workLimit) []error {
	var errs []error
	for _, l := range full {
		errs = append(errs, l.refusal(l.holding(s)))
	}
	return errs
}

// A waitError is the refusal of a move that only limits refuse, at least one
// of them a named limit: the move is correct, and waits for room.
type waitError struct{ errs []error }

func (e waitError) Error() string { return errors.Join(e.errs...).Error() }

// Unwrap returns one error for each limit that refuses the move.
func (e waitError) Unwrap() []error { return e.errs }
