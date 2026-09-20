package dashboard

import (
	"maps"

	"github.com/ditrytus/acs/internal/profile"
)

// layoutWorkflow computes the picture's own layered graph of w: layers, the
// statuses on the path (todo, active and done categories), left to right,
// each layer top to bottom in the profile's own declared order; and shelf,
// the frozen, non-interrupt statuses that sit below the path instead
// (D23, ACS-73). An interrupt status is neither: a task there is drawn in
// the status it returns to (see [taskListItem.Column]).
//
// A layer is one more than the longest chain of forward transitions from
// the workflow's initial status. A transition whose target's layer is not
// strictly greater than its source's layer is a back edge — a send-back —
// and does not decide layers; the client draws it as a return arrow by
// comparing the layer of its own From and To against this result.
func layoutWorkflow(w *profile.Workflow) (layers [][]string, shelf []string) {
	path := map[string]bool{}
	for _, name := range w.Order {
		st := w.Statuses[name]
		switch {
		case st.Interrupt != "":
			continue
		case st.Category == profile.CategoryFrozen:
			shelf = append(shelf, name)
		default:
			path[name] = true
		}
	}

	dag := forwardDAG(w, path)
	layer := longestPathLayers(w.Order, path, dag)

	max := 0
	for _, l := range layer {
		if l > max {
			max = l
		}
	}
	layers = make([][]string, max+1)
	for _, name := range w.Order {
		if path[name] {
			layers[layer[name]] = append(layers[layer[name]], name)
		}
	}
	return layers, shelf
}

// dfs color, for [forwardDAG]'s cycle detection.
const (
	white = iota
	gray
	black
)

// forwardDAG returns the subgraph of w's transitions between two statuses of
// path, with every back edge (one that closes a cycle) removed: a depth-first
// search from each unvisited path status in order, classifying an edge to a
// status still on the current search's stack (gray) as a back edge, and
// every other edge between path statuses as safe to keep. The result may
// still hold more than one edge into a status; [longestPathLayers] takes the
// longest of them.
func forwardDAG(w *profile.Workflow, path map[string]bool) map[string][]string {
	adj := map[string][]string{}
	for _, tr := range w.AllTransitions() {
		if path[tr.From] && path[tr.To] && tr.From != tr.To {
			adj[tr.From] = append(adj[tr.From], tr.To)
		}
	}

	dag := map[string][]string{}
	color := map[string]int{}
	var visit func(n string)
	visit = func(n string) {
		color[n] = gray
		for _, m := range adj[n] {
			switch color[m] {
			case white:
				dag[n] = append(dag[n], m)
				visit(m)
			case black:
				dag[n] = append(dag[n], m)
			case gray:
				// a back edge: excluded, so it never decides a layer.
			}
		}
		color[n] = black
	}
	for _, name := range w.Order {
		if path[name] && color[name] == white {
			visit(name)
		}
	}
	return dag
}

// longestPathLayers assigns each status of path the length, in edges, of the
// longest chain that dag gives it from a status with no incoming edge, via
// Kahn's algorithm over dag: a status with no incoming edge starts at layer
// 0, and every status one more than the greatest layer of a status that
// reaches it directly. order gives the deterministic iteration order that
// seeds equal-layer ties.
func longestPathLayers(order []string, path map[string]bool, dag map[string][]string) map[string]int {
	indegree := map[string]int{}
	for name := range path {
		indegree[name] = 0
	}
	for _, tos := range dag {
		for _, to := range tos {
			indegree[to]++
		}
	}

	layer := map[string]int{}
	var queue []string
	for _, name := range order {
		if path[name] && indegree[name] == 0 {
			layer[name] = 0
			queue = append(queue, name)
		}
	}
	remaining := map[string]int{}
	maps.Copy(remaining, indegree)
	for len(queue) > 0 {
		n := queue[0]
		queue = queue[1:]
		for _, m := range dag[n] {
			if layer[n]+1 > layer[m] {
				layer[m] = layer[n] + 1
			}
			remaining[m]--
			if remaining[m] == 0 {
				queue = append(queue, m)
			}
		}
	}
	return layer
}
