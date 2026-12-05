package main

import (
	"fmt"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// repoRoot returns the module root, found by walking up from this test
// file's own directory until go.mod appears.
func repoRoot(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller could not find this file")
	}
	dir := filepath.Dir(file)
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("go.mod not found above " + file)
		}
		dir = parent
	}
}

// registrationImport matches the one import that registers the default
// harness, and that is allowed to name it outside its own package.
var registrationImport = regexp.MustCompile(`^\s*_\s+"[^"]*internal/harness/claudecode"\s*(//.*)?$`)

// TestNoFileOutsideClaudeCodeNamesTheHarness is the guard that keeps the
// harness abstraction honest: no Go file outside internal/harness/claudecode
// may name Claude Code, in code, comments or messages. A _test.go file may,
// because a test needs a registered harness; so may the one import that
// registers the default harness.
func TestNoFileOutsideClaudeCodeNamesTheHarness(t *testing.T) {
	root := repoRoot(t)
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if strings.Contains(rel, "internal/harness/claudecode/") {
			return nil
		}
		isTest := strings.HasSuffix(rel, "_test.go")

		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for i, line := range strings.Split(string(data), "\n") {
			if !strings.Contains(strings.ToLower(line), "claude") {
				continue
			}
			if isTest || registrationImport.MatchString(line) {
				continue
			}
			t.Errorf("%s:%d: names the harness outside internal/harness/claudecode: %s", rel, i+1, strings.TrimSpace(line))
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// githubAllowed matches the two strings that a Go file names for reasons
// that have nothing to do with GitHub as an outside trigger source: the
// module's own path, and the CloudEvents source prefix of [eventlog.Event]
// (both io.github.ditrytus.acs, the reverse-DNS name this project chose
// before it had any use for GitHub itself).
var githubAllowed = regexp.MustCompile(`github\.com/ditrytus/acs|io\.github\.ditrytus\.acs`)

// codeHostImport matches a line that holds one import of a module from
// github.com and nothing else: the host of a library says nothing about a
// trigger.
var codeHostImport = regexp.MustCompile(`^\s*(import\s+)?([\w.]+\s+)?"github\.com/[^"]*"\s*$`)

// importLines returns the numbers of the lines of src on which an import
// declaration names a path, so that the same text in a string literal does not
// count as an import.
func importLines(src []byte) (map[int]bool, error) {
	files := token.NewFileSet()
	file, err := parser.ParseFile(files, "", src, parser.ImportsOnly)
	if err != nil {
		return nil, err
	}
	lines := map[int]bool{}
	for _, spec := range file.Imports {
		lines[files.Position(spec.Path.Pos()).Line] = true
	}
	return lines, nil
}

// githubMentions returns "file:line: text" for each line of the Go files under
// root that names GitHub and is not allowed to. It skips _test.go files and
// testdata directories.
func githubMentions(root string) ([]string, error) {
	var mentions []string
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == "testdata" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)

		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		imports, err := importLines(data)
		if err != nil {
			return fmt.Errorf("%s: %w", rel, err)
		}
		for i, line := range strings.Split(string(data), "\n") {
			lower := strings.ToLower(line)
			if !strings.Contains(lower, "github") {
				continue
			}
			if githubAllowed.MatchString(line) || imports[i+1] && codeHostImport.MatchString(line) {
				continue
			}
			trimmed := strings.TrimSpace(line)
			if strings.HasPrefix(trimmed, "//") && strings.Contains(lower, "example") {
				continue
			}
			mentions = append(mentions, fmt.Sprintf("%s:%d: %s", rel, i+1, trimmed))
		}
		return nil
	})
	return mentions, err
}

// TestEngineNamesNoGitHub is the guard for the design behind triggers: the
// engine knows nothing about GitHub, or any other trigger source. A trigger is a
// probe that the profile names; GitHub support is two example scripts beside the
// example profile, not Go code. No line of a .go file may name GitHub, except in
// a _test.go file, in a testdata directory, in an import of a github.com
// library, or in a comment that points at the example scripts.
// NAMING_GUARD_ROOT names a folder that the guard reads in place of the module,
// so that the end-to-end suite can show it files of its own. Its name does not
// start with ACS_, because the package's TestMain unsets those.
func TestEngineNamesNoGitHub(t *testing.T) {
	root := os.Getenv("NAMING_GUARD_ROOT")
	if root == "" {
		root = repoRoot(t)
	}
	mentions, err := githubMentions(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, mention := range mentions {
		t.Errorf("names GitHub outside a test file, testdata, an import, or a comment pointing at the example: %s", mention)
	}
}

// TestGitHubGuardAcceptsOnlyImportsOfACodeHost shows that [githubMentions]
// accepts an import declaration of a github.com module, and refuses the same path
// in a string, a raw string, a comment, and an import line with a comment.
func TestGitHubGuardAcceptsOnlyImportsOfACodeHost(t *testing.T) {
	const source = `package engine

import "github.com/some/library"

import (
	alias "github.com/some/other"
	_ "github.com/some/blank"
	"github.com/some/commented" // a GitHub library
)

// The tables of GitHub.
var host = "github.com/some/library"

var githubHost = ` + "`" + `
	"github.com/some/library"
` + "`" + `
`
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "engine.go"), []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}

	mentions, err := githubMentions(root)
	if err != nil {
		t.Fatal(err)
	}

	want := []string{
		`engine.go:8: "github.com/some/commented" // a GitHub library`,
		`engine.go:11: // The tables of GitHub.`,
		`engine.go:12: var host = "github.com/some/library"`,
		"engine.go:14: var githubHost = `",
		`engine.go:15: "github.com/some/library"`,
	}
	if !slices.Equal(mentions, want) {
		t.Errorf("mentions:\n%s\nwant:\n%s", strings.Join(mentions, "\n"), strings.Join(want, "\n"))
	}
}

// cmuxAllowedFiles are the non-test .go files allowed to name cmux, each
// relative to the module root: [board.CmuxBackend] itself, and the small
// set of generic backend-selection files that pick among backends by name
// ("cmux", "terminal", [board.NoneBackendName]) without knowing what any of
// them actually does. A backend's name is not the backend-specific
// knowledge this guard keeps out of the rest of the engine; the workspace
// group procedure cmux alone runs is.
var cmuxAllowedFiles = map[string]bool{
	"e2e/support/fake-cmux/main.go":    true,
	"internal/board/spawn_cmux.go":     true,
	"internal/board/spawn.go":          true,
	"internal/board/spawn_none.go":     true,
	"internal/board/spawn_terminal.go": true,
	"internal/board/project.go":        true,
	"internal/board/action.go":         true,
}

// TestNoFileOutsideTheBackendFilesNamesCmux is the guard behind ACS-78: the
// cmux backend's own workspace-group procedure (looking a group up,
// creating one from an anchor, adding sibling sessions to it) stays inside
// [board.CmuxBackend], never leaking into the generic spawn machinery the
// same way [TestNoFileOutsideClaudeCodeNamesTheHarness] keeps Claude Code
// out of the generic harness machinery. A _test.go file may always name
// cmux, because a test needs a fake cmux runner, or fixtures that name a
// real backend.
func TestNoFileOutsideTheBackendFilesNamesCmux(t *testing.T) {
	root := repoRoot(t)
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if strings.HasSuffix(rel, "_test.go") || cmuxAllowedFiles[rel] {
			return nil
		}

		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for i, line := range strings.Split(string(data), "\n") {
			if strings.Contains(strings.ToLower(line), "cmux") {
				t.Errorf("%s:%d: names cmux outside the backend selection files: %s", rel, i+1, strings.TrimSpace(line))
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
