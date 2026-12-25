package profile

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

// A chainLevel is one profile file of an extends chain: its own path, and
// its document as read from disk, before any merge.
type chainLevel struct {
	path string
	node *yaml.Node
}

// loadChain reads the extends: chain of the profile at path, whose already
// read content is data: dir is its directory (used to resolve its own
// extends:, and "." for a profile with no path of its own, from [Parse]).
// It climbs from child to parent, any depth, and returns the chain
// root-most ancestor first, the originally requested profile last. A
// parent that does not resolve, does not read, or does not parse is an
// error; so is a cycle. file, if not nil, counts as a file that is there.
func loadChain(data []byte, path string, file *Unwritten) ([]chainLevel, error) {
	root, err := unmarshalRoot(data)
	if err != nil {
		return nil, err
	}
	chain := []chainLevel{{path: path, node: root}}
	visited := map[string]bool{}
	if path != "" {
		if abs, err := filepath.Abs(path); err == nil {
			visited[abs] = true
		}
	}

	dir, node := profileDir(path), root
	for {
		name := stringValue(node, "extends")
		if name == "" {
			break
		}
		parentPath, err := resolveExtends(dir, name, file)
		if err != nil {
			return nil, fmt.Errorf("extends %q: %w", name, err)
		}
		abs, err := filepath.Abs(parentPath)
		if err != nil {
			return nil, err
		}
		if visited[abs] {
			return nil, fmt.Errorf("extends %q: cycle: %s", name, cycleTrail(chain, parentPath))
		}
		visited[abs] = true
		pdata, err := file.read(parentPath)
		if err != nil {
			return nil, fmt.Errorf("extends %q: %w", name, err)
		}
		proot, err := unmarshalRoot(pdata)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", parentPath, err)
		}
		chain = append(chain, chainLevel{path: parentPath, node: proot})
		dir, node = profileDir(parentPath), proot
	}

	for i, j := 0, len(chain)-1; i < j; i, j = i+1, j-1 {
		chain[i], chain[j] = chain[j], chain[i]
	}
	return chain, nil
}

// cycleTrail describes the chain of paths, oldest first, that led back to
// again, for a cycle error.
func cycleTrail(chain []chainLevel, again string) string {
	names := make([]string, 0, len(chain)+1)
	for _, l := range chain {
		names = append(names, orStdin(l.path))
	}
	names = append(names, again)
	return strings.Join(names, " -> ")
}

// orStdin names a path with no file of its own (from [Parse]) for an error
// message.
func orStdin(path string) string {
	if path == "" {
		return "(no file)"
	}
	return path
}

// profileDir returns the directory that a profile at path resolves its own
// extends: and other paths against: [builtinDir] for [rootChainPath], the
// built-in root's own synthetic path (see [Root]), the directory of path,
// or "." for a profile with no path of its own.
func profileDir(path string) string {
	switch path {
	case rootChainPath:
		return builtinDir
	case "":
		return "."
	default:
		return filepath.Dir(path)
	}
}

// unmarshalRoot parses data as a YAML document and returns its root
// mapping node, its null scalars normalized (see [normalizeNulls]).
func unmarshalRoot(data []byte) (*yaml.Node, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return nil, err
	}
	normalizeNulls(&doc)
	return mappingValue(&doc, ""), nil
}

// expandAliases replaces each alias under n with a copy of what it names, in
// place, so that a later level that removes or changes the entry with the
// anchor leaves no alias without it. It is for the built-in root only: an
// anchor that holds itself would not end.
func expandAliases(n *yaml.Node) {
	for i, c := range n.Content {
		if c.Kind == yaml.AliasNode {
			c = cloneNode(c.Alias)
			c.Anchor = ""
			n.Content[i] = c
		}
		expandAliases(c)
	}
}

// normalizeNulls sets the literal value "null" on every null scalar in the
// tree rooted at n, in place. [yaml.Node.Decode]'s resolver accepts "", "~"
// and "null" alike as null on the way in, but [yaml.Marshal] does not
// reliably re-emit an empty Value as one on the way out (it can become the
// empty string "" instead, which round-trips as a value, not as absence).
// mergeNode's chain of documents goes through at least one such
// marshal-then-decode round trip, so every null must already read back as
// one after it.
func normalizeNulls(n *yaml.Node) {
	if n == nil {
		return
	}
	if n.Kind == yaml.ScalarNode && n.Tag == "!!null" {
		n.Value = "null"
		n.Style = 0
	}
	for _, c := range n.Content {
		normalizeNulls(c)
	}
}

// stringValue returns the scalar string value of key in the mapping node
// n, or "" if n has no such key, or the key's value is null.
func stringValue(n *yaml.Node, key string) string {
	v := mappingValue(n, key)
	if v == nil || v.Kind != yaml.ScalarNode || v.Tag == "!!null" {
		return ""
	}
	return v.Value
}

// findProfileByName looks for name inside base: a directory
// base/name/profile.yaml, or a single file base/name.yaml. It returns the
// path and true if either exists, the directory form first.
func findProfileByName(base, name string, file *Unwritten) (string, bool) {
	dirForm := filepath.Join(base, name, "profile.yaml")
	if _, err := os.Stat(dirForm); err == nil || file.is(dirForm) {
		return dirForm, true
	}
	fileForm := filepath.Join(base, name+".yaml")
	if _, err := os.Stat(fileForm); err == nil || file.is(fileForm) {
		return fileForm, true
	}
	return "", false
}

// profileSearchBases returns the places a bare name in extends: is looked
// for, in order: dir itself (the project root, or the directory of the
// extending profile), the user's own library at
// ~/.config/acs/profiles, then each directory the environment variable
// ACS_PROFILE_PATH lists, separated the way the platform separates a PATH.
func profileSearchBases(dir string) ([]string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	bases := []string{dir, filepath.Join(home, ".config", "acs", "profiles")}
	if v := os.Getenv("ACS_PROFILE_PATH"); v != "" {
		bases = append(bases, filepath.SplitList(v)...)
	}
	return bases, nil
}

// resolveExtends returns the path that an extends: field naming name
// resolves to, for a profile whose own file's directory is dir. A name
// that contains a slash, or ends in ".yaml", is a path and resolves the
// same way [Resolve] resolves one, against dir. Any other name is a
// library name, searched with [profileSearchBases]; the first place that
// has it, in the form [findProfileByName] accepts, wins.
func resolveExtends(dir, name string, file *Unwritten) (string, error) {
	if strings.Contains(name, "/") || strings.HasSuffix(name, ".yaml") {
		return Resolve(dir, name)
	}
	bases, err := profileSearchBases(dir)
	if err != nil {
		return "", err
	}
	tried := make([]string, 0, len(bases))
	for _, base := range bases {
		if path, ok := findProfileByName(base, name, file); ok {
			return path, nil
		}
		tried = append(tried, filepath.Join(base, name))
	}
	return "", fmt.Errorf("profile %q not found (looked in: %s)", name, strings.Join(tried, ", "))
}

// isNullNode reports whether n is YAML's null: an explicit ~, the bare
// word null, or an empty scalar.
func isNullNode(n *yaml.Node) bool {
	return n != nil && n.Kind == yaml.ScalarNode && n.Tag == "!!null"
}

// mergeNode merges child over parent, following the one merge rule: a map
// merges by key; a scalar or a list is replaced whole; null removes an
// entry. The rule applies at every depth, from the top of the document
// down to one field of one agent type: nothing here knows what a status
// or a transition is.
//
// mergeNode returns nil to mean "remove this entry" (child is null). If
// parent is nil, or either side is not a mapping, the result is child,
// unchanged: a scalar or a list is always replaced whole, and a profile
// with no parent merges against nothing.
func mergeNode(parent, child *yaml.Node) *yaml.Node {
	if isNullNode(child) {
		return nil
	}
	if parent == nil || parent.Kind != yaml.MappingNode || child == nil || child.Kind != yaml.MappingNode {
		return child
	}

	childKey := map[string]*yaml.Node{}
	childVal := map[string]*yaml.Node{}
	childOrder := make([]string, 0, len(child.Content)/2)
	for i := 0; i+1 < len(child.Content); i += 2 {
		k := child.Content[i].Value
		childKey[k], childVal[k] = child.Content[i], child.Content[i+1]
		childOrder = append(childOrder, k)
	}

	result := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map", Style: parent.Style}
	seen := map[string]bool{}
	for i := 0; i+1 < len(parent.Content); i += 2 {
		keyNode, valNode := parent.Content[i], parent.Content[i+1]
		k := keyNode.Value
		seen[k] = true
		if cv, ok := childVal[k]; ok {
			if merged := mergeNode(valNode, cv); merged != nil {
				result.Content = append(result.Content, keyNode, merged)
			}
			continue
		}
		result.Content = append(result.Content, keyNode, valNode)
	}
	for _, k := range childOrder {
		if seen[k] || isNullNode(childVal[k]) {
			continue
		}
		result.Content = append(result.Content, childKey[k], childVal[k])
	}
	return result
}

// documentSections lists the profile's top-level maps whose entries
// [recordOrigin] and [annotateOrigin] track one by one: a top-level entry,
// in the vocabulary of `acs profile show --origin`.
var documentSections = []string{"agents", "resources", "task_types", "triggers", "actions", "settings", "limits", "forbidden_commands", "items", "legacy"}

// topLevelScalars lists the profile's top-level scalar fields that
// [recordOrigin] and [annotateOrigin] track as one entry each. "project",
// like "tracker", is a small nested block rather than a true scalar, but
// gets the same whole-block tracking: nothing inside it needs its own
// origin.
var topLevelScalars = []string{"profile", "description", "harness", "tracker", "project"}

// mergeChain merges every level of chain, root-most ancestor first, and
// returns the merged document together with the origin of each entry it
// tracks: the path, among chain, of the level whose own content last set
// it. See [recordOrigin] for exactly which entries.
func mergeChain(chain []chainLevel) (*yaml.Node, map[string]string) {
	var merged *yaml.Node
	origin := map[string]string{}
	for _, level := range chain {
		merged = mergeNode(merged, level.node)
		recordOrigin(origin, level.node, level.path)
	}
	return merged, origin
}

// recordOrigin updates origin for the entries that node — one level's own,
// raw content, not the merged result — itself declares: a top-level
// scalar, one agent type, one resource type, one task type, one trigger,
// one declared action, the former names of one workflow, one status of one
// workflow, the shortcuts of one status, or one transition of one workflow.
// path becomes their origin; an entry set to null is removed from origin
// instead, since the merge removes it too.
func recordOrigin(origin map[string]string, node *yaml.Node, path string) {
	if node == nil || node.Kind != yaml.MappingNode {
		return
	}
	set := func(key string, v *yaml.Node) {
		if isNullNode(v) {
			delete(origin, key)
			return
		}
		origin[key] = path
	}
	for _, key := range topLevelScalars {
		if v := mappingValue(node, key); v != nil {
			set(key, v)
		}
	}
	for _, section := range documentSections {
		sec := mappingValue(node, section)
		if sec == nil || sec.Kind != yaml.MappingNode {
			continue
		}
		for i := 0; i+1 < len(sec.Content); i += 2 {
			set(section+"."+sec.Content[i].Value, sec.Content[i+1])
		}
	}
	workflows := mappingValue(node, "workflows")
	if workflows == nil || workflows.Kind != yaml.MappingNode {
		return
	}
	for i := 0; i+1 < len(workflows.Content); i += 2 {
		wname, wval := workflows.Content[i].Value, workflows.Content[i+1]
		if wval.Kind != yaml.MappingNode {
			continue
		}
		if was := mappingValue(wval, "was"); was != nil {
			set("workflows."+wname+".was", was)
		}
		if statuses := mappingValue(wval, "statuses"); statuses != nil && statuses.Kind == yaml.MappingNode {
			for j := 0; j+1 < len(statuses.Content); j += 2 {
				key := "workflows." + wname + ".statuses." + statuses.Content[j].Value
				set(key, statuses.Content[j+1])
				if isNullNode(statuses.Content[j+1]) {
					delete(origin, key+".shortcuts")
				}
				if v := mappingValue(statuses.Content[j+1], "shortcuts"); v != nil {
					set(key+".shortcuts", v)
				}
			}
		}
		if transitions := mappingValue(wval, "transitions"); transitions != nil && transitions.Kind == yaml.MappingNode {
			for j := 0; j+1 < len(transitions.Content); j += 2 {
				set("workflows."+wname+".transitions."+transitions.Content[j].Value, transitions.Content[j+1])
			}
		}
	}
}

// cloneNode returns a deep copy of n, so that [annotateOrigin] can mark up
// a copy of a profile's merged document without changing the original.
func cloneNode(n *yaml.Node) *yaml.Node {
	if n == nil {
		return nil
	}
	c := *n
	if n.Content != nil {
		c.Content = make([]*yaml.Node, len(n.Content))
		for i, ch := range n.Content {
			c.Content[i] = cloneNode(ch)
		}
	}
	return &c
}

// annotateOrigin sets a trailing comment naming its origin on each entry of
// node that origin tracks — see [recordOrigin] for which — and returns
// node. It mutates node in place; callers that must keep the original use
// [cloneNode] first. The comment of an entry whose value is a block goes after
// its key: the encoder writes a comment of such a value after the block.
func annotateOrigin(node *yaml.Node, origin map[string]string) *yaml.Node {
	mark := func(key string, keyNode, valNode *yaml.Node) {
		src, ok := origin[key]
		if !ok {
			return
		}
		at := valNode
		if isBlock(valNode) {
			at = keyNode
		}
		at.LineComment = "from " + orStdin(src)
	}
	for _, key := range topLevelScalars {
		if k, v := mappingEntry(node, key); v != nil {
			mark(key, k, v)
		}
	}
	for _, section := range documentSections {
		sec := mappingValue(node, section)
		if sec == nil || sec.Kind != yaml.MappingNode {
			continue
		}
		for i := 0; i+1 < len(sec.Content); i += 2 {
			mark(section+"."+sec.Content[i].Value, sec.Content[i], sec.Content[i+1])
		}
	}
	workflows := mappingValue(node, "workflows")
	if workflows == nil || workflows.Kind != yaml.MappingNode {
		return node
	}
	for i := 0; i+1 < len(workflows.Content); i += 2 {
		wname, wval := workflows.Content[i].Value, workflows.Content[i+1]
		if wval.Kind != yaml.MappingNode {
			continue
		}
		if k, was := mappingEntry(wval, "was"); was != nil {
			mark("workflows."+wname+".was", k, was)
		}
		if statuses := mappingValue(wval, "statuses"); statuses != nil && statuses.Kind == yaml.MappingNode {
			for j := 0; j+1 < len(statuses.Content); j += 2 {
				key := "workflows." + wname + ".statuses." + statuses.Content[j].Value
				status := statuses.Content[j+1]
				if k, v := mappingEntry(status, "shortcuts"); v != nil {
					// A comment inside a flow mapping would cut the line.
					status.Style &^= yaml.FlowStyle
					mark(key+".shortcuts", k, v)
				}
				mark(key, statuses.Content[j], status)
			}
		}
		if transitions := mappingValue(wval, "transitions"); transitions != nil && transitions.Kind == yaml.MappingNode {
			for j := 0; j+1 < len(transitions.Content); j += 2 {
				mark("workflows."+wname+".transitions."+transitions.Content[j].Value, transitions.Content[j], transitions.Content[j+1])
			}
		}
	}
	return node
}

// isBlock reports whether the encoder writes n as a block mapping or a block
// sequence.
func isBlock(n *yaml.Node) bool {
	collection := n.Kind == yaml.MappingNode || n.Kind == yaml.SequenceNode
	return collection && n.Style&yaml.FlowStyle == 0 && len(n.Content) > 0
}

// mappingEntry returns the key node and the value node of key in the mapping
// n, or two nils.
func mappingEntry(n *yaml.Node, key string) (k, v *yaml.Node) {
	if n == nil || n.Kind != yaml.MappingNode {
		return nil, nil
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		if n.Content[i].Value == key {
			return n.Content[i], n.Content[i+1]
		}
	}
	return nil, nil
}

// resolveInDir returns ref as a path relative to dir. An absolute ref is
// returned unchanged.
func resolveInDir(dir, ref string) string {
	if filepath.IsAbs(ref) {
		return ref
	}
	return filepath.Join(dir, ref)
}

// read returns the content of the file at path, or the content of u when path
// names u and u is not on disk. u can be nil.
func (u *Unwritten) read(path string) ([]byte, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) && u.is(path) {
		return u.Data, nil
	}
	return data, err
}

// is reports whether path names u, also with another spelling of its
// directory, such as one through a symlink. u can be nil.
func (u *Unwritten) is(path string) bool {
	if u == nil || filepath.Base(path) != filepath.Base(u.Path) {
		return false
	}
	dir, want := filepath.Dir(path), filepath.Dir(u.Path)
	if dir == want {
		return true
	}
	a, errA := os.Stat(dir)
	b, errB := os.Stat(want)
	return errA == nil && errB == nil && os.SameFile(a, b)
}
