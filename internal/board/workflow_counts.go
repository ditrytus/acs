package board

import "github.com/ditrytus/acs/internal/profile"

// A WorkflowCounts is one workflow's own live counts, which the dashboard's
// API gives: Active, the workflow's own tasks whose current
// status category is [profile.CategoryActive]; NeedsYou, its own "Needs
// you" items. A label filter never changes either count: they belong to
// the workflow, not to a view of it.
type WorkflowCounts struct {
	Active   int
	NeedsYou int
}

// WorkflowCounts returns state s's own live counts, by workflow name:
// [WorkflowCounts.Active] tallies each task whose current
// status category is [profile.CategoryActive]; [WorkflowCounts.NeedsYou]
// tallies the task-bound entries of [Project.NeedsYouView] — Waiting,
// Silent, Needs, Failed, Questions and Assumptions — by the workflow of the task each one
// names. [NeedsYouView.Unwatched] names an agent type, not a task, so it
// never enters either count. A workflow with neither is absent from the
// map; the dashboard reads a missing entry as zero.
//
// The error is the error of [State.Events].
func (p *Project) WorkflowCounts(s *State) (map[string]WorkflowCounts, error) {
	counts := map[string]WorkflowCounts{}

	for _, id := range s.Order {
		t := s.Tasks[id]
		if p.Status(t).Category == profile.CategoryActive {
			c := counts[t.Workflow]
			c.Active++
			counts[t.Workflow] = c
		}
	}

	addNeedsYou := func(id string) {
		t := s.Tasks[id]
		if t == nil {
			return
		}
		c := counts[t.Workflow]
		c.NeedsYou++
		counts[t.Workflow] = c
	}
	v := p.NeedsYouView(s)
	for _, w := range v.Waiting {
		addNeedsYou(w.ID)
	}
	for _, sv := range v.Silent {
		addNeedsYou(sv.ID)
	}
	for _, n := range v.Needs {
		addNeedsYou(n.ID)
	}
	for _, f := range v.Failed {
		addNeedsYou(f.ID)
	}
	for _, q := range v.Questions {
		addNeedsYou(q.ID)
	}
	for _, a := range v.Assumptions {
		addNeedsYou(a.ID)
	}

	return counts, nil
}
