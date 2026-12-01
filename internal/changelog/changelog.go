// Package changelog holds the rule of the changelog of this repository.
//
// A new entry is a file of its own in the folder changelog/ of the docs.
// The file CHANGELOG.md holds older entries, each under a "## " heading.
package changelog

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var (
	taskHeading = regexp.MustCompile(`(?m)^# [A-Z]+-\d+: \S`)
	adoptLine   = regexp.MustCompile(`(?m)^Adopt:`)
	oldEntry    = regexp.MustCompile(`(?m)^## .*$`)
)

// Check reads the changelog in the folder docs and returns one line for each
// file or entry that breaks the rule.
//
// Each file of changelog/ has one heading "# TASK: title" and one line that
// starts with "Adopt:". The README and hidden files are not entries.
// Each entry of CHANGELOG.md has a line that starts with "Adopt:".
func Check(docs string) ([]string, error) {
	broken, err := checkOldFile(filepath.Join(docs, "CHANGELOG.md"))
	if err != nil {
		return nil, err
	}
	files, err := os.ReadDir(filepath.Join(docs, "changelog"))
	if err != nil {
		return nil, err
	}
	for _, f := range files {
		name := f.Name()
		if name == "README.md" || strings.HasPrefix(name, ".") {
			continue
		}
		text, err := os.ReadFile(filepath.Join(docs, "changelog", name))
		if err != nil {
			return nil, err
		}
		if n := len(taskHeading.FindAll(text, -1)); n != 1 {
			broken = append(broken, fmt.Sprintf("docs/changelog/%s: %d headings \"# TASK: title\", want 1", name, n))
		}
		if n := len(adoptLine.FindAll(text, -1)); n != 1 {
			broken = append(broken, fmt.Sprintf("docs/changelog/%s: %d lines that start with \"Adopt:\", want 1", name, n))
		}
	}
	return broken, nil
}

func checkOldFile(path string) ([]string, error) {
	text, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var broken []string
	headings := oldEntry.FindAllIndex(text, -1)
	for i, h := range headings {
		end := len(text)
		if i+1 < len(headings) {
			end = headings[i+1][0]
		}
		if !adoptLine.Match(text[h[1]:end]) {
			broken = append(broken, fmt.Sprintf("docs/CHANGELOG.md: %q has no line that starts with \"Adopt:\"", text[h[0]:h[1]]))
		}
	}
	return broken, nil
}
