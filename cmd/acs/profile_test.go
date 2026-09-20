package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// captureStderr runs fn with os.Stderr redirected, and returns what it wrote.
func captureStderr(t *testing.T, fn func() error) (string, error) {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	orig := os.Stderr
	os.Stderr = w
	runErr := fn()
	w.Close()
	os.Stderr = orig
	var buf bytes.Buffer
	if _, err := io.Copy(&buf, r); err != nil {
		t.Fatal(err)
	}
	r.Close()
	return buf.String(), runErr
}

// legacyProfileFixture copies the profile package's snapshot of the old,
// deprecated list-form personal profile (with its trigger probes) into a
// temporary directory, and returns the copy's path.
func legacyProfileFixture(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	src := filepath.Join("..", "..", "internal", "profile", "testdata", "legacy-personal")
	data, err := os.ReadFile(filepath.Join(src, "profile.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "profile.yaml")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "triggers"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"github-pr-merged.sh", "github-review-submitted.sh"} {
		data, err := os.ReadFile(filepath.Join(src, "triggers", name))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "triggers", name), data, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return path
}

func TestCheckWarnsAboutADeprecatedTransitionsList(t *testing.T) {
	path := legacyProfileFixture(t)
	errOut, err := captureStderr(t, func() error {
		_, runErr := captureStdout(t, func() error { return runCheck("", []string{path}) })
		return runErr
	})
	if err != nil {
		t.Fatal(err)
	}
	want := "workflow delivery uses the deprecated transitions list; run `acs profile migrate " + path + "`"
	if !strings.Contains(errOut, want) {
		t.Errorf("stderr = %q, want it to contain %q", errOut, want)
	}
}

func TestCheckPrintsNoWarningForTheMapForm(t *testing.T) {
	abs, err := filepath.Abs("../../examples/personal/profile.yaml")
	if err != nil {
		t.Fatal(err)
	}
	errOut, runErr := captureStderr(t, func() error {
		_, err := captureStdout(t, func() error { return runCheck("", []string{abs}) })
		return err
	})
	if runErr != nil {
		t.Fatal(runErr)
	}
	if errOut != "" {
		t.Errorf("stderr = %q, want no warning: examples/personal/profile.yaml is already the map form", errOut)
	}
}

func TestProfileMigrateRewritesTheFileAndCheckStopsWarning(t *testing.T) {
	path := legacyProfileFixture(t)

	out, err := captureStdout(t, func() error { return runProfile("", []string{"migrate", path}) })
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "named 8 transition(s) across 1 workflow(s)") {
		t.Errorf("output = %q, want it to name 8 transitions across 1 workflow", out)
	}

	errOut, err := captureStderr(t, func() error {
		_, err := captureStdout(t, func() error { return runCheck("", []string{path}) })
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if errOut != "" {
		t.Errorf("stderr = %q, want no warning after migrating", errOut)
	}
}

func TestProfileMigrateOnAnAlreadyMigratedFileChangesNothing(t *testing.T) {
	abs, err := filepath.Abs("../../examples/personal/profile.yaml")
	if err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(abs)
	if err != nil {
		t.Fatal(err)
	}
	out, err := captureStdout(t, func() error { return runProfile("", []string{"migrate", abs}) })
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "nothing to migrate") {
		t.Errorf("output = %q, want it to say there is nothing to migrate", out)
	}
	after, err := os.ReadFile(abs)
	if err != nil {
		t.Fatal(err)
	}
	if string(before) != string(after) {
		t.Error("acs profile migrate must not touch a file that is already the map form")
	}
}

func TestProfileUnknownSubCommand(t *testing.T) {
	if err := runProfile("", []string{"bogus"}); err == nil || !strings.Contains(err.Error(), "not a known sub-command") {
		t.Errorf("err = %v, want it to name the unknown sub-command", err)
	}
}
