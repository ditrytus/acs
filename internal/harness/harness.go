// Package harness abstracts the program that runs an agent session: the
// coding-agent program itself, as opposed to the backend, which is where the
// session's window opens. Any harness can run in any backend.
//
// A [Harness] builds the argv that launches a session, validates the model
// and permission-mode vocabulary a profile can use, and detects whether the
// current process runs inside one of its sessions. A harness implementation
// lives in its own package and registers itself with [Register] or
// [SetDefault]; a profile then selects a harness by the name it registered
// under.
package harness

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"unicode"

	"github.com/ditrytus/acs/internal/promptkind"
)

// A LaunchPlan is what [Harness.Launch] needs to build the command line that
// starts a session. The caller writes the launcher script, exports the
// session's environment, and quotes each word before writing it into the
// script; Launch returns only the argv.
type LaunchPlan struct {
	SessionName      string
	Title            string
	Cwd              string
	Model            string
	PermissionMode   string
	PromptFile       string
	Message          string
	KeepQuestionTool bool // true for an agent type whose Questions is "window"; see [Harness.HasQuestionTool]
}

// An Arg is one word of the argv that [Harness.Launch] returns. Literal is
// true for a word that is always safe to write into a shell script as-is,
// such as a flag name or the program name; otherwise the word is a value
// that the caller must quote before writing it.
type Arg struct {
	Value   string
	Literal bool
}

// A HookKind names one of the nine moments that `acs hook` handles: a session
// starting, a turn starting, a turn finishing, a session ending, a session
// waiting for a human in its own window, a session starting a tool, a session
// using a tool, a tool of a session ending with an error, or a session opening
// a dialog that asks a human about a tool call. The engine defines what each
// one means and what it writes; a harness maps its own hook events onto them.
type HookKind string

// The ten hook kinds that `acs hook` accepts.
const (
	HookSessionStart HookKind = "session-start"
	HookTurnStart    HookKind = "turn-start"
	HookStop         HookKind = "stop"
	HookSessionEnd   HookKind = "session-end"
	HookWaiting      HookKind = "waiting"
	HookToolUse      HookKind = "tool-use"

	HookPermissionRequest HookKind = "permission-request"
	HookToolStart         HookKind = "tool-start"
	HookToolFailure       HookKind = "tool-failure" // a tool that ends with an error
	HookStopFailure       HookKind = "stop-failure" // a turn that ends with an error
)

// A WaitKind names what a session waits for when a dialog opens in its own
// window, in the engine's own vocabulary.
type WaitKind string

// The kinds of wait that a [HookPermissionRequest] hook reports.
const (
	WaitPermission WaitKind = "permission" // a permission to use a tool
	WaitPlan       WaitKind = "plan"       // the approval of a plan
	WaitQuestion   WaitKind = "question"   // an answer to the session's own question
)

// PromptMax is the most characters of a turn's prompt that [HookData.Prompt]
// keeps.
const PromptMax = 120

// FirstLine returns the first line of prompt, cut to [PromptMax] characters
// on a character boundary. A harness's ParseHook uses it to fill
// [HookData.Prompt].
func FirstLine(prompt string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(prompt), "\n")
	return cutRunes(strings.TrimSpace(line), PromptMax)
}

// cutRunes returns the first n characters of s.
func cutRunes(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}

// HookKinds returns the ten hook kinds, in the order that `acs hooks
// install` uses.
func HookKinds() []HookKind {
	return []HookKind{HookSessionStart, HookTurnStart, HookStop, HookSessionEnd, HookWaiting, HookToolUse, HookPermissionRequest, HookToolStart, HookToolFailure, HookStopFailure}
}

// A WorkKind names the kind of one piece of background work, in the engine's
// own vocabulary.
type WorkKind string

// The kinds of work that a [BackgroundWork] can have. [WorkOther] is work of
// a kind that the harness's own [Harness.ParseHook] does not know.
const (
	WorkCommand   WorkKind = "command"   // a command that runs in the background
	WorkMonitor   WorkKind = "monitor"   // a command whose output comes back to the session
	WorkSubagent  WorkKind = "subagent"  // an agent that the session started
	WorkScheduled WorkKind = "scheduled" // a prompt that the session gets later
	WorkOther     WorkKind = "other"
)

// BackgroundWork is one piece of work that a session leaves running, or
// scheduled, when its turn ends. A harness's ParseHook passes each string of
// it through [ShortText]. Text is the command or the prompt, or the
// harness's own description of work that has neither.
// Schedule is set only for [WorkScheduled]: its time or rule, in the
// harness's own notation, empty when the harness gives none.
type BackgroundWork struct {
	Kind     WorkKind `json:"kind" yaml:"kind"`
	ID       string   `json:"id,omitempty" yaml:"id,omitempty"`
	Text     string   `json:"text,omitempty" yaml:"text,omitempty"`
	Schedule string   `json:"schedule,omitempty" yaml:"schedule,omitempty"`
}

// WorkTextMax is the most characters of a string of a [BackgroundWork], the
// same as of a turn's prompt.
const WorkTextMax = PromptMax

// ShortText returns text on one line that is safe to print: each run of white
// space and control characters is one space, and the line is cut to
// [WorkTextMax] characters on a character boundary.
func ShortText(text string) string {
	words := strings.FieldsFunc(text, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) })
	return cutRunes(strings.Join(words, " "), WorkTextMax)
}

// HookData is what the engine needs from one hook invocation, decoded from a
// harness's own hook input. Reason is set only for [HookSessionEnd];
// MessageTail only for [HookStop], as the last message of the session, and
// [HookStopFailure], as the harness's own text for the error; Prompt only for
// [HookTurnStart], as the first line of the prompt that began the turn, at
// most [PromptMax] characters. TurnID is set only for [HookTurnStart], as the
// harness's own ID of the turn that the prompt belongs to: a prompt queued
// during a turn carries the ID of that turn. A harness with no such ID leaves
// it empty. ToolName is set only for [HookToolStart], [HookToolUse],
// [HookToolFailure] and [HookPermissionRequest], as the harness's own name
// for the tool that the session starts, used or asks about. ToolUseID is set
// only for [HookToolStart], [HookToolUse] and [HookToolFailure], as the
// harness's own ID of that call; a harness with no such ID leaves it empty.
// Command is set only for [HookToolStart], and only when the tool is a shell:
// the text of the command that it is about to run.
// WaitKind is set only for [HookPermissionRequest]: an empty WaitKind tells
// the engine to record nothing. WaitMessage is set only for [HookWaiting],
// and only when the harness's own notification means that the session needs
// a human: an empty WaitMessage tells the engine to record nothing, because
// the harness classified the notification as not that. StartReason is set
// only for [HookSessionStart], and empty, the zero value, for a harness that
// reports a source [Harness.ParseHook] does not recognize: the engine treats
// that the same as [StartNew], since printing nothing is the safe default
// for a reason it cannot place.
//
// Origin is set only for [HookTurnStart]. An empty Origin says the same as
// [OriginUnknown].
//
// SubagentID is set only for [HookToolStart], [HookToolUse] and
// [HookToolFailure], when an agent that the session started makes the call and
// not the session itself: the harness's own ID of that agent. It is the ID of
// the [WorkSubagent] work in Background. A harness that does not tell the two
// apart leaves it empty, which therefore means "not known", not "the session
// itself".
//
// BackgroundReported and Background are set only for [HookStop] and
// [HookStopFailure]. BackgroundReported is true when the hook input says what
// background work the session has, and Background then lists it; an empty
// list means that there is none. A harness that does not say leaves
// BackgroundReported false: the work is not known.
type HookData struct {
	SessionID   string
	Cwd         string
	Reason      string
	MessageTail string
	Prompt      string
	TurnID      string
	ToolName    string
	ToolUseID   string
	SubagentID  string
	Command     string
	WaitMessage string
	WaitKind    WaitKind
	StartReason StartReason

	Origin TurnOrigin

	BackgroundReported bool
	Background         []BackgroundWork
}

// A TurnOrigin says what gave a session the prompt that started a turn.
type TurnOrigin string

// The origins of a turn. [OriginHuman] is a prompt from a human or from
// another session. [OriginBackground] is a prompt that the harness made
// because the session's own background work reported back. [OriginUnknown] is
// every prompt that the harness cannot place.
const (
	OriginHuman      TurnOrigin = "human"
	OriginBackground TurnOrigin = "background"
	OriginUnknown    TurnOrigin = "unknown"
)

// A StartReason names why a [HookSessionStart] hook fired, in the engine's
// own vocabulary; a harness's [Harness.ParseHook] maps its own source names
// onto it. The engine only cares whether a session's own conversation
// continues one it already had: [StartNew] never does, so nothing that
// session read earlier can be stale, and the engine prints nothing for it,
// as always; the other three do, each in a different way that a session's
// next context needs to be told apart: [StartResumed] keeps every word of
// what it read; [StartCompacted] keeps only the harness's own summary of it;
// [StartCleared] keeps none of it at all, only the system prompt it started
// with.
type StartReason string

// The four reasons a [HookSessionStart] hook can report.
const (
	StartNew       StartReason = "new"
	StartResumed   StartReason = "resumed"
	StartCompacted StartReason = "compacted"
	StartCleared   StartReason = "cleared"
)

// A Harness is the program that runs an agent session, hidden behind the
// operations the engine performs on it.
type Harness interface {
	// Name returns the name this harness is registered under.
	Name() string
	// Launch returns the argv that starts the session that plan describes.
	Launch(plan LaunchPlan) ([]Arg, error)
	// Resume returns the argv that continues the session identified by
	// sessionID under plan, in place of starting a wholly new one:
	// [Project.Start]'s own way to bring back a session whose window is
	// gone but whose harness-level conversation still exists. sessionID
	// is never empty. Resume returns [ErrResumeNotSupported] for a
	// harness that has no way to resume a session at all.
	Resume(plan LaunchPlan, sessionID string) ([]Arg, error)
	// ValidateModel reports whether model is a name this harness accepts.
	// An empty model is always valid.
	ValidateModel(model string) error
	// PermissionModes lists the permission modes this harness accepts.
	PermissionModes() []string
	// DefaultPermissionMode returns the permission mode that Launch uses
	// when the caller chooses none.
	DefaultPermissionMode() string
	// ValidatePermissionMode reports whether mode is one of the modes
	// [Harness.PermissionModes] lists.
	ValidatePermissionMode(mode string) error
	// DetectSession reports whether the environment that getenv reads
	// belongs to a session of this harness, and that session's ID.
	DetectSession(getenv func(string) string) (sessionID string, found bool)

	// HookDir returns the name of this harness's own hook sub-directory for
	// kind: the dispatcher's own event name, which is also the name of the
	// drop-in directory under its install directory and under a project's
	// own hooks directory.
	HookDir(kind HookKind) (string, error)
	// HookScriptName returns the file name that [Harness.HookScript] writes
	// its drop-in under, the same in every event directory.
	HookScriptName() string
	// DefaultHookDir returns the directory that `acs hooks install` writes
	// drop-ins into when the caller names none.
	DefaultHookDir() (string, error)
	// HookScript returns the content of the drop-in script that `acs hooks
	// install` writes for kind.
	HookScript(kind HookKind) ([]byte, error)
	// IsHookScript reports whether data is a drop-in that this harness's own
	// [Harness.HookScript] can produce, so that `acs hooks status` and `acs
	// hooks uninstall` touch only what they installed.
	IsHookScript(data []byte) bool
	// ParseHook extracts a [HookData] from the JSON that this harness's hook
	// gives on standard input for kind.
	ParseHook(kind HookKind, stdin []byte) (HookData, error)

	// PromptSection returns the harness-specific part of a composed
	// prompt for an agent of the given kind: what is true of this
	// harness and not of ACS itself, such as how to message and list
	// sessions, how to keep a command running in the background, and
	// whether the session keeps or loses its in-window question tool.
	// keepQuestionTool selects which of the two it says, the same way
	// [LaunchPlan.KeepQuestionTool] selects what Launch does. It is
	// empty, with no error, for a kind this harness has nothing to add
	// for.
	PromptSection(kind promptkind.Kind, keepQuestionTool bool) (string, error)

	// CompactAtEnv returns the environment variable name and value that
	// lower a session's own auto-compact threshold to at (a whole
	// number from 1 to 100), and true, for a harness that has such a
	// control at all. It returns "", "", false for a harness that has
	// none; the caller then leaves the session to compact on the
	// harness's own schedule, and `acs check` warns about it, as a
	// warning rather than an error. This method is not part of
	// [Harness.Launch]: it is a matter of the session's own
	// environment, set the same way every other ACS_* variable is, not
	// of its command line.
	CompactAtEnv(at int) (name, value string, ok bool)

	// HasQuestionTool reports whether this harness has an in-window
	// question tool at all, one [Harness.Launch] can be told to keep
	// with [LaunchPlan.KeepQuestionTool] rather than remove. A harness
	// that has none reports false; an agent type's questions: window
	// then has nothing to do for it, and `acs check` warns about it,
	// the same way an unsupported compact_at does.
	HasQuestionTool() bool

	// FindProcess returns the process of this harness among ancestors, the
	// processes that run above a hook, nearest first: the session's own
	// process, which a hook that no launcher script started (a session that
	// its terminal brought back by hand) can record as the session's own.
	// ok is false when no ancestor is a process of this harness.
	FindProcess(ancestors []Process) (pid int, ok bool)

	// IsSessionProcess reports whether proc, one running process, is this
	// harness's process for the session that is named name, the name that
	// [Harness.Launch] gave it. It matches the whole name: the name of one
	// session is never a prefix match for another.
	IsSessionProcess(proc Process, name string) bool

	// RefuseStop examines a Stop hook's own raw JSON input, from the
	// session's standard input, and returns the bytes the hook must write
	// to its own standard output to refuse the stop and make the session
	// continue, with reason as the text that tells the agent what to do
	// next. It does this every time it is asked, whether or not this is
	// the first time this turn: the caller is the one that decides, from
	// its own bookkeeping, when a session has refused enough and must be
	// let to stop. continuation reports whether the input already marks
	// this stop as a re-entry after an earlier refusal, from the
	// harness's own flag, for the caller's own use; it does not change
	// what RefuseStop does. output is nil only when a non-nil error means
	// the refusal did not happen. RefuseStop returns
	// [ErrStopRefusalNotSupported] for a harness that has no way to refuse
	// a stop at all.
	RefuseStop(stdin []byte, reason string) (output []byte, continuation bool, err error)

	// RefuseToolCall returns the bytes that the hook of a [HookToolStart]
	// must write to its own standard output to stop the tool call before it
	// runs, with reason as the text that the agent reads. It returns
	// [ErrToolRefusalNotSupported] for a harness that has no way to refuse a
	// tool call.
	RefuseToolCall(reason string) (output []byte, err error)
}

// A Process is one process in the chain above a hook: its ID, and its
// command line as the operating system reports it.
type Process struct {
	PID  int
	Args string
}

// ErrStopRefusalNotSupported means that a harness has no way to make a
// session continue instead of ending its turn. The caller of
// [Harness.RefuseStop] treats a stop it cannot refuse the same way it
// treats a continuation: the turn is left to end.
var ErrStopRefusalNotSupported = errors.New("this harness cannot refuse a stop")

// ErrToolRefusalNotSupported means that a harness has no way to stop a tool
// call before it runs. The engine then lets the call run.
var ErrToolRefusalNotSupported = errors.New("this harness cannot refuse a tool call")

// ErrResumeNotSupported means that a harness has no way to continue a
// session it did not itself just start. The caller of [Harness.Resume]
// reports it to the human, alongside --force-new, rather than starting a
// fresh session silently in its place.
var ErrResumeNotSupported = errors.New("this harness cannot resume a session")

var (
	registry    = map[string]Harness{}
	defaultName string
)

// Register adds h to the registry under name.
func Register(name string, h Harness) {
	registry[name] = h
}

// SetDefault registers h under name, and makes name the harness that a
// profile uses when it names none.
func SetDefault(name string, h Harness) {
	Register(name, h)
	defaultName = name
}

// DefaultName returns the harness name that a profile uses when it names
// none.
func DefaultName() string { return defaultName }

// Names returns the registered harness names, in sorted order.
func Names() []string {
	names := make([]string, 0, len(registry))
	for n := range registry {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

// Get returns the harness registered under name. An empty name resolves to
// [DefaultName].
func Get(name string) (Harness, error) {
	if name == "" {
		name = defaultName
	}
	h, ok := registry[name]
	if !ok {
		return nil, fmt.Errorf("harness %q is not known (known: %s)", name, strings.Join(Names(), ", "))
	}
	return h, nil
}

// Detect asks every registered harness, in name order, whether the
// environment that getenv reads belongs to one of its sessions. It returns
// the first harness that recognizes the environment, and the session ID it
// reports; found is false if no registered harness recognizes it.
func Detect(getenv func(string) string) (h Harness, sessionID string, found bool) {
	for _, name := range Names() {
		cand := registry[name]
		if id, ok := cand.DetectSession(getenv); ok {
			return cand, id, true
		}
	}
	return nil, "", false
}
