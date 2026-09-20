package board

import (
	"fmt"
	"strings"

	"github.com/ditrytus/acs/internal/profile"
)

// wipOwner returns the agent type that task t currently counts against for
// a [profile.Agent.Limit]: the owner of its current status, or, while it
// waits in an interrupt, the owner of the status it will return to. A
// waiting task keeps its slot, because [Project.AnswerTask] and the
// automatic return both skip [Project.wipLimit].
func (p *Project) wipOwner(t *Task) string {
	w := p.Profile.Workflows[t.Workflow]
	if t.ReturnTo != "" {
		return w.Statuses[t.ReturnTo].Owner
	}
	return w.Statuses[t.Status].Owner
}

// AgentCounts returns, for each agent type that owns at least one task in
// state s, how many tasks count against it right now: the same count
// [wipLimit] checks a move against, including a task that waits in an
// interrupt, which keeps the slot of the owner it will return to
// ([Project.wipOwner]). A task with no owner (a human status, or an
// interrupt with no [Project.wipOwner]) is not counted.
func (p *Project) AgentCounts(s *State) map[string]int {
	counts := map[string]int{}
	for _, id := range s.Order {
		if owner := p.wipOwner(s.Tasks[id]); owner != "" {
			counts[owner]++
		}
	}
	return counts
}

// wipLimit refuses a move of task t into status to when to.Owner already has
// as many tasks counting against it as its agent type's limit, across every
// workflow. A move that keeps the same owner is not an entry, and is never
// refused; neither is a move into a status with no owner or no limit. The
// limit applies to the actors coordinator, system and the agent types; a
// human's move always skips it, so [Project.checkTransition] does not call
// wipLimit for a human actor.
func (p *Project) wipLimit(s *State, t *Task, to profile.Status) error {
	if to.Owner == "" || to.Owner == p.wipOwner(t) {
		return nil
	}
	agent, ok := p.Profile.Agents[to.Owner]
	if !ok || agent.Limit == nil {
		return nil
	}
	var holding []string
	for _, id := range s.Order {
		if p.wipOwner(s.Tasks[id]) == to.Owner {
			holding = append(holding, id)
		}
	}
	if len(holding) < *agent.Limit {
		return nil
	}
	return fmt.Errorf("%s is at its limit (%d of %d): %s", to.Owner, len(holding), *agent.Limit, strings.Join(holding, ", "))
}
