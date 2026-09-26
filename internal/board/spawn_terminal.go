package board

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"strings"
)

// A TerminalBackend starts a session in a new Terminal.app window, for a
// machine that does not have cmux. It has no way to search Terminal.app's
// windows by title, so [TerminalBackend.Find] always reports no match: a
// status with instance: reuse always starts a fresh session on this
// backend. The zero value is not usable; use [NewTerminalBackend].
type TerminalBackend struct {
	run func(ctx context.Context, args ...string) (string, error)
}

// NewTerminalBackend returns a [TerminalBackend] that runs the osascript
// binary on PATH.
func NewTerminalBackend() TerminalBackend {
	return TerminalBackend{run: runOsascript}
}

// Name returns "terminal".
func (TerminalBackend) Name() string { return "terminal" }

// runOsascript runs the osascript binary and returns its trimmed stdout.
func runOsascript(ctx context.Context, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "osascript", args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("osascript: %w: %s", err, strings.TrimSpace(stderr.String()))
	}
	return strings.TrimSpace(stdout.String()), nil
}

// Find always reports no match. See [TerminalBackend].
func (TerminalBackend) Find(context.Context, string) (string, bool, error) {
	return "", false, nil
}

// Start opens a new Terminal.app window that runs plan's launcher script.
// It ignores plan's group and anchor fields: a plain Terminal.app window
// has no notion of either.
func (t TerminalBackend) Start(ctx context.Context, plan SpawnPlan) (StartResult, error) {
	if _, err := t.run(ctx, "-e", terminalAppleScript(plan.ScriptFile)); err != nil {
		return StartResult{}, err
	}
	return StartResult{Ref: "terminal:" + plan.SessionName}, nil
}

// CallerRef always reports that it cannot tell: a plain Terminal.app window
// carries nothing this backend can read its own place back from, the same
// reason [TerminalBackend.Find] cannot search.
func (TerminalBackend) CallerRef() (string, bool) {
	return "", false
}

// Confirm always reports that it could not tell: a plain Terminal.app window
// carries nothing that this backend can read back.
func (TerminalBackend) Confirm(context.Context, string) (bool, error) {
	return false, nil
}

// Close always reports [CloseCannotClose], never an error: a plain
// Terminal.app window carries nothing this backend can close by reference,
// the same reason [TerminalBackend.Find] cannot search and
// [TerminalBackend.Confirm] cannot tell. The title is unused, for the same
// reason.
func (TerminalBackend) Close(context.Context, string, string) (string, error) {
	return CloseCannotClose, nil
}

// terminalAppleScript returns the AppleScript source that opens scriptPath
// in a new Terminal.app window. It builds the shell command with
// AppleScript's own "quoted form of" operator, so scriptPath needs only
// AppleScript string escaping; the shell quoting is AppleScript's job, done
// correctly at run time regardless of what scriptPath contains.
func terminalAppleScript(scriptPath string) string {
	return fmt.Sprintf(`tell application "Terminal" to do script "sh " & quoted form of %s`, appleScriptQuote(scriptPath))
}

// appleScriptQuote returns s as an AppleScript string literal.
func appleScriptQuote(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `"`, `\"`)
	return `"` + s + `"`
}
