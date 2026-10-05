package board

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// whereKind is how a --where key's field compares against a value.
type whereKind int

const (
	whereScalar whereKind = iota // one string: id, title, type, workflow, status, category, owner
	whereList                    // several strings, any of which can match: blocked_by, blocks, has_link, waits_for
	whereBool                    // open_blockers
)

// whereFieldKinds maps each key that `acs list --where` accepts to how it
// compares against a value. WhereKeys lists the same keys, in the order an
// "unknown key" error names them.
var whereFieldKinds = map[string]whereKind{
	"id": whereScalar, "title": whereScalar, "type": whereScalar,
	"workflow": whereScalar, "status": whereScalar, "category": whereScalar, "owner": whereScalar,
	"priority": whereScalar, "stacked_on": whereScalar,
	"after": whereList, "awaited_by": whereList, "blocked_by": whereList, "blocks": whereList, "has_link": whereList, "waits_for": whereList,
	"open_blockers": whereBool,
}

// WhereKeys are the keys of `acs list --where KEY=VALUE`, in the order an
// "unknown key" error lists them.
var WhereKeys = []string{
	"id", "title", "type", "workflow", "status", "category", "owner", "priority", "stacked_on",
	"after", "awaited_by", "blocked_by", "blocks", "has_link", "waits_for", "open_blockers",
}

// A WhereFilter is one --where clause: KEY=VALUE, KEY!=VALUE or KEY~TEXT
// (contains). Values holds one or more values from a comma-separated VALUE;
// [WhereFilter.Match] matches a task if any of them does (OR). Several
// filters combine with AND: see [MatchesAllWhere].
type WhereFilter struct {
	Key    string
	Op     string // "=", "!=" or "~"
	Values []string
}

// ParseWhere parses one --where clause: the key is everything before the
// first "!=", "~" or "=" (in that priority, so "!=" is not read as a bare
// "="). An unknown key, or "~" on a key that does not support it, is
// refused; the error names [WhereKeys].
func ParseWhere(raw string) (WhereFilter, error) {
	key, op, value, ok := splitWhere(raw)
	if !ok {
		return WhereFilter{}, fmt.Errorf("invalid --where %q: want KEY=VALUE, KEY!=VALUE or KEY~TEXT", raw)
	}
	kind, known := whereFieldKinds[key]
	if !known {
		return WhereFilter{}, fmt.Errorf("unknown key %q for --where; known keys: %s", key, strings.Join(WhereKeys, ", "))
	}
	if kind == whereBool && op == "~" {
		return WhereFilter{}, fmt.Errorf("%s does not support ~ (contains): give true or false with = or !=", key)
	}
	return WhereFilter{Key: key, Op: op, Values: splitWhereValues(value)}, nil
}

// splitWhere splits raw at the first "!=", "~" or "=", left to right, so
// that a value that itself contains one of the other operators (title~a=b)
// still splits on the operator that appears first.
func splitWhere(raw string) (key, op, value string, ok bool) {
	for i := 0; i < len(raw); i++ {
		switch {
		case raw[i] == '!' && i+1 < len(raw) && raw[i+1] == '=':
			return raw[:i], "!=", raw[i+2:], true
		case raw[i] == '~':
			return raw[:i], "~", raw[i+1:], true
		case raw[i] == '=':
			return raw[:i], "=", raw[i+1:], true
		}
	}
	return "", "", "", false
}

// splitWhereValues splits a --where clause's value on commas (OR), trimming
// space and dropping empty parts.
func splitWhereValues(s string) []string {
	var out []string
	for part := range strings.SplitSeq(s, ",") {
		if part = strings.TrimSpace(part); part != "" {
			out = append(out, part)
		}
	}
	return out
}

// Match reports whether v satisfies f.
func (f WhereFilter) Match(v TaskView) (bool, error) {
	switch whereFieldKinds[f.Key] {
	case whereBool:
		return f.matchBool(v)
	case whereList:
		return f.matchAny(listField(f.Key, v)), nil
	default:
		return f.matchAny([]string{scalarField(f.Key, v)}), nil
	}
}

// matchAny reports whether any of got compares equal (or contains, for "~")
// to any of f.Values, negated when f.Op is "!=": KEY!=VALUE matches a list
// field when none of its elements equal VALUE, the same as it would for one
// scalar value.
func (f WhereFilter) matchAny(got []string) bool {
	compare := func(g, want string) bool { return g == want }
	if f.Op == "~" {
		compare = func(g, want string) bool { return strings.Contains(g, want) }
	}
	match := false
	for _, g := range got {
		for _, want := range f.Values {
			if compare(g, want) {
				match = true
				break
			}
		}
		if match {
			break
		}
	}
	if f.Op == "!=" {
		return !match
	}
	return match
}

// matchBool matches open_blockers=true|false, negated the same way as
// matchAny for "!=". Any other value is an error naming the key.
func (f WhereFilter) matchBool(v TaskView) (bool, error) {
	got := hasOpenBlocker(v)
	match := false
	for _, want := range f.Values {
		b, err := strconv.ParseBool(want)
		if err != nil {
			return false, fmt.Errorf("open_blockers: invalid value %q; want true or false", want)
		}
		if got == b {
			match = true
			break
		}
	}
	if f.Op == "!=" {
		return !match, nil
	}
	return match, nil
}

func scalarField(key string, v TaskView) string {
	switch key {
	case "id":
		return v.ID
	case "title":
		return v.Title
	case "type":
		return v.Type
	case "workflow":
		return v.Workflow
	case "status":
		return v.Status
	case "category":
		return v.Category
	case "owner":
		return v.Owner
	case "priority":
		return PriorityLabel(v.Priority)
	case "stacked_on":
		return v.StackedOn
	}
	return ""
}

// listField returns v's value for one of the whereList keys. has_link
// returns the kinds of v's links, from acs link.
func listField(key string, v TaskView) []string {
	switch key {
	case "after":
		return v.After
	case "awaited_by":
		return v.AwaitedBy
	case "blocked_by":
		return v.BlockedBy
	case "blocks":
		return v.Blocks
	case "waits_for":
		return v.WaitsFor
	case "has_link":
		kinds := make([]string, 0, len(v.Links))
		for k := range v.Links {
			kinds = append(kinds, k)
		}
		return kinds
	}
	return nil
}

// hasOpenBlocker reports whether v has a blocker, from BlockedBy, that is
// not done yet: an element of BlockedBy that WaitsFor also names. WaitsFor
// ([Project.openBlockers]) is exactly that subset of BlockedBy plus, when
// set, the task an `ask --blocked-by` interrupt names, so the intersection
// recovers the not-done subset without consulting the project or the state
// again.
func hasOpenBlocker(v TaskView) bool {
	for _, b := range v.BlockedBy {
		if slices.Contains(v.WaitsFor, b) {
			return true
		}
	}
	return false
}

// MatchesAllWhere reports whether v satisfies every filter (AND).
func MatchesAllWhere(filters []WhereFilter, v TaskView) (bool, error) {
	for _, f := range filters {
		ok, err := f.Match(v)
		if err != nil {
			return false, err
		}
		if !ok {
			return false, nil
		}
	}
	return true, nil
}

// A LabelFilter is one `acs list --label` clause: NAME=VALUE matches a task
// whose label NAME is exactly VALUE; NAME alone matches a task that carries
// NAME with any value.
type LabelFilter struct {
	Name  string
	Value string
	Any   bool // true if the clause named no value: NAME alone
}

// ParseLabelFilter parses one --label clause: NAME=VALUE or NAME. name must
// match [labelNamePattern].
func ParseLabelFilter(raw string) (LabelFilter, error) {
	name, value, hasValue := strings.Cut(raw, "=")
	if !labelNamePattern.MatchString(name) {
		return LabelFilter{}, fmt.Errorf("label name %q must be a lower-case word matching %s", name, labelNamePattern)
	}
	if !hasValue {
		return LabelFilter{Name: name, Any: true}, nil
	}
	return LabelFilter{Name: name, Value: value}, nil
}

// Match reports whether v carries f's label: any value if f.Any, else
// exactly f.Value.
func (f LabelFilter) Match(v TaskView) bool {
	got, ok := v.Labels[f.Name]
	if !ok {
		return false
	}
	return f.Any || got == f.Value
}

// MatchesAllLabels reports whether v carries every label of filters (AND).
func MatchesAllLabels(filters []LabelFilter, v TaskView) bool {
	for _, f := range filters {
		if !f.Match(v) {
			return false
		}
	}
	return true
}
