package changelog_test

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/ditrytus/acs/internal/changelog"
)

func TestChangelogOfThisRepository(t *testing.T) {
	broken, err := changelog.Check(filepath.Join("..", "..", "docs"))
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range broken {
		t.Error(line)
	}
}

func TestChangelogCheck(t *testing.T) {
	const (
		heading = "# T-1: a change\n\n"
		adopt   = "Adopt: nothing.\n"
		entry   = "docs/changelog/2026-12-01-T-1.md"
	)
	file := func(text string) map[string]string {
		return map[string]string{"changelog/2026-12-01-T-1.md": text}
	}
	for _, tc := range []struct {
		name  string
		files map[string]string
		want  []string
	}{
		{"a good entry file", file(heading + "Added: a change.\n\n" + adopt), nil},
		{"the README and a hidden file are no entries", map[string]string{
			"changelog/README.md": "# The changelog\n",
			"changelog/.DS_Store": "x",
		}, nil},
		{"no Adopt line", file(heading + "The word Adopt: inside a line.\n"),
			[]string{entry + `: 0 lines "Adopt: TEXT", want 1`}},
		{"an empty Adopt line", file(heading + "Adopt:\n"),
			[]string{entry + `: 0 lines "Adopt: TEXT", want 1`}},
		{"two Adopt lines", file(heading + adopt + adopt),
			[]string{entry + `: 2 lines "Adopt: TEXT", want 1`}},
		{"a heading with no task", file("# a change\n\n" + adopt),
			[]string{entry + `: 0 headings "# TASK: title", want 1`}},
		{"two entries in one file", file(heading + adopt + "\n# T-2: another\n"),
			[]string{entry + `: 2 headings "# TASK: title", want 1`}},
		{"an old entry with no Adopt line", map[string]string{
			"CHANGELOG.md": "# Changelog\n\n## T-1: a change\n\n## T-2: another\n\n" + adopt,
		}, []string{`docs/CHANGELOG.md: "## T-1: a change" has no line "Adopt: TEXT"`}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			docs := t.TempDir()
			if err := os.Mkdir(filepath.Join(docs, "changelog"), 0o755); err != nil {
				t.Fatal(err)
			}
			write := func(name, text string) {
				if err := os.WriteFile(filepath.Join(docs, name), []byte(text), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			write("CHANGELOG.md", "# Changelog\n")
			for name, text := range tc.files {
				write(name, text)
			}
			got, err := changelog.Check(docs)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(got, tc.want) {
				t.Errorf("Check() = %q, want %q", got, tc.want)
			}
		})
	}
}
