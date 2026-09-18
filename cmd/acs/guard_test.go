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
