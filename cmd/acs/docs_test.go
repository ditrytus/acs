package main

import (
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/ditrytus/acs/internal/board"
	"github.com/ditrytus/acs/internal/profile"
)

// docsText concatenates every Markdown file under docs/ except the changelog
// (docs/CHANGELOG.md and docs/changelog/), so the coverage tests below can
// search it as one document. A name that only a changelog entry mentions is
// not in the manual. See [repoRoot] in
// guard_test.go for how the repository root is found.
func docsText(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(repoRoot(t), "docs")
	var sb strings.Builder
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		if d.IsDir() {
			if rel == "changelog" {
				return filepath.SkipDir
			}
			return nil
		}
		if filepath.Ext(path) != ".md" || rel == "CHANGELOG.md" {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		sb.Write(data)
		sb.WriteByte('\n')
		return nil
	})
	if err != nil {
		t.Fatalf("reading docs/: %v", err)
	}
	return sb.String()
}

// documentedCommands returns the commands that the manual must have: those of
// the table, and those of the root profile.
func documentedCommands(t *testing.T) []command {
	t.Helper()
	// The example profile names no command, so these are the root's.
	path := filepath.Join(repoRoot(t), "examples", "personal", "profile.yaml")
	prof, err := profile.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	out := slices.Clone(commands)
	short := prof.ShortCommands()
	if len(short) == 0 {
		t.Fatal("the root profile names no command")
	}
	for _, shared := range byName(short) {
		out = append(out, shortCommand(prof, shared))
	}
	return out
}

// TestDocsMentionEveryCommand fails if docs/ never mentions one of the
// command names cmd/acs's own command table declares: the manual must stay
// honest about every command the binary actually has.
func TestDocsMentionEveryCommand(t *testing.T) {
	text := docsText(t)
	for _, c := range documentedCommands(t) {
		t.Run(c.name, func(t *testing.T) {
			if !namesWord(text, "acs "+c.name) {
				t.Errorf("docs/ does not mention %q (looked for \"acs %s\")", c.name, c.name)
			}
		})
	}
}

// usageFlag matches a flag, long or short, in a usage line.
var usageFlag = regexp.MustCompile(`(?:^|[\s\[(|])(--?[A-Za-z][A-Za-z-]*)`)

// namesWord reports whether text holds name as a whole word: the character
// before and the character after must not be one that can be part of a
// flag or a command name, so "--body" is not found in "--body-file" and
// "acs hook" is not found in "acs hooks".
func namesWord(text, name string) bool {
	return regexp.MustCompile(`(^|[^A-Za-z0-9-])` + regexp.QuoteMeta(name) + `($|[^A-Za-z0-9-])`).MatchString(text)
}

func TestNamesWord(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		text, name string
		want       bool
	}{
		{"use --body-file", "--body", false},
		{"use --body or --body-file", "--body", true},
		{"use `-o` here", "-o", true},
		{"use --o here", "-o", false},
		{"run acs hooks", "acs hook", false},
		{"run acs hook.", "acs hook", true},
		{"acs checkpoint", "acs check", false},
	} {
		if got := namesWord(c.text, c.name); got != c.want {
			t.Errorf("namesWord(%q, %q) = %v, want %v", c.text, c.name, got, c.want)
		}
	}
}

// TestCommandReferenceNamesEveryFlag fails if the section of a command in
// docs/command-reference.md does not name each flag, long or short, of the usage line
// that the command table declares for it.
func TestCommandReferenceNamesEveryFlag(t *testing.T) {
	page, err := os.ReadFile(filepath.Join(repoRoot(t), "docs", "command-reference.md"))
	if err != nil {
		t.Fatal(err)
	}
	sections := map[string]string{}
	for _, part := range strings.Split("\n"+string(page), "\n## ")[1:] {
		heading, body, _ := strings.Cut(part, "\n")
		sections[strings.Trim(heading, "`")] = body
	}
	for _, c := range documentedCommands(t) {
		t.Run(c.name, func(t *testing.T) {
			section, ok := sections["acs "+c.name]
			if !ok {
				t.Fatalf("command-reference.md has no section \"acs %s\"", c.name)
			}
			for _, m := range usageFlag.FindAllStringSubmatch(c.args, -1) {
				flag := m[1]
				if !namesWord(section, flag) {
					t.Errorf("the section of \"acs %s\" does not name the flag %s", c.name, flag)
				}
			}
		})
	}
}

// yamlFieldNames walks t's fields, recursively, and returns the set of
// names its own and its nested exported struct fields declare with a
// yaml struct tag. It follows a pointer, slice, array or map field to its
// element type whether or not that field itself carries a tag, because a
// field such as [profile.Workflow.Transitions] names the map that holds
// [profile.Transition] with no tag of its own (it is populated by a custom
// UnmarshalYAML), yet every field of Transition is still part of the
// schema this test must hold the manual to. An unexported field, such as
// the bookkeeping profile carries for its extends chain, is skipped
// entirely: it is not part of a profile author's vocabulary.
func yamlFieldNames(t reflect.Type, seen map[reflect.Type]bool, names map[string]bool) {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if t.Kind() != reflect.Struct || seen[t] {
		return
	}
	seen[t] = true
	for f := range t.Fields() {
		if !f.IsExported() {
			continue
		}
		if tag, ok := f.Tag.Lookup("yaml"); ok {
			name, _, _ := strings.Cut(tag, ",")
			if name != "" && name != "-" {
				names[name] = true
			}
		}
		elem := f.Type
		for elem.Kind() == reflect.Pointer || elem.Kind() == reflect.Slice ||
			elem.Kind() == reflect.Array || elem.Kind() == reflect.Map {
			elem = elem.Elem()
		}
		if elem.Kind() == reflect.Struct {
			yamlFieldNames(elem, seen, names)
		}
	}
}

// TestDocsMentionEveryProfileField fails if docs/ never mentions one of the
// YAML field names of a profile (and everything a profile nests: agents,
// resources, triggers, workflows, statuses, transitions, validators), the
// project file acs.yaml, or the user config file: the profile reference
// chapter must stay honest about the schema the engine actually parses.
func TestDocsMentionEveryProfileField(t *testing.T) {
	text := docsText(t)
	names := map[string]bool{}
	seen := map[reflect.Type]bool{}
	yamlFieldNames(reflect.TypeFor[profile.Profile](), seen, names)
	yamlFieldNames(reflect.TypeFor[board.Config](), seen, names)
	yamlFieldNames(reflect.TypeFor[userConfig](), seen, names)

	sorted := make([]string, 0, len(names))
	for name := range names {
		sorted = append(sorted, name)
	}
	sort.Strings(sorted)

	for _, name := range sorted {
		t.Run(name, func(t *testing.T) {
			if !strings.Contains(text, name) {
				t.Errorf("docs/ does not mention the field %q", name)
			}
		})
	}
}

// headingSlug turns a Markdown heading's own text into the anchor a
// Markdown renderer would give it: lower case, letters and digits kept,
// space and hyphen turned into one hyphen, everything else (backticks,
// punctuation, apostrophes) dropped. This is the same rule GitHub's own
// renderer applies, which is what a relative link with a "#fragment" in
// this repository's docs/ is written against.
func headingSlug(heading string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(heading) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == ' ' || r == '-':
			b.WriteRune('-')
		}
	}
	return b.String()
}

var (
	headingPattern = regexp.MustCompile(`(?m)^#{1,6}\s+(.+?)\s*$`)
	linkPattern    = regexp.MustCompile(`\[[^\]\n]*\]\(([^)\n]+)\)`)
)

// docSlugs returns the set of anchors a Markdown renderer would give the
// headings of the file at path.
func docSlugs(t *testing.T, path string) map[string]bool {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading %s: %v", path, err)
	}
	slugs := map[string]bool{}
	for _, m := range headingPattern.FindAllStringSubmatch(string(data), -1) {
		slugs[headingSlug(m[1])] = true
	}
	return slugs
}

// TestDocsLinksResolve fails if a relative link in docs/ — to a different
// chapter, to a "#fragment" inside one, or both — does not resolve: the
// file does not exist, or the fragment names no heading of the target
// file's own. A link naming an external URL (http, https or mailto) is
// left alone: this test only holds the manual's own cross-links honest.
func TestDocsLinksResolve(t *testing.T) {
	dir := filepath.Join(repoRoot(t), "docs")
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || filepath.Ext(path) != ".md" {
			return err
		}
		data, rerr := os.ReadFile(path)
		if rerr != nil {
			return rerr
		}
		rel, _ := filepath.Rel(dir, path)
		for _, m := range linkPattern.FindAllStringSubmatch(string(data), -1) {
			target := m[1]
			t.Run(rel+" -> "+target, func(t *testing.T) {
				checkLink(t, path, target)
			})
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walking docs/: %v", err)
	}
}

// checkLink resolves one Markdown link target found in the file at path,
// relative to path's own directory, and fails t if it does not resolve.
func checkLink(t *testing.T, path, target string) {
	t.Helper()
	if strings.HasPrefix(target, "http://") || strings.HasPrefix(target, "https://") ||
		strings.HasPrefix(target, "mailto:") {
		return
	}
	file, fragment, _ := strings.Cut(target, "#")
	docPath := path
	if file != "" {
		docPath = filepath.Join(filepath.Dir(path), file)
		if _, err := os.Stat(docPath); err != nil {
			t.Errorf("%s: links to %q, which does not exist", path, target)
			return
		}
	}
	if fragment == "" {
		return
	}
	if !docSlugs(t, docPath)[fragment] {
		t.Errorf("%s: links to fragment %q of %s, which has no matching heading", path, fragment, docPath)
	}
}
