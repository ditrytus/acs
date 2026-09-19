package board

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"time"
)

// cmuxConfirmAttempts and cmuxConfirmDelay bound how long [CmuxBackend.Confirm]
// retries. A workspace that cmux just created is not always ready for
// read-screen right away.
const (
	cmuxConfirmAttempts = 5
	cmuxConfirmDelay    = 2 * time.Second
)

// A CmuxBackend starts sessions as cmux workspaces, for a machine that has
// cmux. The zero value is not usable; use [NewCmuxBackend].
type CmuxBackend struct {
	run          func(ctx context.Context, args ...string) (string, error)
	confirmDelay time.Duration
}

// NewCmuxBackend returns a [CmuxBackend] that runs the cmux binary on PATH.
func NewCmuxBackend() CmuxBackend {
	return CmuxBackend{run: runCmux, confirmDelay: cmuxConfirmDelay}
}

// Name returns "cmux".
func (CmuxBackend) Name() string { return "cmux" }

// runCmux runs the cmux binary with CMUX_QUIET set, and returns its trimmed
// stdout.
func runCmux(ctx context.Context, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "cmux", args...)
	cmd.Env = append(os.Environ(), "CMUX_QUIET=1")
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("cmux %s: %w: %s", args[0], err, strings.TrimSpace(stderr.String()))
	}
	return strings.TrimSpace(stdout.String()), nil
}

// Start creates a workspace at plan.Cwd titled plan.Title, and sends it the
// command that runs plan's launcher script. cmux creates the workspace's
// shell first and types the command in after, so the session takes a moment
// to appear; [CmuxBackend.Confirm] allows for that.
func (c CmuxBackend) Start(ctx context.Context, plan SpawnPlan) (string, error) {
	out, err := c.run(ctx, "new-workspace",
		"--name", plan.Title,
		"--cwd", plan.Cwd,
		"--focus", "false",
		"--command", "sh "+shQuote(plan.ScriptFile),
	)
	if err != nil {
		return "", err
	}
	ref, ok := strings.CutPrefix(out, "OK ")
	if !ok {
		return "", fmt.Errorf("cmux new-workspace: unexpected output %q", out)
	}
	return ref, nil
}

// Find looks for a workspace titled title among the workspaces of the
// caller's window.
func (c CmuxBackend) Find(ctx context.Context, title string) (string, bool, error) {
	out, err := c.run(ctx, "list-workspaces")
	if err != nil {
		return "", false, err
	}
	for _, w := range parseWorkspaces(out) {
		if w.Title == title {
			return w.Ref, true, nil
		}
	}
	return "", false, nil
}

// Confirm reads ref's screen, retrying a few times: a workspace that was
// just created is not always ready right away.
func (c CmuxBackend) Confirm(ctx context.Context, ref string) (bool, error) {
	var lastErr error
	for i := range cmuxConfirmAttempts {
		if i > 0 {
			time.Sleep(c.confirmDelay)
		}
		if _, err := c.run(ctx, "read-screen", "--workspace", ref); err == nil {
			return true, nil
		} else {
			lastErr = err
		}
	}
	return false, lastErr
}

// cmuxGoneMarkers are substrings of cmux's own error text for a
// close-workspace whose target no longer exists. [CmuxBackend.Close] treats
// a match as [CloseGone], not a failure.
var cmuxGoneMarkers = []string{"not found", "no such", "does not exist", "unknown workspace"}

// Close closes ref's workspace. If cmux reports that ref no longer exists,
// Close returns [CloseGone], not an error: a session that is already gone is
// the same result, for agents.close, as closing it now.
func (c CmuxBackend) Close(ctx context.Context, ref string) (string, error) {
	_, err := c.run(ctx, "close-workspace", "--workspace", ref)
	if err == nil {
		return CloseClosed, nil
	}
	msg := strings.ToLower(err.Error())
	for _, marker := range cmuxGoneMarkers {
		if strings.Contains(msg, marker) {
			return CloseGone, nil
		}
	}
	return "", err
}

// A cmuxWorkspace is one row of `cmux list-workspaces`.
type cmuxWorkspace struct {
	Ref, Title string
	Selected   bool
}

// workspaceLine matches one row of `cmux list-workspaces`:
//
//   - workspace:31  ACS coordinator  [selected]
//     workspace:36  ACS architect
//
// The leading two characters are a selection marker ("* " or two spaces);
// the ref and the title are each separated by exactly two spaces.
var workspaceLine = regexp.MustCompile(`^.{2}(workspace:\d+)  (.*?)(?:  \[selected])?$`)

// parseWorkspaces parses the output of `cmux list-workspaces`.
func parseWorkspaces(out string) []cmuxWorkspace {
	var ws []cmuxWorkspace
	for line := range strings.SplitSeq(out, "\n") {
		m := workspaceLine.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		ws = append(ws, cmuxWorkspace{Ref: m[1], Title: m[2], Selected: strings.HasSuffix(line, "[selected]")})
	}
	return ws
}
