package claudecode

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/ditrytus/acs/internal/harness"
)

func TestRegistersItselfAsTheDefault(t *testing.T) {
	h, err := harness.Get("")
	if err != nil {
		t.Fatal(err)
	}
	if h.Name() != Name {
		t.Errorf("the default harness is %q, want %q", h.Name(), Name)
	}
}

func argv(a []harness.Arg) []string {
	out := make([]string, len(a))
	for i, w := range a {
		out[i] = w.Value
	}
	return out
}

func TestLaunchIncludesTheModelWhenItIsSet(t *testing.T) {
	h := New()
	got, err := h.Launch(harness.LaunchPlan{
		SessionName:    "acs-test-T-1-developer",
		Model:          "sonnet",
		PermissionMode: "auto",
		PromptFile:     "/prompts/x.md",
		Message:        "start here",
	})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"claude", "--name", "acs-test-T-1-developer", "--model", "sonnet",
		"--permission-mode", "auto", "--append-system-prompt-file", "/prompts/x.md", "start here"}
	if !slices.Equal(argv(got), want) {
		t.Errorf("argv = %v, want %v", argv(got), want)
	}
	for _, flag := range []string{"claude", "--name", "--model", "--permission-mode", "--append-system-prompt-file"} {
		if i := slices.IndexFunc(got, func(a harness.Arg) bool { return a.Value == flag }); i < 0 || !got[i].Literal {
			t.Errorf("%q must be a literal word", flag)
		}
	}
	if i := slices.IndexFunc(got, func(a harness.Arg) bool { return a.Value == "sonnet" }); i < 0 || got[i].Literal {
		t.Error("the model value must not be a literal word")
	}
}

func TestLaunchOmitsTheModelWhenItIsEmpty(t *testing.T) {
	got, err := New().Launch(harness.LaunchPlan{SessionName: "s", PermissionMode: "auto", PromptFile: "p", Message: "m"})
	if err != nil {
		t.Fatal(err)
	}
	if slices.Contains(argv(got), "--model") {
		t.Errorf("argv = %v, want no --model flag", argv(got))
	}
}

func TestValidatePermissionMode(t *testing.T) {
	h := New()
	if err := h.ValidatePermissionMode("auto"); err != nil {
		t.Errorf("auto must be valid: %v", err)
	}
	if err := h.ValidatePermissionMode("not-a-mode"); err == nil || !strings.Contains(err.Error(), "not known") {
		t.Errorf("err = %v, want it to say the mode is not known", err)
	}
}

func TestDefaultPermissionModeIsAuto(t *testing.T) {
	if got := New().DefaultPermissionMode(); got != "auto" {
		t.Errorf("DefaultPermissionMode() = %q, want %q", got, "auto")
	}
}

func TestHookDirNamesTheThreeClaudeCodeEvents(t *testing.T) {
	h := New()
	want := map[harness.HookKind]string{
		harness.HookSessionStart: "SessionStart",
		harness.HookStop:         "Stop",
		harness.HookSessionEnd:   "SessionEnd",
	}
	for kind, dir := range want {
		got, err := h.HookDir(kind)
		if err != nil || got != dir {
			t.Errorf("HookDir(%q) = %q, %v, want %q, nil", kind, got, err, dir)
		}
	}
	if _, err := h.HookDir("not-a-kind"); err == nil {
		t.Error("an unknown hook kind must be an error")
	}
}

func TestHookScriptCarriesTheMarkerAndRunsTheRightEvent(t *testing.T) {
	h := New()
	for _, kind := range harness.HookKinds() {
		script, err := h.HookScript(kind)
		if err != nil {
			t.Fatal(err)
		}
		if !h.IsHookScript(script) {
			t.Errorf("IsHookScript is false for %q's own script", kind)
		}
		if !strings.Contains(string(script), "acs hook "+string(kind)) {
			t.Errorf("the %q script does not run `acs hook %s`:\n%s", kind, kind, script)
		}
	}
	if _, err := h.HookScript("not-a-kind"); err == nil {
		t.Error("an unknown hook kind must be an error")
	}
	if h.IsHookScript([]byte("#!/bin/sh\necho not ours\n")) {
		t.Error("a foreign script must not be recognized as ours")
	}
}

func TestDefaultHookDirIsUnderClaudeLocal(t *testing.T) {
	h := New()
	dir, err := h.DefaultHookDir()
	if err != nil {
		t.Fatal(err)
	}
	home, _ := os.UserHomeDir()
	if want := filepath.Join(home, ".claude", "local", "hooks"); dir != want {
		t.Errorf("DefaultHookDir() = %q, want %q", dir, want)
	}
}

// sessionStartPayload, stopPayload and sessionEndPayload are real payloads
// captured from Claude Code's own SessionStart, Stop and SessionEnd hooks
// (a headless `claude -p` run with a project-local settings.json routing
// each event to a script that dumped its stdin), trimmed to the fields
// ParseHook reads plus one or two others, to catch a field-name regression
// against the real shape rather than a guess at it.
const (
	sessionStartPayload = `{
		"session_id": "c347961e-17b8-4561-b3a1-dfe7c8ddf4e8",
		"transcript_path": "/tmp/does-not-matter.jsonl",
		"cwd": "/private/tmp/hook-probe",
		"hook_event_name": "SessionStart",
		"source": "startup"
	}`
	stopPayload = `{
		"session_id": "c347961e-17b8-4561-b3a1-dfe7c8ddf4e8",
		"transcript_path": "TRANSCRIPT_PATH",
		"cwd": "/private/tmp/hook-probe",
		"prompt_id": "1a51a9db-daca-41d0-92f8-fcc40307eda7",
		"permission_mode": "auto",
		"hook_event_name": "Stop",
		"stop_hook_active": false,
		"last_assistant_message": "pong",
		"background_tasks": [],
		"session_crons": []
	}`
	sessionEndPayload = `{
		"session_id": "c347961e-17b8-4561-b3a1-dfe7c8ddf4e8",
		"transcript_path": "/tmp/does-not-matter.jsonl",
		"cwd": "/private/tmp/hook-probe",
		"prompt_id": "1a51a9db-daca-41d0-92f8-fcc40307eda7",
		"hook_event_name": "SessionEnd",
		"reason": "other"
	}`
)

func TestParseHookSessionStart(t *testing.T) {
	data, err := New().ParseHook(harness.HookSessionStart, []byte(sessionStartPayload))
	if err != nil {
		t.Fatal(err)
	}
	if data.SessionID != "c347961e-17b8-4561-b3a1-dfe7c8ddf4e8" || data.Cwd != "/private/tmp/hook-probe" {
		t.Errorf("data = %+v", data)
	}
}

func TestParseHookSessionEndUsesTheReasonField(t *testing.T) {
	data, err := New().ParseHook(harness.HookSessionEnd, []byte(sessionEndPayload))
	if err != nil {
		t.Fatal(err)
	}
	if data.Reason != "other" {
		t.Errorf("Reason = %q, want %q", data.Reason, "other")
	}
}

func TestParseHookStopPrefersTheHookInputsOwnMessage(t *testing.T) {
	// The transcript_path in stopPayload does not exist; ParseHook must not
	// need it, because Claude Code's own Stop payload already carries
	// last_assistant_message.
	payload := strings.Replace(stopPayload, "TRANSCRIPT_PATH", filepath.Join(t.TempDir(), "does-not-exist.jsonl"), 1)
	data, err := New().ParseHook(harness.HookStop, []byte(payload))
	if err != nil {
		t.Fatal(err)
	}
	if data.MessageTail != "pong" {
		t.Errorf("MessageTail = %q, want %q", data.MessageTail, "pong")
	}
}

func TestParseHookStopFallsBackToTheTranscriptFile(t *testing.T) {
	transcript := filepath.Join(t.TempDir(), "transcript.jsonl")
	// One user turn, then an assistant turn with a thinking and a tool_use
	// block before its final text block, matching the shape of a real
	// Claude Code transcript: only the "text" blocks are the message.
	lines := []string{
		`{"type":"user","message":{"role":"user","content":[{"type":"text","text":"hi"}]}}`,
		`{"type":"assistant","message":{"role":"assistant","content":[{"type":"thinking","thinking":"..."},{"type":"tool_use","name":"Bash"}]}}`,
		`{"type":"assistant","message":{"role":"assistant","content":[{"type":"text","text":"final answer"}]}}`,
	}
	if err := os.WriteFile(transcript, []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	payload := strings.Replace(stopPayload, "TRANSCRIPT_PATH", transcript, 1)
	payload = strings.Replace(payload, `"last_assistant_message": "pong",`, `"last_assistant_message": "",`, 1)

	data, err := New().ParseHook(harness.HookStop, []byte(payload))
	if err != nil {
		t.Fatal(err)
	}
	if data.MessageTail != "final answer" {
		t.Errorf("MessageTail = %q, want %q", data.MessageTail, "final answer")
	}
}

func TestParseHookStopLeavesTheTailEmptyWhenNeitherSourceHasIt(t *testing.T) {
	payload := strings.Replace(stopPayload, "TRANSCRIPT_PATH", filepath.Join(t.TempDir(), "does-not-exist.jsonl"), 1)
	payload = strings.Replace(payload, `"last_assistant_message": "pong",`, `"last_assistant_message": "",`, 1)

	data, err := New().ParseHook(harness.HookStop, []byte(payload))
	if err != nil {
		t.Fatal(err)
	}
	if data.MessageTail != "" {
		t.Errorf("MessageTail = %q, want empty", data.MessageTail)
	}
}

func TestParseHookRefusesInvalidJSON(t *testing.T) {
	if _, err := New().ParseHook(harness.HookSessionStart, []byte("not json")); err == nil {
		t.Error("invalid JSON must be an error")
	}
}

func TestDetectSession(t *testing.T) {
	env := func(kv map[string]string) func(string) string {
		return func(k string) string { return kv[k] }
	}
	h := New()

	if _, found := h.DetectSession(env(nil)); found {
		t.Error("an empty environment must not be detected as a session")
	}
	id, found := h.DetectSession(env(map[string]string{"CLAUDECODE": "1", "CLAUDE_CODE_SESSION_ID": "s-1"}))
	if !found || id != "s-1" {
		t.Errorf("DetectSession = %q, %v, want %q, true", id, found, "s-1")
	}
}
