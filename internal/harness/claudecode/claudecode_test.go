package claudecode

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/ditrytus/acs/internal/harness"
	"github.com/ditrytus/acs/internal/promptkind"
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

// TestReadSectionStripsFrontmatter proves that readSection removes a
// section file's own leading frontmatter block — the wiring
// [claudeCode.PromptSection] shares with
// [github.com/ditrytus/acs/internal/profile.ReadProse] — using an
// in-memory fstest.MapFS rather than the real embedded prompt_*.md files.
func TestReadSectionStripsFrontmatter(t *testing.T) {
	fsys := fstest.MapFS{
		"section.md": {Data: []byte("---\ntype: Prompt\n---\n\nsection body\n")},
	}
	got, err := readSection(fsys, "section.md")
	if err != nil {
		t.Fatal(err)
	}
	if got != "section body\n" {
		t.Errorf("readSection = %q, want the frontmatter stripped", got)
	}
}

// TestReadSectionUnclosedFrontmatterNamesFile proves that a leading "---"
// with no closing line is an error naming the file, not a silent
// pass-through of a broken block into a composed prompt.
func TestReadSectionUnclosedFrontmatterNamesFile(t *testing.T) {
	fsys := fstest.MapFS{
		"section.md": {Data: []byte("---\ntype: Prompt\nsection body\n")},
	}
	_, err := readSection(fsys, "section.md")
	if err == nil || !strings.Contains(err.Error(), "section.md") {
		t.Errorf("readSection = %v, want an error naming %q", err, "section.md")
	}
}

// TestPromptSectionKeepQuestionToolSelectsTheWindowVariant proves that
// keepQuestionTool picks the window variant of the harness section, for
// every kind, and that the two variants read differently.
func TestPromptSectionKeepQuestionToolSelectsTheWindowVariant(t *testing.T) {
	h := New()
	for _, kind := range []promptkind.Kind{promptkind.Coordinator, promptkind.TaskAgent, promptkind.ProjectAgent} {
		t.Run(string(kind), func(t *testing.T) {
			board, err := h.PromptSection(kind, false)
			if err != nil {
				t.Fatal(err)
			}
			window, err := h.PromptSection(kind, true)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(board, "no in-window question tool") {
				t.Errorf("PromptSection(%s, false) = %q, want it to say the tool is gone", kind, board)
			}
			if !strings.Contains(window, "keeps its in-window question tool") {
				t.Errorf("PromptSection(%s, true) = %q, want it to say the tool is kept", kind, window)
			}
			if board == window {
				t.Errorf("PromptSection(%s, false) and (%s, true) must differ", kind, kind)
			}
		})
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
		"--permission-mode", "auto", "--disallowedTools", "AskUserQuestion",
		"--append-system-prompt-file", "/prompts/x.md", "start here"}
	if !slices.Equal(argv(got), want) {
		t.Errorf("argv = %v, want %v", argv(got), want)
	}
	for _, flag := range []string{"claude", "--name", "--model", "--permission-mode", "--disallowedTools", "--append-system-prompt-file"} {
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

// TestResumeAddsAResumeFlagRightAfterName proves Resume's own addition
// over Launch: the same argv, with a --resume flag naming sessionID added
// right after --name.
func TestResumeAddsAResumeFlagRightAfterName(t *testing.T) {
	got, err := New().Resume(harness.LaunchPlan{
		SessionName:    "acs-test-coordinator",
		Model:          "sonnet",
		PermissionMode: "auto",
		PromptFile:     "/prompts/x.md",
		Message:        "start here",
	}, "claude-session-1")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"claude", "--name", "acs-test-coordinator", "--resume", "claude-session-1", "--model", "sonnet",
		"--permission-mode", "auto", "--disallowedTools", "AskUserQuestion",
		"--append-system-prompt-file", "/prompts/x.md", "start here"}
	if !slices.Equal(argv(got), want) {
		t.Errorf("argv = %v, want %v", argv(got), want)
	}
	if i := slices.IndexFunc(got, func(a harness.Arg) bool { return a.Value == "--resume" }); i < 0 || !got[i].Literal {
		t.Error("--resume must be a literal word")
	} else if got[i+1].Value != "claude-session-1" || got[i+1].Literal {
		t.Errorf("--resume value = %+v, want the quoted session ID", got[i+1])
	}
}

// TestResumeNeverRefusesASessionID proves Claude Code always accepts
// --resume: Resume never returns [harness.ErrResumeNotSupported].
func TestResumeNeverRefusesASessionID(t *testing.T) {
	_, err := New().Resume(harness.LaunchPlan{SessionName: "s", PermissionMode: "auto", PromptFile: "p", Message: "m"}, "any-id")
	if err != nil {
		t.Fatal(err)
	}
}

// TestLaunchRemovesTheInWindowQuestionToolByDefault covers the prevent half
// of ACS-38: every session Launch starts owns a task, so, unless its agent
// type sets questions: window (ACS-95), the only way it can ask a human
// anything is `acs ask`, which the board shows.
func TestLaunchRemovesTheInWindowQuestionToolByDefault(t *testing.T) {
	got, err := New().Launch(harness.LaunchPlan{SessionName: "s", PermissionMode: "auto", PromptFile: "p", Message: "m"})
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(got, func(a harness.Arg) bool { return a.Value == "--disallowedTools" })
	if i < 0 {
		t.Fatal("argv has no --disallowedTools flag")
	}
	if !got[i].Literal {
		t.Error("--disallowedTools must be a literal word")
	}
	if i+1 >= len(got) {
		t.Fatal("--disallowedTools has no value")
	}
	if got[i+1].Value != "AskUserQuestion" || got[i+1].Literal {
		t.Errorf("--disallowedTools value = %+v, want the quoted value %q", got[i+1], "AskUserQuestion")
	}
}

// TestLaunchKeepsTheInWindowQuestionToolWhenThePlanSaysSo proves the ACS-95
// exception: a plan with KeepQuestionTool true, for a session whose agent
// type sets questions: window, gets no --disallowedTools flag at all.
func TestLaunchKeepsTheInWindowQuestionToolWhenThePlanSaysSo(t *testing.T) {
	got, err := New().Launch(harness.LaunchPlan{SessionName: "s", PermissionMode: "auto", PromptFile: "p", Message: "m", KeepQuestionTool: true})
	if err != nil {
		t.Fatal(err)
	}
	if slices.Contains(argv(got), "--disallowedTools") {
		t.Errorf("argv = %v, want no --disallowedTools flag", argv(got))
	}
}

// TestHasQuestionTool proves Claude Code reports that it has an in-window
// question tool to keep at all, so an agent type's questions: window is
// never ignored for it.
func TestHasQuestionTool(t *testing.T) {
	if !New().HasQuestionTool() {
		t.Error("Claude Code must report that it has an in-window question tool")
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

// TestCompactAtEnv proves Claude Code always reports it has this control,
// and names the variable and value it lowers the threshold with: see the
// proof in ACS-80's pull request description for confirmation that the
// installed version actually honors it.
func TestCompactAtEnv(t *testing.T) {
	name, value, ok := New().CompactAtEnv(35)
	if !ok {
		t.Fatal("Claude Code must report that it has a compact-at control")
	}
	if name != "CLAUDE_AUTOCOMPACT_PCT_OVERRIDE" {
		t.Errorf("name = %q, want CLAUDE_AUTOCOMPACT_PCT_OVERRIDE", name)
	}
	if value != "35" {
		t.Errorf("value = %q, want \"35\"", value)
	}
}

func TestHookDirNamesTheClaudeCodeEvents(t *testing.T) {
	h := New()
	want := map[harness.HookKind]string{
		harness.HookSessionStart: "SessionStart",
		harness.HookTurnStart:    "UserPromptSubmit",
		harness.HookStop:         "Stop",
		harness.HookSessionEnd:   "SessionEnd",
		harness.HookWaiting:      "Notification",
		harness.HookToolUse:      "PostToolUse",

		harness.HookPermissionRequest: "PermissionRequest",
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
//
// idlePromptPayload and permissionPromptPayload are the same, for Claude
// Code's Notification hook: captured from a real interactive session (an
// idle wait, and a pending file-write permission left unanswered), routed
// the same way. They are what settled notificationTypeNeedsHuman on
// notification_type rather than on the message text: idle_prompt's message
// ("Claude is waiting for your input") reads as much like "a human must
// act" as permission_prompt's own ("Claude needs your permission") does, but
// only the latter is not something [harness.HookStop] already reports.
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
	idlePromptPayload = `{
		"session_id": "10b63444-3669-41cc-bf75-1fb2f76d375b",
		"transcript_path": "/tmp/does-not-matter.jsonl",
		"cwd": "/private/tmp/acs38-notif-probe",
		"prompt_id": "66cbe537-3c18-4a2c-82f5-7837741e6903",
		"hook_event_name": "Notification",
		"message": "Claude is waiting for your input",
		"notification_type": "idle_prompt"
	}`
	permissionPromptPayload = `{
		"session_id": "10b63444-3669-41cc-bf75-1fb2f76d375b",
		"transcript_path": "/tmp/does-not-matter.jsonl",
		"cwd": "/private/tmp/acs38-notif-probe",
		"prompt_id": "bdda541c-5da3-4b5b-a7c0-4ed02081b99d",
		"hook_event_name": "Notification",
		"message": "Claude needs your permission",
		"notification_type": "permission_prompt"
	}`
)

func TestParseHookTurnStartKeepsTheFirstLineOfThePrompt(t *testing.T) {
	long := strings.Repeat("é", 200)
	data, err := New().ParseHook(harness.HookTurnStart, []byte(`{"session_id":"s","prompt":"first\nsecond"}`))
	if err != nil || data.Prompt != "first" {
		t.Errorf("Prompt = %q, %v, want %q", data.Prompt, err, "first")
	}
	data, err = New().ParseHook(harness.HookTurnStart, []byte(`{"session_id":"s","prompt":"`+long+`"}`))
	if err != nil || len([]rune(data.Prompt)) != harness.PromptMax {
		t.Errorf("Prompt has %d runes, %v, want %d", len([]rune(data.Prompt)), err, harness.PromptMax)
	}
}

func TestParseHookSessionStart(t *testing.T) {
	data, err := New().ParseHook(harness.HookSessionStart, []byte(sessionStartPayload))
	if err != nil {
		t.Fatal(err)
	}
	if data.SessionID != "c347961e-17b8-4561-b3a1-dfe7c8ddf4e8" || data.Cwd != "/private/tmp/hook-probe" {
		t.Errorf("data = %+v", data)
	}
	if data.StartReason != harness.StartNew {
		t.Errorf("StartReason = %q, want %q (source: startup)", data.StartReason, harness.StartNew)
	}
}

// TestParseHookSessionStartMapsSource covers every source value ParseHook
// maps, for [harness.HookSessionStart]. "resume" and "compact" are real
// payloads (testdata/session-start-resume.json, .../session-start-compact.json),
// captured from the same headless `claude -p --resume` run through
// `/compact` that proved ACS-68's own premise: the appended system prompt
// survives a real compaction, and SessionStart fires again afterward with
// source "compact". "clear" is not captured for real (see [startReasons]);
// it is spelled out here as the architect's own scope decision on ACS-68,
// a fourth reason rather than folded into "new". An unrecognized source
// leaves StartReason at its zero value, which the engine treats as
// [harness.StartNew] (see [harness.HookData]).
func TestParseHookSessionStartMapsSource(t *testing.T) {
	for _, tc := range []struct {
		name   string
		stdin  []byte
		reason harness.StartReason
	}{
		{"resume, real capture", readTestdata(t, "session-start-resume.json"), harness.StartResumed},
		{"compact, real capture", readTestdata(t, "session-start-compact.json"), harness.StartCompacted},
		{"fork, documented not captured", []byte(`{"session_id":"s-1","hook_event_name":"SessionStart","source":"fork"}`), harness.StartResumed},
		{"clear, documented not captured", []byte(`{"session_id":"s-1","hook_event_name":"SessionStart","source":"clear"}`), harness.StartCleared},
		{"unrecognized source", []byte(`{"session_id":"s-1","hook_event_name":"SessionStart","source":"something-new"}`), harness.StartReason("")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data, err := New().ParseHook(harness.HookSessionStart, tc.stdin)
			if err != nil {
				t.Fatal(err)
			}
			if data.StartReason != tc.reason {
				t.Errorf("StartReason = %q, want %q", data.StartReason, tc.reason)
			}
		})
	}
}

func TestParseHookWaitingClassifiesAPermissionPromptAsNeedingAHuman(t *testing.T) {
	data, err := New().ParseHook(harness.HookWaiting, []byte(permissionPromptPayload))
	if err != nil {
		t.Fatal(err)
	}
	if data.WaitMessage != "Claude needs your permission" {
		t.Errorf("WaitMessage = %q, want the message field verbatim", data.WaitMessage)
	}
	if data.SessionID != "10b63444-3669-41cc-bf75-1fb2f76d375b" || data.Cwd != "/private/tmp/acs38-notif-probe" {
		t.Errorf("data = %+v", data)
	}
}

func TestParseHookWaitingFiltersAnIdlePrompt(t *testing.T) {
	data, err := New().ParseHook(harness.HookWaiting, []byte(idlePromptPayload))
	if err != nil {
		t.Fatal(err)
	}
	if data.WaitMessage != "" {
		t.Errorf("WaitMessage = %q, want empty: idle_prompt is not a moment that needs a human", data.WaitMessage)
	}
}

func TestParseHookWaitingFiltersAnUnknownNotificationType(t *testing.T) {
	payload := strings.Replace(permissionPromptPayload, `"notification_type": "permission_prompt"`, `"notification_type": "something_new"`, 1)
	data, err := New().ParseHook(harness.HookWaiting, []byte(payload))
	if err != nil {
		t.Fatal(err)
	}
	if data.WaitMessage != "" {
		t.Errorf("WaitMessage = %q, want empty: an unrecognized notification_type must be filtered, not assumed to need a human", data.WaitMessage)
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

// readTestdata reads testdata/name, for the Stop hook payloads that
// [TestRefuseStop...] tests use: two real captures, from a temporary
// project whose Stop hook script exited 2 the first time and 0 the second,
// forcing Claude Code to fire a second Stop with stop_hook_active true
// (testdata/stop-hook-input.json and
// testdata/stop-hook-input-continuation.json).
func readTestdata(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestRefuseStopWritesABlockDecision(t *testing.T) {
	stdin := readTestdata(t, "stop-hook-input.json")
	output, continuation, err := New().RefuseStop(stdin, "arm your wait")
	if err != nil {
		t.Fatal(err)
	}
	if continuation {
		t.Error("a fresh Stop hook (stop_hook_active: false) must not be a continuation")
	}
	var decision struct {
		Decision string `json:"decision"`
		Reason   string `json:"reason"`
	}
	if err := json.Unmarshal(output, &decision); err != nil {
		t.Fatalf("output is not JSON: %v (%s)", err, output)
	}
	if decision.Decision != "block" || decision.Reason != "arm your wait" {
		t.Errorf("decision = %+v, want decision=block, reason=%q", decision, "arm your wait")
	}
}

func TestRefuseStopWritesABlockDecisionOnAContinuationToo(t *testing.T) {
	stdin := readTestdata(t, "stop-hook-input-continuation.json")
	output, continuation, err := New().RefuseStop(stdin, "arm your wait")
	if err != nil {
		t.Fatal(err)
	}
	if !continuation {
		t.Error("a Stop hook with stop_hook_active: true must report continuation true")
	}
	var decision struct {
		Decision string `json:"decision"`
		Reason   string `json:"reason"`
	}
	if err := json.Unmarshal(output, &decision); err != nil {
		t.Fatalf("output is not JSON: %v (%s)", err, output)
	}
	if decision.Decision != "block" || decision.Reason != "arm your wait" {
		t.Errorf("decision = %+v, want decision=block, reason=%q: the caller, not this harness, decides when a session has refused enough", decision, "arm your wait")
	}
}

func TestRefuseStopRefusesInvalidJSON(t *testing.T) {
	if _, _, err := New().RefuseStop([]byte("not json"), "x"); err == nil {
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

func TestParseHookToolUseKeepsTheToolName(t *testing.T) {
	data, err := New().ParseHook(harness.HookToolUse, []byte(`{"session_id":"s","tool_name":"Read","tool_input":{}}`))
	if err != nil || data.ToolName != "Read" || data.SessionID != "s" {
		t.Errorf("data = %+v, %v, want tool Read for session s", data, err)
	}
}

func TestResumeWithNoMessageSendsNoFirstMessage(t *testing.T) {
	got, err := New().Resume(harness.LaunchPlan{
		SessionName:    "acs-test-coordinator",
		PermissionMode: "auto",
		PromptFile:     "/prompts/x.md",
	}, "claude-session-1")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"claude", "--name", "acs-test-coordinator", "--resume", "claude-session-1",
		"--permission-mode", "auto", "--disallowedTools", "AskUserQuestion",
		"--append-system-prompt-file", "/prompts/x.md"}
	if !slices.Equal(argv(got), want) {
		t.Errorf("argv = %v, want %v", argv(got), want)
	}
}

func TestFindProcessReturnsTheNearestClaudeAncestor(t *testing.T) {
	ancestors := []harness.Process{
		{PID: 10, Args: "sh /hooks/session-start.sh"},
		{PID: 20, Args: "/Users/me/.local/bin/claude --resume abc --name x"},
		{PID: 30, Args: "node /usr/lib/claude --other"},
		{PID: 40, Args: "-/bin/zsh"},
	}
	if pid, ok := New().FindProcess(ancestors); !ok || pid != 20 {
		t.Errorf("FindProcess = %d, %v, want 20", pid, ok)
	}
	if pid, ok := New().FindProcess(ancestors[2:]); !ok || pid != 30 {
		t.Errorf("FindProcess = %d, %v, want node's claude script 30", pid, ok)
	}
	if _, ok := New().FindProcess([]harness.Process{{PID: 1, Args: "/usr/bin/login -f me"}}); ok {
		t.Error("FindProcess found a harness where there is none")
	}
}

func TestIsSessionProcessMatchesTheWholeName(t *testing.T) {
	h := New()
	cases := []struct {
		args string
		name string
		want bool
	}{
		{"claude --name acs-p-T-1-developer --permission-mode auto", "acs-p-T-1-developer", true},
		{"/Users/me/.local/bin/claude --name=acs-p-T-1-developer", "acs-p-T-1-developer", true},
		{"node /usr/lib/claude --name acs-p-T-1-developer", "acs-p-T-1-developer", true},
		{"claude --name acs-p-T-10-developer", "acs-p-T-1-developer", false},
		{"claude --name acs-p-T-1-developer", "acs-p-T-10-developer", false},
		{"vim --name acs-p-T-1-developer", "acs-p-T-1-developer", false},
		{"claude --resume x", "acs-p-T-1-developer", false},
		{"claude --name acs-p-T-1-developer", "", false},
	}
	for _, c := range cases {
		if got := h.IsSessionProcess(harness.Process{PID: 1, Args: c.args}, c.name); got != c.want {
			t.Errorf("IsSessionProcess(%q, %q) = %v, want %v", c.args, c.name, got, c.want)
		}
	}
}

func TestParseHookPermissionRequestNamesTheToolAndTheKindOfWait(t *testing.T) {
	for _, tc := range []struct {
		capture, tool string
		kind          harness.WaitKind
	}{
		{"permission-request-bash.json", "Bash", harness.WaitPermission},
		{"permission-request-exit-plan-mode.json", "ExitPlanMode", harness.WaitPlan},
		{"permission-request-ask-user-question.json", "AskUserQuestion", harness.WaitQuestion},
	} {
		t.Run(tc.tool, func(t *testing.T) {
			data, err := New().ParseHook(harness.HookPermissionRequest, readTestdata(t, tc.capture))
			if err != nil {
				t.Fatal(err)
			}
			if data.ToolName != tc.tool || data.WaitKind != tc.kind || data.SessionID == "" {
				t.Errorf("data = %+v, want tool %q, kind %q and a session ID", data, tc.tool, tc.kind)
			}
		})
	}
}

func parseCapture(t *testing.T, kind harness.HookKind, name string) harness.HookData {
	t.Helper()
	data, err := claudeCode{}.ParseHook(kind, readTestdata(t, name))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestParseHookStopFailureKeepsTheHarnessMessage(t *testing.T) {
	data := parseCapture(t, harness.HookStopFailure, "stop-failure.json")
	if want := "API Error: 400 the fake API refuses this request"; data.MessageTail != want {
		t.Errorf("MessageTail = %q, want %q", data.MessageTail, want)
	}
}

func TestParseHookStopFailureFallsBackToTheErrorFields(t *testing.T) {
	for stdin, want := range map[string]string{
		`{"error":"rate_limit","error_details":"429 Too Many Requests"}`: "429 Too Many Requests",
		`{"error":"server_error"}`:                                       "server_error",
	} {
		data, err := claudeCode{}.ParseHook(harness.HookStopFailure, []byte(stdin))
		if err != nil {
			t.Fatal(err)
		}
		if data.MessageTail != want {
			t.Errorf("ParseHook(%s).MessageTail = %q, want %q", stdin, data.MessageTail, want)
		}
	}
}

func TestParseHookTurnStartKeepsTheTurnID(t *testing.T) {
	for name, want := range map[string]string{
		"prompt-submit-turn.json":             "93a924de",
		"prompt-submit-queued.json":           "93a924de",
		"prompt-submit-before-interrupt.json": "9c0158b3",
		"prompt-submit-after-interrupt.json":  "51ef5461",

		"prompt-submit-before-stream-interrupt.json": "e2615995",
		"prompt-submit-after-stream-interrupt.json":  "18409301",
		"prompt-submit-before-dialog-interrupt.json": "834593e2",
		"prompt-submit-after-dialog-interrupt.json":  "0efc97b3",
	} {
		data := parseCapture(t, harness.HookTurnStart, name)
		if !strings.HasPrefix(data.TurnID, want) {
			t.Errorf("%s: TurnID = %q, want the prefix %q", name, data.TurnID, want)
		}
	}
}
