package dashboard

import (
	"github.com/ditrytus/acs/internal/board"
	"github.com/ditrytus/acs/internal/profile"
)

// noteMandatoryTransitions returns the set of w's own transition names for
// which the page does not send the move until the human types a note: a
// send-back ([board.IsBackward], the same rule the board's own "Needs you"
// hint already suggests `--note "..."` for — skipped for a move that
// resumes out of a freeze, since a frozen status's place in the profile's
// declared order says nothing about the flow), a move that freezes the
// task (its target status is a frozen, non-interrupt one — a park or a
// block), and a drop (its target is a done status that more than one other
// status can reach — the workflow's own shared "abandoned" sink, as
// opposed to the one status the main path finishes into). Every other
// transition's note stays optional. It is keyed by name, since a
// workflow's transition names are unique.
func noteMandatoryTransitions(w *profile.Workflow) map[string]bool {
	sinks := sharedDoneSinks(w)
	out := map[string]bool{}
	for _, tr := range w.AllTransitions() {
		from, to := w.Statuses[tr.From], w.Statuses[tr.To]
		resuming := from.Category == profile.CategoryFrozen && from.Interrupt == ""
		switch {
		case !resuming && board.IsBackward(w, tr.From, tr.To):
			out[tr.Name] = true
		case to.Category == profile.CategoryFrozen && to.Interrupt == "":
			out[tr.Name] = true
		case to.Category == profile.CategoryDone && sinks[tr.To]:
			out[tr.Name] = true
		}
	}
	return out
}

// sharedDoneSinks returns the done-category statuses of w that more than
// one other status has a transition into: a workflow's shared "abandoned"
// status, reachable from many places, as opposed to the one status that
// finishes the main path with no other way in.
func sharedDoneSinks(w *profile.Workflow) map[string]bool {
	sources := map[string]map[string]bool{}
	for _, tr := range w.AllTransitions() {
		if w.Statuses[tr.To].Category != profile.CategoryDone {
			continue
		}
		if sources[tr.To] == nil {
			sources[tr.To] = map[string]bool{}
		}
		sources[tr.To][tr.From] = true
	}
	out := map[string]bool{}
	for to, froms := range sources {
		if len(froms) > 1 {
			out[to] = true
		}
	}
	return out
}
