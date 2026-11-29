package board

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
)

// wipOwner returns the agent type that task t currently counts against for
// a [profile.Agent.Limit]: the owner of its current status. A task that
// waits in an interrupt counts against nobody, because it is not work
// that an agent is doing. Its return into the status it asked from is an
// entry, and [Project.wipLimit] checks it, except for a human's answer.
func (p *Project) wipOwner(t *Task) string {
	if t.ReturnTo != "" {
		return ""
	}
	return p.Profile.Workflows[t.Workflow].Statuses[t.Status].Owner
}

// AgentCounts returns, for each agent type that owns at least one task in
// state s, how many tasks count against it right now: the same count
// [Project.wipLimit] checks a move against. A task with no owner (a human
// status, or a task that waits in an interrupt) is not counted
// ([Project.wipOwner]).
func (p *Project) AgentCounts(s *State) map[string]int {
	counts := map[string]int{}
	for _, id := range s.Order {
		if owner := p.wipOwner(s.Tasks[id]); owner != "" {
			counts[owner]++
		}
	}
	return counts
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
		out = append(out, workLimit{name: name, agent: true, max: *limit, has: func(workflow, status string) bool {
			w := p.Profile.Workflows[workflow]
			return w != nil && w.Statuses[status].Owner == name
		}})
	}
	for _, name := range slices.Sorted(maps.Keys(p.Profile.Limits)) {
		l := p.Profile.Limits[name]
		out = append(out, workLimit{name: name, max: l.Max, has: l.Has})
	}
	return out
}

// counts reports whether task t takes a slot of l. A task that waits in an
// interrupt takes none.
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
// to status to may free a slot: it leaves the status of an agent type, or the
// set of a named limit.
func (p *Project) leavesLimit(workflow, from, to string) bool {
	w := p.Profile.Workflows[workflow]
	if owner := w.Statuses[from].Owner; owner != "" && owner != w.Statuses[to].Owner {
		return true
	}
	for _, l := range p.Profile.Limits {
		if l.Has(workflow, from) && !l.Has(workflow, to) {
			return true
		}
	}
	return false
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

// returnsWhen says what the deferred return of t waits for: the full limits
// that refuse it, or, when none is full now, each limit that it enters.
func (p *Project) returnsWhen(s *State, t *Task) string {
	limits := p.full(s, t, t.ReturnTo)
	if len(limits) == 0 {
		limits = p.entered(t, t.ReturnTo)
	}
	var frees []string
	for _, l := range limits {
		if l.agent {
			frees = append(frees, "a "+l.name+" slot frees")
		} else {
			frees = append(frees, "the limit "+l.name+" frees")
		}
	}
	if len(frees) == 0 {
		owner := p.Profile.Workflows[t.Workflow].Statuses[t.ReturnTo].Owner
		return "a " + owner + " slot frees"
	}
	return strings.Join(frees, " and ")
}
