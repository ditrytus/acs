package main

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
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
// before it had any use for GitHub itself). The import path of the file
// event library is allowed too: its host says nothing about a trigger.
var githubAllowed = regexp.MustCompile(`github\.com/ditrytus/acs|github\.com/fsnotify/fsnotify|io\.github\.ditrytus\.acs`)

// TestEngineNamesNoGitHub is the guard for the design behind triggers
// (personal wiki, acs/decisions/d13-triggers-are-probes.md): the engine
// knows nothing about GitHub, or any other trigger source. A trigger is a
// probe that the profile names; GitHub support is two example scripts
// beside the example profile, not Go code. No .go file outside a _test.go
// file, a testdata directory, or a comment that points at the example
// scripts may name GitHub.
func TestEngineNamesNoGitHub(t *testing.T) {
	root := repoRoot(t)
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
		for i, line := range strings.Split(string(data), "\n") {
			lower := strings.ToLower(line)
			if !strings.Contains(lower, "github") {
				continue
			}
			if githubAllowed.MatchString(line) {
				continue
			}
			trimmed := strings.TrimSpace(line)
			if strings.HasPrefix(trimmed, "//") && strings.Contains(lower, "example") {
				continue
			}
			t.Errorf("%s:%d: names GitHub outside a test file, testdata, or a comment pointing at the example: %s", rel, i+1, trimmed)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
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
