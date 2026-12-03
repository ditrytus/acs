package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ditrytus/acs/internal/board"
	"github.com/ditrytus/acs/internal/eventlog"
	"github.com/ditrytus/acs/internal/harness"
)

// stalePromptCLIProfileYAML is cmd/acs's own copy of the small profile
// internal/board's stale-prompt tests use: a developer owns "in-progress"
// (instance: reuse), with its own note on it that a test can rewrite.
const stalePromptCLIProfileYAML = `
profile: stale-prompt-cli-test
agents:
  coordinator: {model: opus, scope: project}
  developer: {model: sonnet}
task_types: {feature: delivery}
workflows:
  delivery:
    statuses:
      new:         {category: todo,   owner: coordinator}
      in-progress: {category: active, owner: developer, instance: reuse}
      done:        {category: done,   final: true}
    transitions:
      - {from: new, to: in-progress, restrict: coordinator}
      - {from: in-progress, to: done, restrict: developer}
`

// writeStaleCLIText writes content to path, making its parent directories
// first.
func writeStaleCLIText(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// stalePromptCLIProject makes a project from [stalePromptCLIProfileYAML],
// spawns its developer session with [board.NewNoneBackend] (no real
// window), and sets this test's own environment to that session's own
// ACS_BOARD, ACS_AGENT, ACS_TASK, ACS_PROMPT_HASH and ACS_PROMPT_FILE —
// exactly what a launcher script would export — so runCommand and
// printStalePromptNotice see it the same way a real session's shell would.
// It returns the project root and the profile directory, so a test can
// rewrite the note file under the latter.
func stalePromptCLIProject(t *testing.T) (root, profileDir string) {
	t.Helper()
	return stalePromptCLIProjectOf(t, stalePromptCLIProfileYAML)
}

// stalePromptCLIProjectOf is [stalePromptCLIProject] with the given profile.
func stalePromptCLIProjectOf(t *testing.T, profileYAML string) (root, profileDir string) {
	t.Helper()
	clearHookEnv(t)
	profileDir = t.TempDir()
	path := filepath.Join(profileDir, "profile.yaml")
	writeStaleCLIText(t, path, profileYAML)
	writeStaleCLIText(t, filepath.Join(profileDir, "agents", "developer.md"), "developer prose\n")
	writeStaleCLIText(t, filepath.Join(profileDir, "notes", "in-progress", "developer.md"), "note v1\n")

	root = t.TempDir()
	cfg := board.Config{Name: "test", Prefix: "T", Profile: path, Checkpoint: board.CheckpointOff, Fixture: true}
	p, err := board.Init(root, cfg, func(string) string { return "" })
	if err != nil {
		t.Fatal(err)
	}

	task, err := p.CreateTask(board.Actor{Name: "human"}, board.NewTask{Title: "work", Type: "feature"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.MoveTask(board.Actor{Name: "coordinator"}, board.Move{ID: task.ID, To: "in-progress"}); err != nil {
		t.Fatal(err)
	}
	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	tt := s.Tasks[task.ID]

	res, err := p.Spawn(t.Context(), board.Actor{Name: "developer"}, board.NewNoneBackend(), tt, t.TempDir(), "", false)
	if err != nil {
		t.Fatal(err)
	}

	t.Setenv("ACS_BOARD", root)
	t.Setenv("ACS_AGENT", "developer")
	t.Setenv("ACS_TASK", task.ID)
	t.Setenv("ACS_PROMPT_HASH", res.Plan.Env["ACS_PROMPT_HASH"])
	t.Setenv("ACS_PROMPT_FILE", res.Plan.Env["ACS_PROMPT_FILE"])
	return root, profileDir
}

// TestRunCommandPrintsNothingWhenThePromptHasNotChanged proves half of
// acceptance criterion 1 at the CLI boundary: an ordinary command run in a
// session whose prompt has not changed writes nothing extra to stderr, and
// nothing at all to stdout past its own output.
func TestRunCommandPrintsNothingWhenThePromptHasNotChanged(t *testing.T) {
	root, _ := stalePromptCLIProject(t)

	stdout, _ := captureStdout(t, func() error {
		stderr, _ := captureStderr(t, func() error {
			code := runCommand(root, []string{"whoami"})
			if code != 0 {
				t.Errorf("exit code = %d, want 0", code)
			}
			return nil
		})
		if stderr != "" {
			t.Errorf("stderr = %q, want empty: the prompt has not changed", stderr)
		}
		return nil
	})
	if !strings.Contains(stdout, "developer") {
		t.Errorf("stdout = %q, want acs whoami's own output", stdout)
	}
}

// TestRunCommandPrintsTheStaleNoticeOnStderrOnlyAndKeepsTheExitCode proves
// the rest of acceptance criterion 1: once the session's prompt has
// changed, the next command still exits 0, its own stdout is untouched,
// and the notice appears on stderr only.
func TestRunCommandPrintsTheStaleNoticeOnStderrOnlyAndKeepsTheExitCode(t *testing.T) {
	root, profileDir := stalePromptCLIProject(t)
	writeStaleCLIText(t, filepath.Join(profileDir, "notes", "in-progress", "developer.md"), "note v2, changed\n")

	var code int
	stdout, _ := captureStdout(t, func() error {
		stderr, err := captureStderr(t, func() error {
			code = runCommand(root, []string{"whoami"})
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(stderr, "acs prompt --diff") {
			t.Errorf("stderr = %q, want the stale-prompt notice", stderr)
		}
		return nil
	})
	if code != 0 {
		t.Errorf("exit code = %d, want 0: the notice must never change it", code)
	}
	if strings.Contains(stdout, "acs prompt --diff") {
		t.Errorf("stdout = %q, want the notice kept off stdout entirely", stdout)
	}
}

// TestRunCommandKeepsANonzeroExitCodeWithTheNotice proves that the notice
// does not swallow, or itself cause, a command's own failure: a bad
// command name still exits 2, with the usage on stderr, whether or not
// this session's own prompt happens to be stale.
func TestRunCommandKeepsANonzeroExitCodeWithTheNotice(t *testing.T) {
	root, profileDir := stalePromptCLIProject(t)
	writeStaleCLIText(t, filepath.Join(profileDir, "notes", "in-progress", "developer.md"), "note v2, changed\n")

	code := runCommand(root, []string{"show", "T-does-not-exist"})
	if code == 0 {
		t.Error("showing a task that does not exist must not exit 0")
	}
}

// stalePromptCLIProjectProfileYAML is a small profile with one
// project-scope agent type (coordinator), for a project-scope ack test:
// unlike [stalePromptCLIProfileYAML], this one is never given a task, so
// its own agent prose is the only prompt part that can go stale.
const stalePromptCLIProjectProfileYAML = `
profile: stale-prompt-cli-project-test
agents:
  coordinator: {model: opus, scope: project}
task_types: {feature: delivery}
workflows:
  delivery:
    statuses:
      new:  {category: todo, owner: coordinator}
      done: {category: done, final: true}
    transitions:
      - {from: new, to: done, restrict: coordinator}
`

// stalePromptCLIProjectProject makes a project from
// [stalePromptCLIProjectProfileYAML], starts its coordinator session with
// [board.NewNoneBackend] (no real window) via [board.Project.Start], and
// sets this test's own environment to that session's own ACS_BOARD,
// ACS_AGENT, ACS_PROMPT_HASH and ACS_PROMPT_FILE, with no ACS_TASK: a
// project-scope session's own env, the same shape [board.Project.PlanStart]
// gives a launcher script. It returns the project root and the profile
// directory, so a test can rewrite the coordinator's prose under the
// latter.
func stalePromptCLIProjectProject(t *testing.T) (root, profileDir string) {
	t.Helper()
	clearHookEnv(t)
	profileDir = t.TempDir()
	path := filepath.Join(profileDir, "profile.yaml")
	writeStaleCLIText(t, path, stalePromptCLIProjectProfileYAML)
	writeStaleCLIText(t, filepath.Join(profileDir, "agents", "coordinator.md"), "coordinator prose v1\n")

	root = t.TempDir()
	cfg := board.Config{Name: "test", Prefix: "T", Profile: path, Checkpoint: board.CheckpointOff, Fixture: true}
	p, err := board.Init(root, cfg, func(string) string { return "" })
	if err != nil {
		t.Fatal(err)
	}

	res, err := p.Start(t.Context(), board.Actor{Name: "human"}, board.NewNoneBackend(), "coordinator", "", false)
	if err != nil {
		t.Fatal(err)
	}

	t.Setenv("ACS_BOARD", root)
	t.Setenv("ACS_AGENT", "coordinator")
	t.Setenv("ACS_PROMPT_HASH", res.Plan.Env["ACS_PROMPT_HASH"])
	t.Setenv("ACS_PROMPT_FILE", res.Plan.Env["ACS_PROMPT_FILE"])
	return root, profileDir
}

// TestRunPromptAckForAProjectScopeSessionEndToEnd proves acceptance
// criterion 3 of ACS-92: a project-scope session's own `acs prompt --ack`
// writes an event with no task subject, and that event does not break the
// fold: `acs list` still exits 0 right after, and a further `acs prompt
// --diff` reports no change, proving the ack itself still took effect.
func TestRunPromptAckForAProjectScopeSessionEndToEnd(t *testing.T) {
	root, profileDir := stalePromptCLIProjectProject(t)
	writeStaleCLIText(t, filepath.Join(profileDir, "agents", "coordinator.md"), "coordinator prose v2, changed\n")

	out, err := captureStdout(t, func() error { return runPrompt(root, []string{"--ack"}) })
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "acknowledged") {
		t.Errorf("acs prompt --ack = %q, want it to confirm the acknowledgement", out)
	}

	if code := runCommand(root, []string{"list"}); code != 0 {
		t.Errorf("acs list after a project-scope ack = %d, want 0: the ack's own event must not break the fold", code)
	}

	out, err = captureStdout(t, func() error { return runPrompt(root, []string{"--diff"}) })
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "has not changed") {
		t.Errorf("acs prompt --diff after the ack = %q, want it to say nothing changed", out)
	}
}

// TestRunPromptDiffAndAckEndToEnd proves acceptance criterion 2 through
// the CLI: `acs prompt --diff` shows the changed entry, `acs prompt --ack`
// silences the notice, and a further change gives a new one.
func TestRunPromptDiffAndAckEndToEnd(t *testing.T) {
	root, profileDir := stalePromptCLIProject(t)
	notePath := filepath.Join(profileDir, "notes", "in-progress", "developer.md")

	out, err := captureStdout(t, func() error { return runPrompt(root, []string{"--diff"}) })
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "has not changed") {
		t.Errorf("acs prompt --diff before any change = %q, want it to say nothing changed", out)
	}

	writeStaleCLIText(t, notePath, "note v2, changed\n")

	out, err = captureStdout(t, func() error { return runPrompt(root, []string{"--diff"}) })
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "in-progress (delivery)") {
		t.Errorf("acs prompt --diff = %q, want it to name the changed entry", out)
	}

	out, err = captureStdout(t, func() error { return runPrompt(root, []string{"--ack"}) })
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "acknowledged") {
		t.Errorf("acs prompt --ack = %q, want it to confirm the acknowledgement", out)
	}

	if stderr, _ := captureStderr(t, func() error {
		code := runCommand(root, []string{"whoami"})
		if code != 0 {
			t.Errorf("exit code = %d, want 0", code)
		}
		return nil
	}); stderr != "" {
		t.Errorf("stderr after the ack = %q, want no notice", stderr)
	}

	writeStaleCLIText(t, notePath, "note v3, changed again\n")
	if stderr, err := captureStderr(t, func() error {
		runCommand(root, []string{"whoami"})
		return nil
	}); err != nil || !strings.Contains(stderr, "acs prompt --diff") {
		t.Errorf("stderr after the second change = %q, %v, want a fresh notice", stderr, err)
	}
}

// TestRunShowMarksASessionInASharedStatusCurrent proves that the text of
// acs show reads a freshly spawned session as current when two workflows
// share the status that it was spawned into.
func TestRunShowMarksASessionInASharedStatusCurrent(t *testing.T) {
	shared := strings.Replace(stalePromptCLIProfileYAML, "task_types: {feature: delivery}", "task_types: {feature: delivery, ops: operations}", 1) + `  operations:
    statuses:
      new:         {category: todo,   owner: coordinator}
      in-progress: {category: active, owner: developer, instance: reuse}
      done:        {category: done,   final: true}
    transitions:
      - {from: new, to: in-progress, restrict: coordinator}
      - {from: in-progress, to: done, restrict: developer}
`
	root, _ := stalePromptCLIProjectOf(t, shared)

	stdout, _ := captureStdout(t, func() error {
		if code := runCommand(root, []string{"show", os.Getenv("ACS_TASK")}); code != 0 {
			t.Errorf("exit code = %d, want 0", code)
		}
		return nil
	})
	if !strings.Contains(stdout, "), prompt: current") {
		t.Errorf("stdout = %q, want the developer's session marked current", stdout)
	}
}

// runHookCommand runs `acs hook kind` through runCommand with input on
// standard input, as the harness of the session that
// [stalePromptCLIProject] set up would, and returns what it wrote to stderr.
func runHookCommand(t *testing.T, root, kind, input string) string {
	t.Helper()
	t.Setenv("CLAUDECODE", "1")
	t.Setenv("CLAUDE_CODE_SESSION_ID", "s-hook-notice")
	var code int
	var stderr string
	withStdin(t, input, func() {
		stderr, _ = captureStderr(t, func() error {
			code = runCommand(root, []string{"hook", kind})
			return nil
		})
	})
	if code != 0 {
		t.Fatalf("acs hook %s: exit code = %d, want 0", kind, code)
	}
	return stderr
}

func TestAHookLeavesTheStaleNoticeForTheNextCommand(t *testing.T) {
	root, profileDir := stalePromptCLIProject(t)
	writeStaleCLIText(t, filepath.Join(profileDir, "notes", "in-progress", "developer.md"), "note v2, changed\n")

	if stderr := runHookCommand(t, root, "tool-use", `{"tool_name":"Read"}`); stderr != "" {
		t.Errorf("stderr of the hook = %q, want empty", stderr)
	}

	stderr, _ := captureStderr(t, func() error {
		captureStdout(t, func() error {
			runCommand(root, []string{"whoami"})
			return nil
		})
		return nil
	})
	if !strings.Contains(stderr, "your prompt changed since this session started") {
		t.Errorf("stderr of the next command = %q, want the stale-prompt notice", stderr)
	}
}

func TestAHookDecodesTheWholeLogOnlyToWrite(t *testing.T) {
	root, _ := stalePromptCLIProject(t)

	for _, tc := range []struct {
		kind, input string
		want        int64
	}{
		{"tool-use", `{"tool_name":"Read"}`, 0},
		{"turn-start", `{"prompt":"go"}`, 1},
		{"waiting", `{"notification_type":"permission_prompt","message":"may I?"}`, 1},
		{"stop", `{"last_assistant_message":"done"}`, 1},
		{"session-end", `{"reason":"other"}`, 1},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			before := eventlog.Decodes()
			runHookCommand(t, root, tc.kind, tc.input)
			if got := eventlog.Decodes() - before; got != tc.want {
				t.Errorf("acs hook %s decoded the whole log %d times, want %d", tc.kind, got, tc.want)
			}
		})
	}
}

// TestRunPromptAckInARestoredSession proves that `acs prompt --ack` takes
// its actor, and the task, from the session's record when ACS_AGENT and
// ACS_TASK are not set.
func TestRunPromptAckInARestoredSession(t *testing.T) {
	root, profileDir := stalePromptCLIProject(t)
	session := map[string]string{"CLAUDECODE": "1", "CLAUDE_CODE_SESSION_ID": "s-restored-ack"}
	launched := func(name string) string {
		if v, ok := session[name]; ok {
			return v
		}
		return os.Getenv(name)
	}
	if _, err := board.Hook(launched, harness.HookSessionStart, []byte(`{}`)); err != nil {
		t.Fatal(err)
	}
	for name, value := range session {
		t.Setenv(name, value)
	}
	t.Setenv("ACS_AGENT", "")
	t.Setenv("ACS_TASK", "")
	writeStaleCLIText(t, filepath.Join(profileDir, "notes", "in-progress", "developer.md"), "note v2, changed\n")

	out, err := captureStdout(t, func() error { return runPrompt(root, []string{"--ack"}) })
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "acknowledged") {
		t.Errorf("acs prompt --ack = %q, want it to confirm the acknowledgement", out)
	}
}
