package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ditrytus/acs/internal/board"
	"github.com/ditrytus/acs/internal/harness"
)

// clearHookEnv sets every variable that a hook invocation reads to "", so a
// test starts from a known, empty environment instead of whatever this
// process happened to inherit (this repository's own tasks run inside real
// Claude Code sessions with these variables already set).
func clearHookEnv(t *testing.T) {
	t.Helper()
	for _, k := range []string{"ACS_BOARD", "ACS_TASK", "ACS_AGENT", "CLAUDECODE", "CLAUDE_CODE_SESSION_ID"} {
		t.Setenv(k, "")
	}
}

// withStdin redirects os.Stdin to data for the duration of fn.
func withStdin(t *testing.T, data string, fn func()) {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.WriteString(data); err != nil {
		t.Fatal(err)
	}
	w.Close()
	orig := os.Stdin
	os.Stdin = r
	defer func() { os.Stdin = orig }()
	fn()
}

func TestParseHookKind(t *testing.T) {
	if k, err := parseHookKind("session-start"); err != nil || string(k) != "session-start" {
		t.Errorf("parseHookKind(session-start) = %q, %v", k, err)
	}
	if _, err := parseHookKind("bogus"); err == nil || !strings.Contains(err.Error(), "session-start") {
		t.Errorf("err = %v, want it to list the known events", err)
	}
}

func TestDoHookDoesNothingWithoutEnvironment(t *testing.T) {
	clearHookEnv(t)
	if _, err := doHook("", "session-start", []byte(`{}`)); err != nil {
		t.Errorf("err = %v, want nil", err)
	}
}

func TestDoHookRejectsAnUnknownEvent(t *testing.T) {
	clearHookEnv(t)
	if _, err := doHook("", "not-an-event", []byte(`{}`)); err == nil {
		t.Error("an unknown event must be an error")
	}
}

func TestDoHookRecordsAnEventEndToEnd(t *testing.T) {
	clearHookEnv(t)
	p, root := newWaitProject(t)
	task, err := p.CreateTask(board.Actor{Name: "human"}, board.NewTask{Title: "work", Type: "feature"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.MoveTask(board.Actor{Name: "coordinator"}, board.Move{ID: task.ID, To: "in-progress"}); err != nil {
		t.Fatal(err)
	}

	t.Setenv("ACS_TASK", task.ID)
	t.Setenv("ACS_AGENT", "developer")
	t.Setenv("CLAUDECODE", "1")
	t.Setenv("CLAUDE_CODE_SESSION_ID", "s-cli-1")

	stdin := `{"session_id":"s-cli-1","cwd":"/work","hook_event_name":"SessionStart","source":"startup"}`
	if _, err := doHook(root, "session-start", []byte(stdin)); err != nil {
		t.Fatal(err)
	}

	fresh, err := board.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	s, err := fresh.State()
	if err != nil {
		t.Fatal(err)
	}
	tt, err := s.Task(task.ID)
	if err != nil {
		t.Fatal(err)
	}
	last := mustEvents(t, tt)[len(mustEvents(t, tt))-1]
	if last.ShortType() != board.TypeSessionStarted || last.Actor != "developer" || last.ActorSession != "s-cli-1" {
		t.Fatalf("last event = %+v", last)
	}
}

// TestRunHookNeverPrintsAndAlwaysReturnsNil covers acceptance case "no
// environment means no event and no output" and "stdout is empty in every
// case, the error cases too": runHook must be silent and return nil whether
// doHook succeeds or fails, because a hook must never stop or slow the
// session that runs it.
func TestRunHookNeverPrintsAndAlwaysReturnsNil(t *testing.T) {
	cases := []struct {
		name  string
		setup func(t *testing.T) (dir, event, stdin string)
	}{
		{
			name: "no environment",
			setup: func(t *testing.T) (string, string, string) {
				clearHookEnv(t)
				return "", "session-start", "{}"
			},
		},
		{
			name: "unknown event",
			setup: func(t *testing.T) (string, string, string) {
				clearHookEnv(t)
				return "", "not-an-event", "{}"
			},
		},
		{
			name: "the board does not exist",
			setup: func(t *testing.T) (string, string, string) {
				clearHookEnv(t)
				t.Setenv("ACS_TASK", "T-1")
				t.Setenv("ACS_AGENT", "developer")
				t.Setenv("CLAUDECODE", "1")
				return filepath.Join(t.TempDir(), "does-not-exist"), "session-start", `{"session_id":"s-1"}`
			},
		},
		{
			name: "a full, valid hook",
			setup: func(t *testing.T) (string, string, string) {
				clearHookEnv(t)
				p, root := newWaitProject(t)
				task, err := p.CreateTask(board.Actor{Name: "human"}, board.NewTask{Title: "work", Type: "feature"})
				if err != nil {
					t.Fatal(err)
				}
				if _, err := p.MoveTask(board.Actor{Name: "coordinator"}, board.Move{ID: task.ID, To: "in-progress"}); err != nil {
					t.Fatal(err)
				}
				t.Setenv("ACS_TASK", task.ID)
				t.Setenv("ACS_AGENT", "developer")
				t.Setenv("CLAUDECODE", "1")
				t.Setenv("CLAUDE_CODE_SESSION_ID", "s-cli-2")
				return root, "stop", `{"session_id":"s-cli-2","last_assistant_message":"done"}`
			},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Setenv("HOME", t.TempDir()) // keep hook.log out of the real home directory
			dir, event, stdin := c.setup(t)
			var runErr error
			out, _ := captureStdout(t, func() error {
				withStdin(t, stdin, func() { runErr = runHook(dir, []string{event}) })
				return nil
			})
			if runErr != nil {
				t.Errorf("runHook returned %v, want nil", runErr)
			}
			if out != "" {
				t.Errorf("runHook printed %q, want nothing", out)
			}
		})
	}
}

func TestRunHooksRequiresASubcommand(t *testing.T) {
	if err := runHooks("", nil); err == nil {
		t.Error("acs hooks with no sub-command must be an error")
	}
}

func TestRunHooksRejectsAnUnknownSubcommand(t *testing.T) {
	if err := runHooks("", []string{"bogus"}); err == nil {
		t.Error("an unknown sub-command must be an error")
	}
}

func TestRunHooksInstallStatusUninstallWithoutAProject(t *testing.T) {
	t.Setenv("ACS_BOARD", "")
	hookDir := t.TempDir()

	if _, err := captureStdout(t, func() error { return runHooks("", []string{"install", "--dir", hookDir}) }); err != nil {
		t.Fatal(err)
	}
	for _, dirName := range []string{"SessionStart", "Stop", "SessionEnd", "Notification"} {
		if _, err := os.Stat(filepath.Join(hookDir, dirName+".d", "50-acs.sh")); err != nil {
			t.Errorf("%s: %v", dirName, err)
		}
	}

	out, err := captureStdout(t, func() error { return runHooks("", []string{"status", "--dir", hookDir}) })
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "installed") || !strings.Contains(out, "no project root") {
		t.Errorf("status output = %q", out)
	}

	if _, err := captureStdout(t, func() error { return runHooks("", []string{"uninstall", "--dir", hookDir}) }); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(hookDir, "Stop.d", "50-acs.sh")); !os.IsNotExist(err) {
		t.Errorf("uninstall did not remove the script: %v", err)
	}
}

func TestRunHooksInstallLinksAProjectsOwnHooksViaDashC(t *testing.T) {
	_, root := newWaitProject(t)
	projectHookDir := filepath.Join(root, "hooks", "SessionStart.d")
	if err := os.MkdirAll(projectHookDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(projectHookDir, "25-x.sh"), []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	hookDir := t.TempDir()

	out, err := captureStdout(t, func() error { return runHooks(root, []string{"install", "--dir", hookDir}) })
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "25-x.sh") || !strings.Contains(out, "installed") {
		t.Errorf("install output = %q", out)
	}
	linked, err := filepath.EvalSymlinks(filepath.Join(hookDir, "SessionStart.d", "25-x.sh"))
	if err != nil {
		t.Fatal(err)
	}
	want, err := filepath.EvalSymlinks(filepath.Join(projectHookDir, "25-x.sh"))
	if err != nil {
		t.Fatal(err)
	}
	if linked != want {
		t.Errorf("linked = %q, want %q", linked, want)
	}
}

// TestRunWhoamiActsFromASessionRecordWithNoACSAgent covers `acs whoami`'s
// own side of acceptance criterion 4 (D14/ACS-134): once a SessionStart hook
// has run with the environment present, a later `acs whoami` in the same
// session, with ACS_AGENT and ACS_BOARD gone but the harness's own session
// ID still there, acts as the record's own agent and says so.
func TestRunWhoamiActsFromASessionRecordWithNoACSAgent(t *testing.T) {
	clearHookEnv(t)
	t.Setenv("HOME", t.TempDir())
	_, root := newWaitProject(t)

	t.Setenv("ACS_BOARD", root)
	t.Setenv("ACS_AGENT", "coordinator")
	t.Setenv("CLAUDECODE", "1")
	t.Setenv("CLAUDE_CODE_SESSION_ID", "s-hand-1")
	stdin := `{"session_id":"s-hand-1","cwd":"` + root + `","hook_event_name":"SessionStart","source":"startup"}`
	if _, err := doHook("", "session-start", []byte(stdin)); err != nil {
		t.Fatal(err)
	}

	// A resume by hand: the launcher's own variables are gone, but the
	// harness still sets its own.
	t.Setenv("ACS_BOARD", "")
	t.Setenv("ACS_AGENT", "")

	out, err := captureStdout(t, func() error {
		if code := runCommand(root, []string{"whoami"}); code != 0 {
			t.Errorf("exit code = %d, want 0", code)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "coordinator") || !strings.Contains(out, "from the session's record") {
		t.Errorf("stdout = %q, want the coordinator acting from a session record", out)
	}
}

func TestRunHookLogsFailuresToTheHookLog(t *testing.T) {
	clearHookEnv(t)
	home := t.TempDir()
	t.Setenv("HOME", home)

	withStdin(t, "{}", func() {
		if err := runHook("", []string{"not-an-event"}); err != nil {
			t.Errorf("err = %v, want nil", err)
		}
	})

	data, err := os.ReadFile(filepath.Join(home, ".cache", "acs", "hook.log"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "not-an-event") {
		t.Errorf("hook.log = %q, want it to mention the event", data)
	}
}

// It changes the default harness of the process, so it does not run in
// parallel.
func TestHooksInstallSaysThatAHarnessCannotRefuseAToolCall(t *testing.T) {
	t.Setenv("ACS_BOARD", "")
	prev := harness.DefaultName()
	const note = "no-compact-harness cannot refuse a tool call"
	install := func() string {
		out, err := captureStdout(t, func() error { return runHooks("", []string{"install", "--dir", t.TempDir()}) })
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	if out := install(); strings.Contains(out, "cannot refuse a tool call") {
		t.Errorf("claude-code can refuse a tool call, got:\n%s", out)
	}
	harness.SetDefault("no-compact-harness", noCompactHarness{})
	defer func() {
		h, err := harness.Get(prev)
		if err != nil {
			t.Fatal(err)
		}
		harness.SetDefault(prev, h)
	}()
	if out := install(); !strings.Contains(out, note) {
		t.Errorf("install output lacks %q:\n%s", note, out)
	}
}
