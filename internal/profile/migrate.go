package profile

import (
	"fmt"
	"os"
	"strconv"

	"gopkg.in/yaml.v3"
)

// A MigrateResult is what [Migrate] changed in a profile file.
type MigrateResult struct {
	// Workflows is the number of workflows whose transitions: it rewrote
	// from the deprecated list form into the current map form.
	Workflows int

	// Transitions is the number of transitions it named.
	Transitions int

	// LostComments names, sorted by workflow, the workflows where a
	// comment attached to one transition of the list could not be kept: a
	// comment above the transitions: line itself is kept either way.
	LostComments []string

	// Data is the rewritten file. Migrate does not write it; the caller
	// decides where it goes.
	Data []byte
}

// Migrate rewrites the profile file at path, turning every workflow's
// deprecated transitions: list into the current map form: each transition
// gets the name [Transitions] would generate for it, and, if it fires On a
// trigger, an order: field that holds its list position, so a profile that
// relied on "the first one listed wins" keeps moving a task the same way.
// A workflow whose transitions: is already the map form is untouched.
//
// Migrate keeps a comment that sits above a workflow's transitions: line.
// A comment that sits above, beside or below one transition of the list
// cannot be kept, because the current form has no place by the name that
// corresponds to the old position: [MigrateResult.LostComments] names the
// workflows where this happened, so the caller can warn about it.
//
// Migrate validates the file first: it refuses a profile that does not
// load, the same as [Load] does, so a mistake is not rewritten alongside
// the form.
func Migrate(path string) (MigrateResult, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return MigrateResult{}, err
	}
	if _, err := parse(data, path, false, nil); err != nil {
		return MigrateResult{}, err
	}

	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return MigrateResult{}, err
	}
	root := mappingValue(&doc, "")
	workflows := mappingValue(root, "workflows")

	var res MigrateResult
	if workflows != nil {
		for i := 0; i+1 < len(workflows.Content); i += 2 {
			name := workflows.Content[i].Value
			wfNode := workflows.Content[i+1]
			transNode := mappingValue(wfNode, "transitions")
			if transNode == nil || transNode.Kind != yaml.SequenceNode {
				continue // already the map form, or the workflow has none
			}
			n, lost, err := migrateTransitionsNode(transNode)
			if err != nil {
				return MigrateResult{}, fmt.Errorf("workflows.%s: %w", name, err)
			}
			res.Workflows++
			res.Transitions += n
			if lost {
				res.LostComments = append(res.LostComments, name)
			}
		}
	}
	if res.Workflows == 0 {
		return res, nil
	}

	out, err := yaml.Marshal(&doc)
	if err != nil {
		return MigrateResult{}, err
	}
	res.Data = out
	return res, nil
}

// migrateTransitionsNode turns the deprecated list form at n into the
// current map form, in place: n keeps its Kind and Tag as a plain
// [yaml.MappingNode], but its Content becomes name/transition pairs.
// n's own HeadComment, LineComment and FootComment, attached to the
// transitions: line itself, are left untouched; lost reports whether a
// comment attached to one of its items had to be dropped instead.
func migrateTransitionsNode(n *yaml.Node) (count int, lost bool, err error) {
	items := n.Content
	used := map[string]bool{}
	taken := func(name string) bool { return used[name] }

	entries := make([]*yaml.Node, 0, 2*len(items))
	for i, item := range items {
		var t Transition
		if err := strictDecode(item, &t); err != nil {
			return 0, false, err
		}
		if item.HeadComment != "" || item.LineComment != "" || item.FootComment != "" {
			lost = true
		}
		item.HeadComment, item.LineComment, item.FootComment = "", "", ""

		name := uniqueTransitionName(taken, generatedTransitionName(t))
		used[name] = true

		if t.On != "" && !hasMapKey(item, "order") {
			appendIntEntry(item, "order", i+1)
		}

		entries = append(entries, &yaml.Node{Kind: yaml.ScalarNode, Value: name}, item)
	}

	n.Kind = yaml.MappingNode
	n.Tag = "!!map"
	n.Content = entries
	n.Style = 0
	return len(items), lost, nil
}

// hasMapKey reports whether the flow mapping node n already has key among
// its entries.
func hasMapKey(n *yaml.Node, key string) bool {
	for i := 0; i+1 < len(n.Content); i += 2 {
		if n.Content[i].Value == key {
			return true
		}
	}
	return false
}

// appendIntEntry appends a key: value entry, value an integer, to the flow
// mapping node n.
func appendIntEntry(n *yaml.Node, key string, value int) {
	n.Content = append(n.Content,
		&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key},
		&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!int", Value: strconv.Itoa(value)},
	)
}
