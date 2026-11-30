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
// It is the count that [Project.wipLimit] checks against the limit of the
// type: a task that waits in an interrupt is not counted.
func (p *Project) AgentCounts(s *State) map[string]int {
	counts := map[string]int{}
	for _, name := range p.Profile.AgentNames() {
		if n := len(workLimit{has: p.ownedBy(name)}.holding(s)); n > 0 {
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
// that waits in an interrupt is not one of them.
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
}

// workLimits returns each limit of the profile: the agent limits first, then
// the named limits, each group by name.
func (p *Project) workLimits() []workLimit {
	var out []workLimit
	for _, name := range slices.Sorted(maps.Keys(p.Profile.Agents)) {
		limit := p.Profile.Agents[name].Limit
		if limit == nil {
			continue
		}
		out = append(out, workLimit{name: name, agent: true, max: *limit, has: p.ownedBy(name)})
	}
	for _, name := range slices.Sorted(maps.Keys(p.Profile.Limits)) {
		l := p.Profile.Limits[name]
		out = append(out, workLimit{name: name, max: int(l.Max), has: l.Has})
	}
	return out
}

// counts reports whether task t takes a slot of l. A task that waits in an
// interrupt takes none, because no agent works on it. Its return into the
// status that it asked from is an entry.
func (l workLimit) counts(t *Task) bool {
	return t.ReturnTo == "" && l.has(t.Workflow, t.Status)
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

// wipLimit refuses a move of task t into status to of its workflow when the
// move enters a limit that already holds its maximum of tasks. The error
// names each such limit. The limits apply to the actors coordinator, system
// and the agent types; a human's move always skips them, so
// [Project.checkTransition] does not call wipLimit for a human actor.
func (p *Project) wipLimit(s *State, t *Task, to string) error {
	return errors.Join(refusals(s, p.full(s, t, to))...)
}

// refusals returns the refusal of each of the full limits.
func refusals(s *State, full []workLimit) []error {
	var errs []error
	for _, l := range full {
		errs = append(errs, l.refusal(l.holding(s)))
	}
	return errs
}

// leavesLimit reports whether a move of a task in workflow from status from
// to status to leaves the set of a limit, which frees a slot.
func (p *Project) leavesLimit(workflow, from, to string) bool {
	return slices.ContainsFunc(p.workLimits(), func(l workLimit) bool {
		return l.has(workflow, from) && !l.has(workflow, to)
	})
}

// A waitError is the refusal of a move that only limits refuse, at least one
// of them a named limit: the move is correct, and waits for room.
type waitError struct{ errs []error }

func (e waitError) Error() string { return errors.Join(e.errs...).Error() }

// Unwrap returns one error for each limit that refuses the move.
func (e waitError) Unwrap() []error { return e.errs }

// returned is state s as it is once task id is back from its interrupt, so
// that the next return of the same command counts it.
func returned(s *State, id string) *State {
	t := *s.Tasks[id]
	t.Status, t.ReturnTo = t.ReturnTo, ""
	next := *s
	next.Tasks = maps.Clone(s.Tasks)
	next.Tasks[id] = &t
	return &next
}

// returnsWhen says when the deferred return of t runs. It names the full
// limits that refuse the return. When none is full, it names each limit that
// the return enters. A return that enters no limit, because the profile
// changed after the deferral, runs at the next poll.
func (p *Project) returnsWhen(s *State, t *Task) string {
	limits := p.full(s, t, t.ReturnTo)
	if len(limits) == 0 {
		limits = p.entered(t, t.ReturnTo)
	}
	if len(limits) == 0 {
		return "at the next acs poll"
	}
	frees := make([]string, len(limits))
	for i, l := range limits {
		if l.agent {
			frees[i] = "a " + l.name + " slot frees"
		} else {
			frees[i] = "the limit " + l.name + " frees"
		}
	}
	return "when " + strings.Join(frees, " and ")
}
