// Package claudecode implements [harness.Harness] for Claude Code, the only
// coding-agent harness ACS supports today. It knows Claude Code's flags, its
// permission-mode vocabulary, and how to detect one of its sessions from the
// environment. Importing this package registers it as the default harness.
package claudecode

import (
	"fmt"
	"slices"
	"strings"

	"github.com/ditrytus/acs/internal/harness"
)

// Name is the harness name that this package registers.
const Name = "claude-code"

// permissionModes lists the permission modes that claude accepts.
var permissionModes = []string{"acceptEdits", "auto", "bypassPermissions", "dontAsk", "manual", "plan"}

// defaultPermissionMode is the permission mode that Launch uses when the
// caller does not choose one. A spawned session is not fully unattended: it
// can still escalate to the coordinator, or ask directly as a last resort,
// the same as any Claude Code session. bypassPermissions skips every check
// regardless, which is too permissive for a session nobody is watching by
// default; auto keeps the checks, and only biases the session toward
// continuing instead of stopping to ask.
const defaultPermissionMode = "auto"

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
// message.
func (claudeCode) Launch(plan harness.LaunchPlan) ([]harness.Arg, error) {
	lit := func(s string) harness.Arg { return harness.Arg{Value: s, Literal: true} }
	val := func(s string) harness.Arg { return harness.Arg{Value: s} }

	argv := []harness.Arg{lit("claude"), lit("--name"), val(plan.SessionName)}
	if plan.Model != "" {
		argv = append(argv, lit("--model"), val(plan.Model))
	}
	argv = append(argv,
		lit("--permission-mode"), val(plan.PermissionMode),
		lit("--append-system-prompt-file"), val(plan.PromptFile),
		val(plan.Message),
	)
	return argv, nil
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

// DetectSession reports whether CLAUDECODE is set in the environment that
// getenv reads, and CLAUDE_CODE_SESSION_ID if so. Claude Code sets
// CLAUDECODE in the shells of its agents.
func (claudeCode) DetectSession(getenv func(string) string) (string, bool) {
	if getenv("CLAUDECODE") == "" {
		return "", false
	}
	return getenv("CLAUDE_CODE_SESSION_ID"), true
}
