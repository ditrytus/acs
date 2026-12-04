package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ditrytus/acs/internal/harness"
	"github.com/ditrytus/acs/internal/promptkind"
)

// noCompactHarness is a second, fully inert [harness.Harness], registered
// so [TestCheckWarnsAboutAnUnsupportedCompactAt] and
// [TestCheckWarnsAboutAnUnsupportedQuestionsWindow] can each prove `acs
// check`'s own warning for a profile that sets a field on an agent type
// whose harness has no way to act on it: compact_at, or questions: window.
type noCompactHarness struct{}

func (noCompactHarness) Name() string                                     { return "no-compact-harness" }
func (noCompactHarness) Launch(harness.LaunchPlan) ([]harness.Arg, error) { return nil, nil }
func (noCompactHarness) Resume(harness.LaunchPlan, string) ([]harness.Arg, error) {
	return nil, nil
}
func (noCompactHarness) ValidateModel(string) error          { return nil }
func (noCompactHarness) PermissionModes() []string           { return []string{"auto"} }
func (noCompactHarness) DefaultPermissionMode() string       { return "auto" }
func (noCompactHarness) ValidatePermissionMode(string) error { return nil }
func (noCompactHarness) DetectSession(func(string) string) (string, bool) {
	return "", false
}
func (noCompactHarness) HookDir(harness.HookKind) (string, error)    { return "", nil }
func (noCompactHarness) HookScriptName() string                      { return "" }
func (noCompactHarness) DefaultHookDir() (string, error)             { return "", nil }
func (noCompactHarness) HookScript(harness.HookKind) ([]byte, error) { return nil, nil }
func (noCompactHarness) IsHookScript([]byte) bool                    { return false }
func (noCompactHarness) ParseHook(harness.HookKind, []byte) (harness.HookData, error) {
	return harness.HookData{}, nil
}
func (noCompactHarness) PromptSection(promptkind.Kind, bool) (string, error) { return "", nil }
func (noCompactHarness) HasQuestionTool() bool                               { return false }
func (noCompactHarness) FindProcess([]harness.Process) (int, bool)           { return 0, false }
func (noCompactHarness) IsSessionProcess(harness.Process, string) bool       { return false }
func (noCompactHarness) RefuseStop(stdin []byte, reason string) ([]byte, bool, error) {
	return nil, false, nil
}
func (noCompactHarness) CompactAtEnv(int) (string, string, bool) { return "", "", false }

func init() {
	harness.Register("no-compact-harness", noCompactHarness{})
}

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

// TestCheckWarnsAboutAnUnsupportedCompactAt proves the behaviour the profile
// reference documents: compact_at for an agent type whose harness cannot
// act on it is a warning, not a validation error — the profile still loads,
// but `acs check` names the agent type and its harness.
func TestCheckWarnsAboutAnUnsupportedCompactAt(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "profile.yaml")
	body := `
profile: no-compact-test
harness: no-compact-harness
agents:
  dev: {model: x, compact_at: 50}
task_types: {feature: w}
workflows:
  w:
    statuses:
      new:  {category: todo, owner: dev}
      done: {category: done, final: true}
    transitions:
      finish: {from: new, to: done, restrict: dev}
`
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}

	errOut, runErr := captureStderr(t, func() error {
		_, err := captureStdout(t, func() error { return runCheck("", []string{path}) })
		return err
	})
	if runErr != nil {
		t.Fatal(runErr)
	}
	want := `agents.dev: harness "no-compact-harness" has no compact_at control`
	if !strings.Contains(errOut, want) {
		t.Errorf("stderr = %q, want it to contain %q", errOut, want)
	}
}

// TestCheckWarnsAboutAnUnsupportedQuestionsWindow (ACS-95) proves the
// behaviour the profile reference documents: questions: window for an
// agent type whose harness has no in-window question tool to keep is a
// warning, not a validation error — the profile still loads, but `acs
// check` names the agent type and its harness.
func TestCheckWarnsAboutAnUnsupportedQuestionsWindow(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "profile.yaml")
	body := `
profile: no-question-tool-test
harness: no-compact-harness
agents:
  dev: {model: x, questions: window}
task_types: {feature: w}
workflows:
  w:
    statuses:
      new:  {category: todo, owner: dev}
      done: {category: done, final: true}
    transitions:
      finish: {from: new, to: done, restrict: dev}
`
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}

	errOut, runErr := captureStderr(t, func() error {
		_, err := captureStdout(t, func() error { return runCheck("", []string{path}) })
		return err
	})
	if runErr != nil {
		t.Fatal(runErr)
	}
	want := `agents.dev: harness "no-compact-harness" has no question tool to keep`
	if !strings.Contains(errOut, want) {
		t.Errorf("stderr = %q, want it to contain %q", errOut, want)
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

func (noCompactHarness) RefuseToolCall(string) ([]byte, error) {
	return nil, harness.ErrToolRefusalNotSupported
}
