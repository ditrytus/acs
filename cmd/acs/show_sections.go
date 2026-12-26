package main

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/ditrytus/acs/internal/board"
)

// showSections names the sections of `acs show`, in the order it prints
// them by default. sessions and links sit right after header, not where
// the task's own prose lists the names, because that is where the fields
// already print in today's text output: a task's default view must stay
// byte-identical to it.
var showSections = []string{"header", "sessions", "links", "labels", "body", "notes", "transitions", "history"}

// isKnownSection reports whether name is one of [showSections].
func isKnownSection(name string) bool {
	return slices.Contains(showSections, name)
}

// unknownSectionError is the error for a section name that [showSections]
// does not know, naming the known ones.
func unknownSectionError(name string) error {
	return fmt.Errorf("unknown section %q; known sections: %s", name, strings.Join(showSections, ", "))
}

// resolveSections parses raw, a --sections flag value or a user config
// default, against base, the default list in effect before it.
//
// Empty raw keeps base. A plain list ("header,transitions,body") replaces
// base with exactly that list, in that order. A list where every name
// starts with "-" ("-history,-notes") removes those names from base,
// keeping its order. Mixing the two styles in one raw value, or naming a
// section [isKnownSection] does not know, is an error that lists the known
// names.
func resolveSections(raw string, base []string) ([]string, error) {
	if raw == "" {
		return base, nil
	}
	parts := splitList(raw)
	removing := len(parts) > 0 && strings.HasPrefix(parts[0], "-")
	if !removing {
		out := make([]string, 0, len(parts))
		for _, name := range parts {
			if strings.HasPrefix(name, "-") {
				return nil, fmt.Errorf("--sections mixes a plain name with a removal (%q); use one style", name)
			}
			if !isKnownSection(name) {
				return nil, unknownSectionError(name)
			}
			out = append(out, name)
		}
		return out, nil
	}
	remove := map[string]bool{}
	for _, name := range parts {
		if !strings.HasPrefix(name, "-") {
			return nil, fmt.Errorf("--sections mixes a removal with a plain name (%q); use one style", name)
		}
		name = strings.TrimPrefix(name, "-")
		if !isKnownSection(name) {
			return nil, unknownSectionError(name)
		}
		remove[name] = true
	}
	out := make([]string, 0, len(base))
	for _, s := range base {
		if !remove[s] {
			out = append(out, s)
		}
	}
	return out, nil
}

// sectionFields maps each show section to the [board.TaskView] field keys
// it selects, for `acs show -o yaml|json --sections`.
var sectionFields = map[string][]string{
	"header":      {"id", "title", "type", "workflow", "status", "category", "priority", "owner", "since", "workdir", "branch", "branch_from", "blocked_by", "blocks", "waits_for", "stacked_on", "stacked_on_branch", "stacked_on_status", "stacked_by", "after", "awaited_by", "undelivered"},
	"body":        {"body"},
	"notes":       {"last_note"},
	"links":       {"links"},
	"labels":      {"labels"},
	"sessions":    {"sessions"},
	"transitions": {"transitions"},
	"history":     {"history"},
}

// filterView keeps only the fields of the given sections in v, for
// `acs show -o yaml|json --sections`. It marshals v the normal way, then
// keeps only the keys [sectionFields] allows, so a field is never exposed
// by accident.
func filterView(v board.TaskView, sections []string) (map[string]any, error) {
	raw, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	var full map[string]any
	if err := json.Unmarshal(raw, &full); err != nil {
		return nil, err
	}
	allow := map[string]bool{}
	for _, s := range sections {
		for _, k := range sectionFields[s] {
			allow[k] = true
		}
	}
	out := map[string]any{}
	for k, val := range full {
		if allow[k] {
			out[k] = val
		}
	}
	return out, nil
}
