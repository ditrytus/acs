// Package claudecode implements [harness.Harness] for Claude Code, the only
// coding-agent harness ACS supports today. It knows Claude Code's flags, its
// permission-mode vocabulary, and how to detect one of its sessions from the
// environment. Importing this package registers it as the default harness.
package claudecode

import (
	"bufio"
	"bytes"
	"cmp"
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/ditrytus/acs/internal/frontmatter"
	"github.com/ditrytus/acs/internal/harness"
	"github.com/ditrytus/acs/internal/promptkind"
)

// Name is the harness name that this package registers.
const Name = "claude-code"

// permissionModes lists the permission modes that claude accepts.
var permissionModes = []string{"acceptEdits", "auto", "bypassPermissions", "dontAsk", "manual", "plan"}

// defaultPermissionMode is the permission mode that Launch uses when the
// caller does not choose one. A spawned session is not fully unattended: it
// can still escalate to the coordinator, or use `acs ask` as a last resort,
// the same as any Claude Code session. bypassPermissions skips every check
// regardless, which is too permissive for a session nobody is watching by
// default; auto keeps the checks, and only biases the session toward
// continuing instead of stopping to ask.
const defaultPermissionMode = "auto"

// removedTools are the tool names [claudeCode.Launch] always removes from a
// task session, so that the only way it can ask a human anything is `acs
// ask`, which the board shows: a question put to AskUserQuestion instead
// opens a dialog in the session's own window, where the board shows nothing
// and the task looks like it is merely in progress.
var removedTools = []string{"AskUserQuestion"}

// claudeCode implements [harness.Harness] for Claude Code.
type claudeCode struct{}

// New returns the [harness.Harness] for Claude Code.
func New() harness.Harness { return claudeCode{} }

func init() {
	harness.SetDefault(Name, New())
}

// Name returns "claude-code".
func (claudeCode) Name() string { return Name }

// Launch returns the argv that runs claude with plan's flags and initial
// message. It adds a --disallowedTools flag for [removedTools], so the
// in-window question tool is never available to the session, unless
// plan.KeepQuestionTool is true: the session's own agent type sets
// questions: window, and keeps it instead.
func (claudeCode) Launch(plan harness.LaunchPlan) ([]harness.Arg, error) {
	return claudeArgv(plan, "")
}

// Resume returns the argv that runs claude with a --resume flag for
// sessionID, otherwise identical to [claudeCode.Launch]'s own flags:
// Claude Code continues sessionID's own conversation instead of starting
// a new one. It always succeeds: Claude Code always accepts --resume, so
// Resume never returns [harness.ErrResumeNotSupported].
func (claudeCode) Resume(plan harness.LaunchPlan, sessionID string) ([]harness.Arg, error) {
	return claudeArgv(plan, sessionID)
}

// claudeArgv is [claudeCode.Launch]'s and [claudeCode.Resume]'s shared
// worker. resumeID is "" for a fresh session; otherwise it adds a
// --resume flag right after --name, the session Resume continues.
func claudeArgv(plan harness.LaunchPlan, resumeID string) ([]harness.Arg, error) {
	lit := func(s string) harness.Arg { return harness.Arg{Value: s, Literal: true} }
	val := func(s string) harness.Arg { return harness.Arg{Value: s} }

	argv := []harness.Arg{lit("claude"), lit("--name"), val(plan.SessionName)}
	if resumeID != "" {
		argv = append(argv, lit("--resume"), val(resumeID))
	}
	if plan.Model != "" {
		argv = append(argv, lit("--model"), val(plan.Model))
	}
	argv = append(argv, lit("--permission-mode"), val(plan.PermissionMode))
	if !plan.KeepQuestionTool {
		argv = append(argv, lit("--disallowedTools"), val(strings.Join(removedTools, ",")))
	}
	argv = append(argv, lit("--append-system-prompt-file"), val(plan.PromptFile))
	if plan.Message != "" {
		argv = append(argv, val(plan.Message))
	}
	return argv, nil
}

// FindProcess returns the nearest ancestor whose program is claude, or node
// running a claude script.
func (claudeCode) FindProcess(ancestors []harness.Process) (int, bool) {
	for _, a := range ancestors {
		if _, ok := claudeArgs(a.Args); ok {
			return a.PID, true
		}
	}
	return 0, false
}

// IsSessionProcess reports whether proc is a claude process whose arguments
// carry --name with exactly name.
func (claudeCode) IsSessionProcess(proc harness.Process, name string) bool {
	args, ok := claudeArgs(proc.Args)
	if !ok || name == "" {
		return false
	}
	for i, f := range args {
		if f == "--name="+name || (f == "--name" && i+1 < len(args) && args[i+1] == name) {
			return true
		}
	}
	return false
}

// claudeArgs returns the arguments after the program of a command line that
// runs claude, directly or as a node script. ok is false for any other
// command line.
func claudeArgs(command string) (args []string, ok bool) {
	fields := strings.Fields(command)
	if len(fields) == 0 {
		return nil, false
	}
	prog := filepath.Base(fields[0])
	if prog == "claude" {
		return fields[1:], true
	}
	if prog == "node" && len(fields) > 1 && filepath.Base(fields[1]) == "claude" {
		return fields[2:], true
	}
	return nil, false
}

// HasQuestionTool reports true: Claude Code always has an in-window
// question tool, [removedTools].
func (claudeCode) HasQuestionTool() bool { return true }

// promptSections embeds this harness's own contribution to a composed
// prompt, two files per [promptkind.Kind] — one for a session that loses
// the in-window question tool, one for a session that keeps it — what is
// true of Claude Code and not of ACS itself.
//
//go:embed prompt_coordinator.md prompt_task.md prompt_project.md
//go:embed prompt_coordinator_window.md prompt_task_window.md prompt_project_window.md
var promptSections embed.FS

// promptSectionFiles maps a [promptkind.Kind] to its file in
// [promptSections], for a session whose in-window question tool Launch
// removes.
var promptSectionFiles = map[promptkind.Kind]string{
	promptkind.Coordinator:  "prompt_coordinator.md",
	promptkind.TaskAgent:    "prompt_task.md",
	promptkind.ProjectAgent: "prompt_project.md",
}

// promptSectionFilesWindow is [promptSectionFiles]'s counterpart for a
// session whose agent type sets questions: window: Launch keeps its
// in-window question tool instead of removing it.
var promptSectionFilesWindow = map[promptkind.Kind]string{
	promptkind.Coordinator:  "prompt_coordinator_window.md",
	promptkind.TaskAgent:    "prompt_task_window.md",
	promptkind.ProjectAgent: "prompt_project_window.md",
}

// PromptSection returns this harness's own prompt section for kind: how to
// message and list sessions, how to keep a command running in the
// background, and whether the session keeps or loses its in-window
// question tool — keepQuestionTool selects which of
// [promptSectionFiles] and [promptSectionFilesWindow] it reads from — with
// its own leading frontmatter block removed (see [frontmatter.Strip]).
func (claudeCode) PromptSection(kind promptkind.Kind, keepQuestionTool bool) (string, error) {
	files := promptSectionFiles
	if keepQuestionTool {
		files = promptSectionFilesWindow
	}
	name, ok := files[kind]
	if !ok {
		return "", fmt.Errorf("prompt section: kind %q is not known", kind)
	}
	return readSection(promptSections, name)
}

// readSection reads name from fsys and removes its own leading
// frontmatter block: the same rule
// [github.com/ditrytus/acs/internal/profile.ReadProse] applies to a prose
// file on disk or in the built-in root, so that one reader — not two
// reimplementations of the same rule — serves every source a composed
// prompt draws from.
func readSection(fsys fs.ReadFileFS, name string) (string, error) {
	data, err := fsys.ReadFile(name)
	if err != nil {
		return "", err
	}
	text, err := frontmatter.Strip(string(data))
	if err != nil {
		return "", fmt.Errorf("%s: %w", name, err)
	}
	return text, nil
}

// compactAtEnvVar is the environment variable that lowers Claude Code's own
// auto-compact threshold below its default, confirmed against the installed
// version by a throwaway session (see ACS-80's pull request description):
// with it set low, the session's own SessionStart hook reported source
// "compact" far earlier than an ordinary session ever fills its context.
// Claude Code documents it as one that can only lower the threshold, never
// raise it past the built-in default.
const compactAtEnvVar = "CLAUDE_AUTOCOMPACT_PCT_OVERRIDE"

// CompactAtEnv returns [compactAtEnvVar] and at itself, formatted as a
// plain decimal string, and true: Claude Code always has this control.
func (claudeCode) CompactAtEnv(at int) (name, value string, ok bool) {
	return compactAtEnvVar, strconv.Itoa(at), true
}

// ValidateModel always accepts model: claude accepts any model name or
// alias, including the empty string.
func (claudeCode) ValidateModel(string) error { return nil }

// PermissionModes lists the permission modes that claude accepts.
func (claudeCode) PermissionModes() []string {
	return slices.Clone(permissionModes)
}

// DefaultPermissionMode returns "auto". See [defaultPermissionMode].
func (claudeCode) DefaultPermissionMode() string { return defaultPermissionMode }

// ValidatePermissionMode reports whether mode is one of the modes
// [claudeCode.PermissionModes] lists.
func (claudeCode) ValidatePermissionMode(mode string) error {
	if !slices.Contains(permissionModes, mode) {
		return fmt.Errorf("permission mode %q is not known (known: %s)", mode, strings.Join(permissionModes, ", "))
	}
	return nil
}

// envClaudeCode and envSessionID are the two environment variables
// [claudeCode.DetectSession] reads.
const (
	envClaudeCode = "CLAUDECODE"
	envSessionID  = "CLAUDE_CODE_SESSION_ID"
)

// envEntrypoint is set alongside [envClaudeCode] and [envSessionID] in
// every real Claude Code shell, including this repository's own agent
// sessions, even though DetectSession does not read it.
const envEntrypoint = "CLAUDE_CODE_ENTRYPOINT"

// SessionEnvVars lists every environment variable a real Claude Code shell
// sets to identify one of its own sessions, whether or not [DetectSession]
// reads it. A test that wants a clean environment clears these by name,
// not by hand.
var SessionEnvVars = []string{envClaudeCode, envSessionID, envEntrypoint}

// DetectSession reports whether CLAUDECODE is set in the environment that
// getenv reads, and CLAUDE_CODE_SESSION_ID if so. Claude Code sets
// CLAUDECODE in the shells of its agents.
func (claudeCode) DetectSession(getenv func(string) string) (string, bool) {
	if getenv(envClaudeCode) == "" {
		return "", false
	}
	return getenv(envSessionID), true
}

// hookDirs maps acs's own hook kinds to Claude Code's own hook event names.
// Those names are also the drop-in sub-directory that its dispatcher runs
// for each one, under both the install directory and a project's own hooks
// directory: for example "SessionStart" names SessionStart.d in each.
var hookDirs = map[harness.HookKind]string{
	harness.HookSessionStart: "SessionStart",
	harness.HookTurnStart:    "UserPromptSubmit",
	harness.HookStop:         "Stop",
	harness.HookSessionEnd:   "SessionEnd",
	harness.HookWaiting:      "Notification",
	harness.HookToolUse:      "PostToolUse",

	harness.HookPermissionRequest: "PermissionRequest",
	harness.HookToolStart:         "PreToolUse",
	harness.HookToolFailure:       "PostToolUseFailure",
	harness.HookStopFailure:       "StopFailure",
}

// hookScriptName is the file that [claudeCode.HookScript] writes its content
// under, in every event directory.
const hookScriptName = "50-acs.sh"

// hookMarker appears as a comment in every script [claudeCode.HookScript]
// returns, so that [claudeCode.IsHookScript] can tell an acs-managed
// drop-in from a foreign file at the same path.
const hookMarker = "managed by acs hooks install"

//go:embed hook.sh.tmpl
var hookScriptTemplate string

// HookDir returns the Claude Code hook event name for kind: the name of its
// dispatcher's own drop-in directory.
func (claudeCode) HookDir(kind harness.HookKind) (string, error) {
	dir, ok := hookDirs[kind]
	if !ok {
		return "", fmt.Errorf("hook kind %q is not known", kind)
	}
	return dir, nil
}

// HookScriptName returns "50-acs.sh". See [hookScriptName].
func (claudeCode) HookScriptName() string { return hookScriptName }

// DefaultHookDir returns ~/.claude/local/hooks, the drop-in directory of the
// existing Claude Code hook dispatcher.
func (claudeCode) DefaultHookDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".claude", "local", "hooks"), nil
}

// HookScript renders the drop-in script for kind from [hookScriptTemplate]:
// it always runs `acs hook KIND`, whatever the environment, and always
// exits 0. `acs hook` itself, not this script, decides whether it has
// enough to act on — the environment, or a session record that a session
// with its own environment already wrote — and stays quiet with neither.
func (claudeCode) HookScript(kind harness.HookKind) ([]byte, error) {
	if _, ok := hookDirs[kind]; !ok {
		return nil, fmt.Errorf("hook kind %q is not known", kind)
	}
	script := strings.ReplaceAll(hookScriptTemplate, "__EVENT__", string(kind))
	return []byte(script), nil
}

// IsHookScript reports whether data contains [hookMarker], the comment that
// every script [claudeCode.HookScript] returns carries.
func (claudeCode) IsHookScript(data []byte) bool {
	return bytes.Contains(data, []byte(hookMarker))
}

// claudeHookInput is the JSON that Claude Code gives a hook command on
// standard input. Fields absent from a given hook event are left zero.
type claudeHookInput struct {
	SessionID            string `json:"session_id"`
	Cwd                  string `json:"cwd"`
	TranscriptPath       string `json:"transcript_path"`
	Reason               string `json:"reason"`
	LastAssistantMessage string `json:"last_assistant_message"`
	Message              string `json:"message"`
	NotificationType     string `json:"notification_type"`
	Source               string `json:"source"`
	Prompt               string `json:"prompt"`
	ToolName             string `json:"tool_name"`
	ToolUseID            string `json:"tool_use_id"`
	PromptID             string `json:"prompt_id"`
	AgentID              string `json:"agent_id"`
	ToolInput            struct {
		Command any `json:"command"`
	} `json:"tool_input"`
	Error        string `json:"error"`
	ErrorDetails string `json:"error_details"`

	// The two lists stay raw, so that a form that [backgroundWork] cannot
	// read does not fail the whole hook.
	BackgroundTasks json.RawMessage `json:"background_tasks"`
	SessionCrons    json.RawMessage `json:"session_crons"`
}

// workKinds maps the type of an entry of the Stop input's background_tasks to
// a [harness.WorkKind]. Any other type is [harness.WorkOther].
var workKinds = map[string]harness.WorkKind{
	"shell":    harness.WorkCommand,
	"monitor":  harness.WorkMonitor,
	"subagent": harness.WorkSubagent,
}

// backgroundWork returns the work that in lists in background_tasks and
// session_crons. reported is true only when both fields are lists: with one
// of them missing or of another form, the work can be more than what is
// listed. An entry that cannot be read is [harness.WorkOther].
func backgroundWork(in claudeHookInput) (work []harness.BackgroundWork, reported bool) {
	tasks, tasksListed := entries(in.BackgroundTasks)
	crons, cronsListed := entries(in.SessionCrons)
	if !tasksListed || !cronsListed {
		return nil, false
	}
	for _, raw := range tasks {
		var task struct {
			ID          string `json:"id"`
			Type        string `json:"type"`
			Command     string `json:"command"`
			Description string `json:"description"`
		}
		if json.Unmarshal(raw, &task) != nil {
			work = append(work, harness.BackgroundWork{Kind: harness.WorkOther, ID: harness.ShortText(task.ID)})
			continue
		}
		work = append(work, harness.BackgroundWork{
			Kind: cmp.Or(workKinds[task.Type], harness.WorkOther),
			ID:   harness.ShortText(task.ID),
			Text: harness.ShortText(cmp.Or(task.Command, task.Description)),
		})
	}
	for _, raw := range crons {
		var cron struct {
			ID       string `json:"id"`
			Schedule string `json:"schedule"`
			Prompt   string `json:"prompt"`
		}
		if json.Unmarshal(raw, &cron) != nil {
			work = append(work, harness.BackgroundWork{Kind: harness.WorkOther, ID: harness.ShortText(cron.ID)})
			continue
		}
		work = append(work, harness.BackgroundWork{
			Kind:     harness.WorkScheduled,
			ID:       harness.ShortText(cron.ID),
			Text:     harness.ShortText(cron.Prompt),
			Schedule: harness.ShortText(cron.Schedule),
		})
	}
	return work, true
}

// entries returns the entries of the JSON list raw. ok is false when raw is
// absent, null or not a list.
func entries(raw json.RawMessage) (list []json.RawMessage, ok bool) {
	err := json.Unmarshal(raw, &list)
	return list, err == nil && list != nil
}

// startReasons maps Claude Code's own SessionStart source values to
// [harness.StartReason]. "startup", "resume" and "compact" were confirmed
// by a real capture (a headless `claude -p --resume` run through `/compact`:
// testdata/session-start-resume.json, testdata/session-start-compact.json,
// and sessionStartPayload's own "startup" below); "clear" and "fork" are
// documented in Claude Code's own hooks reference but were not captured for
// real. A fork keeps the conversation it forked from, the same staleness
// risk a resume carries, so it maps the same way; "clear" gets its own
// [harness.StartCleared], not [harness.StartNew]: a cleared session keeps
// the system prompt of its first start (nothing re-reads
// --append-system-prompt-file), but has lost every word of the conversation
// that told it about a prompt change since, so it is the compaction case,
// only with no summary left at all.
var startReasons = map[string]harness.StartReason{
	"startup": harness.StartNew,
	"resume":  harness.StartResumed,
	"fork":    harness.StartResumed,
	"compact": harness.StartCompacted,
	"clear":   harness.StartCleared,
}

// notificationTypeNeedsHuman is the Notification hook's own notification_type
// that means a session waits for a human in its own window: a permission
// prompt, confirmed by capturing a real Claude Code Notification payload. The
// other kind seen so far, "idle_prompt" (the session simply finished a turn
// and nothing has come in for it since), is not this: it fires after every
// ordinary end of turn a human has not yet responded to, which
// [harness.HookStop] already reports, so treating it as a wait too would
// flood the board with a mark that is not the silent, stuck moment ACS-38
// means to catch. A notification_type ParseHook has not seen is filtered the
// same way, on the same reasoning: unrecognized is not known to need a human.
const notificationTypeNeedsHuman = "permission_prompt"

// dialogWaitKinds names the tools whose PermissionRequest opens a dialog that
// is not a permission prompt.
var dialogWaitKinds = map[string]harness.WaitKind{
	"ExitPlanMode":    harness.WaitPlan,
	"AskUserQuestion": harness.WaitQuestion,
}

// shellTools names the tools of Claude Code that run the command field of
// their input in a shell.
var shellTools = map[string]bool{"Bash": true, "Monitor": true}

// The marks of a prompt that Claude Code makes when background work of the
// session reports back. Claude Code does not document them: they were
// measured in version 2.1.336. A background command and a monitor give a task
// notification. A background subagent gives an agent message whose next line
// starts with the hand-back mark. A message of another session is also an
// agent message, and the adapter cannot tell it from a hand-back in another
// form, so an agent message with no hand-back mark is not placed.
const (
	taskNotificationMark = "<task-notification>"
	agentMessageMark     = `<agent-message from="`
	handBackMark         = "[Subagent hand-back]"
)

// turnOrigin returns [harness.OriginBackground] for a prompt that starts with
// a measured mark, and [harness.OriginUnknown] for every other one: a typed
// prompt and a scheduled one look the same.
func turnOrigin(prompt string) harness.TurnOrigin {
	if strings.HasPrefix(prompt, taskNotificationMark) {
		return harness.OriginBackground
	}
	if first, rest, _ := strings.Cut(prompt, "\n"); strings.HasPrefix(first, agentMessageMark) && strings.HasPrefix(rest, handBackMark) {
		return harness.OriginBackground
	}
	return harness.OriginUnknown
}

// ParseHook decodes the JSON that Claude Code's SessionStart, UserPromptSubmit,
// PreToolUse, PostToolUse, PostToolUseFailure, Stop, StopFailure, SessionEnd,
// Notification or PermissionRequest hook gives on standard input.
//
// For [harness.HookSessionStart], StartReason comes from the hook input's
// own source field, through [startReasons]; a source ParseHook does not
// recognize leaves StartReason at its zero value, which [harness.HookData]'s
// own doc treats the same as [harness.StartNew].
//
// For [harness.HookTurnStart], Prompt is the first line of the hook input's
// own prompt field, cut by [harness.FirstLine], and TurnID is its prompt_id
// field. A prompt queued during a turn has the prompt_id of that turn, and a
// prompt after an interrupt has a new one
// (testdata/prompt-submit-*.json). Origin comes from the first bytes of the
// prompt, through [turnOrigin].
//
// For [harness.HookStopFailure], MessageTail is the hook input's own
// last_assistant_message field, the error as the session shows it. With no
// such field it is error_details, and then error.
//
// For [harness.HookToolStart], [harness.HookToolUse] and
// [harness.HookToolFailure], ToolName and ToolUseID are the hook input's own
// tool_name and tool_use_id fields, and SubagentID is its agent_id field, which
// the input has when a subagent makes the call (measured in version 2.1.336).
// For [harness.HookToolStart] of a tool in [shellTools], Command is the command
// field of tool_input.
//
// For [harness.HookPermissionRequest], ToolName is the same field, and
// WaitKind is [harness.WaitPlan] for ExitPlanMode, [harness.WaitQuestion] for
// AskUserQuestion and [harness.WaitPermission] for any other tool. An input
// with no tool_name leaves WaitKind empty.
//
// For [harness.HookStop] and [harness.HookStopFailure], Background comes from
// the hook input's own background_tasks and session_crons lists, and
// BackgroundReported is true when the input holds both.
//
// For [harness.HookStop], the last assistant message comes from the hook
// input's own last_assistant_message field, confirmed present by capturing a
// real Claude Code Stop hook's payload. If a future or older Claude Code
// build ever omits it, ParseHook falls back to the last assistant entry in
// the transcript file at transcript_path, and leaves the field empty if
// that, too, is unavailable.
//
// For [harness.HookWaiting], ParseHook sets WaitMessage from the hook
// input's own message field, but only when notification_type is
// [notificationTypeNeedsHuman]; otherwise it leaves WaitMessage empty, which
// tells [harness.HookData]'s caller to record nothing.
func (claudeCode) ParseHook(kind harness.HookKind, stdin []byte) (harness.HookData, error) {
	var in claudeHookInput
	if err := json.Unmarshal(stdin, &in); err != nil {
		return harness.HookData{}, fmt.Errorf("decoding the hook input: %w", err)
	}
	data := harness.HookData{SessionID: in.SessionID, Cwd: in.Cwd}
	switch kind {
	case harness.HookSessionStart:
		data.StartReason = startReasons[in.Source]
	case harness.HookSessionEnd:
		data.Reason = in.Reason
	case harness.HookTurnStart:
		data.Prompt = harness.FirstLine(in.Prompt)
		data.TurnID = in.PromptID
		data.Origin = turnOrigin(in.Prompt)
	case harness.HookToolStart, harness.HookToolUse, harness.HookToolFailure:
		data.ToolName, data.ToolUseID, data.SubagentID = in.ToolName, in.ToolUseID, in.AgentID
		if kind == harness.HookToolStart && shellTools[in.ToolName] {
			data.Command, _ = in.ToolInput.Command.(string)
		}
	case harness.HookPermissionRequest:
		data.ToolName = in.ToolName
		if in.ToolName != "" {
			data.WaitKind = cmp.Or(dialogWaitKinds[in.ToolName], harness.WaitPermission)
		}
	case harness.HookStop:
		data.Background, data.BackgroundReported = backgroundWork(in)
		data.MessageTail = in.LastAssistantMessage
		if data.MessageTail == "" && in.TranscriptPath != "" {
			if msg, err := lastAssistantMessage(in.TranscriptPath); err == nil {
				data.MessageTail = msg
			}
		}
	case harness.HookStopFailure:
		data.Background, data.BackgroundReported = backgroundWork(in)
		data.MessageTail = cmp.Or(in.LastAssistantMessage, in.ErrorDetails, in.Error)
	case harness.HookWaiting:
		if in.NotificationType == notificationTypeNeedsHuman {
			data.WaitMessage = in.Message
		}
	}
	return data, nil
}

// stopHookContinuation is the subset of the Stop hook's own JSON input that
// [claudeCode.RefuseStop] reads: whether this stop already follows an
// earlier refusal on the same turn, confirmed by capturing a real payload
// from a Stop hook that exited 2 and the payload of the Stop hook that
// followed it (testdata/stop-hook-input.json and
// testdata/stop-hook-input-continuation.json). RefuseStop reports the flag
// back as continuation, for the caller's own bookkeeping; it does not
// change what RefuseStop writes.
type stopHookContinuation struct {
	StopHookActive bool `json:"stop_hook_active"`
}

// stopDecision is the JSON that [claudeCode.RefuseStop] writes to its own
// standard output to refuse a Stop hook: confirmed, against a real session,
// that Claude Code then continues the turn and acts on Reason as its next
// input.
type stopDecision struct {
	Decision string `json:"decision"`
	Reason   string `json:"reason"`
}

// RefuseStop returns the JSON that Claude Code's Stop hook reads as a block
// decision, with reason as its own text. It writes this every time it is
// asked, including when stdin's own stop_hook_active is already true: the
// caller owns the decision of when a session has refused enough, from its
// own bookkeeping, not this harness.
func (claudeCode) RefuseStop(stdin []byte, reason string) ([]byte, bool, error) {
	var in stopHookContinuation
	if err := json.Unmarshal(stdin, &in); err != nil {
		return nil, false, fmt.Errorf("decoding the Stop hook input: %w", err)
	}
	output, err := json.Marshal(stopDecision{Decision: "block", Reason: reason})
	if err != nil {
		return nil, false, err
	}
	return output, in.StopHookActive, nil
}

// toolDecision is the JSON that a PreToolUse hook writes to decide a tool
// call, in the form of Claude Code's hooks reference.
type toolDecision struct {
	HookSpecificOutput struct {
		HookEventName            string `json:"hookEventName"`
		PermissionDecision       string `json:"permissionDecision"`
		PermissionDecisionReason string `json:"permissionDecisionReason"`
	} `json:"hookSpecificOutput"`
}

// RefuseToolCall returns the JSON that denies the call of a PreToolUse hook.
// Claude Code gives reason to the agent.
func (claudeCode) RefuseToolCall(reason string) ([]byte, error) {
	var d toolDecision
	d.HookSpecificOutput.HookEventName = hookDirs[harness.HookToolStart]
	d.HookSpecificOutput.PermissionDecision = "deny"
	d.HookSpecificOutput.PermissionDecisionReason = reason
	return json.Marshal(d)
}

// transcriptEntry is one line of a Claude Code transcript file: a JSONL
// file where each line is either an assistant or a user turn. An assistant
// turn's content is an array of blocks; only "text" blocks hold the
// message's own words, alongside blocks such as "tool_use" and "thinking".
type transcriptEntry struct {
	Type    string `json:"type"`
	Message struct {
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
	} `json:"message"`
}

// lastAssistantMessage returns the text of the last assistant turn in the
// transcript file at path, read from its own "text" content blocks.
func lastAssistantMessage(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()

	var last string
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 10*1024*1024)
	for sc.Scan() {
		var e transcriptEntry
		if err := json.Unmarshal(sc.Bytes(), &e); err != nil || e.Type != "assistant" {
			continue
		}
		var texts []string
		for _, c := range e.Message.Content {
			if c.Type == "text" && c.Text != "" {
				texts = append(texts, c.Text)
			}
		}
		if len(texts) > 0 {
			last = strings.Join(texts, "\n")
		}
	}
	return last, sc.Err()
}
