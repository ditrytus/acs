package main

import (
	"fmt"
	"io"
	"slices"
	"sort"
	"strings"

	"github.com/ditrytus/acs/internal/board"
	"github.com/ditrytus/acs/internal/profile"
)

// mermaidNodeStyle is the classDef declaration for each status category, in
// the order [profile.Categories] gives.
var mermaidNodeStyle = map[string]string{
	profile.CategoryTodo:   "fill:#f3f4f6,stroke:#6b7280,color:#111827",
	profile.CategoryActive: "fill:#dbeafe,stroke:#2563eb,color:#111827",
	profile.CategoryFrozen: "fill:#ede9fe,stroke:#7c3aed,color:#111827",
	profile.CategoryDone:   "fill:#dcfce7,stroke:#16a34a,color:#111827",
}

// writeListMermaid writes views as a Mermaid flowchart of what blocks what:
// one node per task, coloured by status category, an edge from each blocker
// to the task it blocks, and a dotted edge from the task that a task-kind
// interrupt waits for. Without all, a task whose category is done is left
// out, unless it still blocks a task that is not done, so that no edge
// points at nothing. waitingOn gives the task-kind interrupt target of a
// task, by task ID, for the tasks that have one. Nodes and edges are sorted
// by ID, so the output is deterministic.
func writeListMermaid(w io.Writer, views []board.TaskView, waitingOn map[string]string, all bool) error {
	include := mermaidInclude(views, all)

	included := make([]board.TaskView, 0, len(views))
	for _, v := range views {
		if include[v.ID] {
			included = append(included, v)
		}
	}
	sort.Slice(included, func(i, j int) bool { return included[i].ID < included[j].ID })

	var b strings.Builder
	b.WriteString("flowchart LR\n")
	for _, v := range included {
		fmt.Fprintf(&b, "    %s[\"%s\"]:::%s\n", mermaidNodeID(v.ID), mermaidNodeLabel(v), v.Category)
	}

	present := map[string]bool{}
	for _, v := range included {
		present[v.Category] = true
	}
	for _, cat := range profile.Categories {
		if present[cat] {
			fmt.Fprintf(&b, "    classDef %s %s\n", cat, mermaidNodeStyle[cat])
		}
	}

	for _, e := range mermaidEdges(included, include, waitingOn) {
		arrow := "-->"
		if e.dotted {
			arrow = "-.->"
		}
		fmt.Fprintf(&b, "    %s %s %s\n", mermaidNodeID(e.from), arrow, mermaidNodeID(e.to))
	}

	_, err := io.WriteString(w, b.String())
	return err
}

// mermaidInclude returns the set of task IDs that the graph shows: every
// task in views, with all; otherwise every task whose category is not
// done, plus a done task that still blocks one of them.
func mermaidInclude(views []board.TaskView, all bool) map[string]bool {
	include := make(map[string]bool, len(views))
	if all {
		for _, v := range views {
			include[v.ID] = true
		}
		return include
	}
	open := make(map[string]bool, len(views))
	for _, v := range views {
		if v.Category != profile.CategoryDone {
			open[v.ID] = true
			include[v.ID] = true
		}
	}
	for _, v := range views {
		if include[v.ID] {
			continue
		}
		for _, other := range views {
			if open[other.ID] && slices.Contains(other.BlockedBy, v.ID) {
				include[v.ID] = true
				break
			}
		}
	}
	return include
}

// mermaidEdge is one edge of the graph: a solid edge from a blocker to the
// task it blocks, or a dotted edge from the task that a task-kind interrupt
// waits for.
type mermaidEdge struct {
	from, to string
	dotted   bool
}

// mermaidEdges returns the edges among included, sorted by the blocker's
// ID, then the blocked task's ID. An edge to, or from, a task that include
// leaves out is skipped, so that no edge points at nothing.
func mermaidEdges(included []board.TaskView, include map[string]bool, waitingOn map[string]string) []mermaidEdge {
	var edges []mermaidEdge
	for _, v := range included {
		for _, blocker := range v.BlockedBy {
			if include[blocker] {
				edges = append(edges, mermaidEdge{blocker, v.ID, false})
			}
		}
		if w := waitingOn[v.ID]; w != "" && include[w] {
			edges = append(edges, mermaidEdge{w, v.ID, true})
		}
	}
	sort.Slice(edges, func(i, j int) bool {
		if edges[i].from != edges[j].from {
			return edges[i].from < edges[j].from
		}
		if edges[i].to != edges[j].to {
			return edges[i].to < edges[j].to
		}
		return !edges[i].dotted && edges[j].dotted
	})
	return edges
}

// mermaidNodeID makes a task ID safe to use as a Mermaid flowchart node ID.
func mermaidNodeID(id string) string {
	return strings.ReplaceAll(id, "-", "_")
}

// mermaidNodeLabel is a task's node text: its ID, its title cut at 40
// characters, and its status, escaped for Mermaid.
func mermaidNodeLabel(v board.TaskView) string {
	label := fmt.Sprintf("%s: %s (%s)", v.ID, cutRunes(v.Title, 40), v.Status)
	return mermaidEscape(label)
}

// cutRunes returns s cut to at most n runes.
func cutRunes(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}

// mermaidEscape makes s safe inside a double-quoted Mermaid label, with the
// entity codes that Mermaid's own syntax reserves for a literal # and a
// literal ".
func mermaidEscape(s string) string {
	s = strings.ReplaceAll(s, "#", "#35;")
	s = strings.ReplaceAll(s, `"`, "#quot;")
	return s
}
