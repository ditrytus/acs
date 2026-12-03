package board

import (
	"os"
	"path/filepath"
	"testing"
)

// TestFindRootOrSession cannot run in parallel: it sets XDG_STATE_HOME and
// changes the working directory.
func TestFindRootOrSession(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	indexed, copyDir, plain := t.TempDir(), t.TempDir(), t.TempDir()
	for _, dir := range []string{indexed, copyDir} {
		if err := os.WriteFile(filepath.Join(dir, ConfigFile), []byte("name: x\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	harnessEnv := map[string]string{"CLAUDECODE": "1", "CLAUDE_CODE_SESSION_ID": sessionOf(t)}
	getenv := func(extra map[string]string) func(string) string {
		return func(k string) string {
			if v, ok := extra[k]; ok {
				return v
			}
			return harnessEnv[k]
		}
	}
	index := func(root string) {
		t.Helper()
		path, err := sessionIndexPath(sessionOf(t))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(root+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	index(indexed)

	t.Run("the index wins over a copy of acs.yaml in the current directory", func(t *testing.T) {
		t.Chdir(copyDir)
		root, fromIndex, err := FindRootOrSession("", getenv(nil))
		if err != nil || root != indexed || !fromIndex {
			t.Errorf("= %q, %v, %v; want %q from the index", root, fromIndex, err, indexed)
		}
	})
	t.Run("-C wins over the index", func(t *testing.T) {
		root, fromIndex, err := FindRootOrSession(copyDir, getenv(nil))
		if err != nil || root != copyDir || fromIndex {
			t.Errorf("= %q, %v, %v; want %q", root, fromIndex, err, copyDir)
		}
	})
	t.Run("ACS_BOARD wins over the index", func(t *testing.T) {
		root, fromIndex, err := FindRootOrSession("", getenv(map[string]string{"ACS_BOARD": copyDir}))
		if err != nil || root != copyDir || fromIndex {
			t.Errorf("= %q, %v, %v; want %q", root, fromIndex, err, copyDir)
		}
	})
	t.Run("no harness session reads no index", func(t *testing.T) {
		t.Chdir(copyDir)
		root, fromIndex, err := FindRootOrSession("", getenv(map[string]string{"CLAUDECODE": "", "CLAUDE_CODE_SESSION_ID": ""}))
		if err != nil || root != copyDir || fromIndex {
			t.Errorf("= %q, %v, %v; want %q", root, fromIndex, err, copyDir)
		}
	})
	for name, entry := range map[string]string{"a board that is gone": filepath.Join(plain, "gone"), "a relative path": "board", "a directory with no acs.yaml": plain} {
		t.Run("an entry for "+name+" is not used", func(t *testing.T) {
			index(entry)
			t.Chdir(copyDir)
			root, fromIndex, err := FindRootOrSession("", getenv(nil))
			if err != nil || root != copyDir || fromIndex {
				t.Errorf("= %q, %v, %v; want the walk's %q", root, fromIndex, err, copyDir)
			}
		})
	}
}
