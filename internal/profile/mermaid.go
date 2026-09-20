package profile

import (
	"fmt"
	"strings"
)

// Mermaid returns the workflow as a Mermaid state diagram.
// Each edge shows who can do the transition, and its validators.
func (w *Workflow) Mermaid() string {
	var b strings.Builder
	b.WriteString("stateDiagram-v2\n")
	fmt.Fprintf(&b, "    [*] --> %s\n", mermaidID(w.Initial))
	for _, name := range w.Order {
		s := w.Statuses[name]
		label := name + " (" + s.Category
		if s.Owner != "" {
			label += ", " + s.Owner
		}
		label += ")"
		fmt.Fprintf(&b, "    %s : %s\n", mermaidID(name), label)
		if s.Final {
			fmt.Fprintf(&b, "    %s --> [*]\n", mermaidID(name))
		}
	}
	for _, t := range w.AllTransitions() {
		var parts []string
		if len(t.Restrict) > 0 {
			parts = append(parts, strings.Join(t.Restrict, "|"))
		}
		if t.On != "" {
			parts = append(parts, "on "+t.On)
		}
		for _, v := range t.Validate {
			parts = append(parts, "["+v.Kind()+"]")
		}
		label := t.Name
		if len(parts) > 0 {
			label += ": " + strings.Join(parts, " ")
		}
		fmt.Fprintf(&b, "    %s --> %s : %s\n", mermaidID(t.From), mermaidID(t.To), label)
	}
	return b.String()
}

// mermaidID makes a status name safe to use as a Mermaid state ID.
func mermaidID(name string) string {
	return strings.ReplaceAll(name, "-", "_")
}
