package board

import (
	"bytes"
	"context"
	"encoding/json"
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
	getenv       func(string) string
}

// NewCmuxBackend returns a [CmuxBackend] that runs the cmux binary on PATH.
func NewCmuxBackend() CmuxBackend {
	return CmuxBackend{run: runCmux, confirmDelay: cmuxConfirmDelay, getenv: os.Getenv}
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

// CallerRef reports CMUX_WORKSPACE_ID from the environment: the workspace
// this process itself runs inside, when cmux set one. ok is false when the
// variable is empty, for example a shell outside cmux entirely.
func (c CmuxBackend) CallerRef() (string, bool) {
	ref := c.getenv("CMUX_WORKSPACE_ID")
	return ref, ref != ""
}

// Start creates a workspace at plan.Cwd titled plan.Title, and sends it the
// command that runs plan's launcher script. cmux creates the workspace's
// shell first and types the command in after, so the session takes a moment
// to appear; [CmuxBackend.Confirm] allows for that. When plan.Group names a
// group, Start resolves it first with [CmuxBackend.resolveGroup] and joins
// the new workspace to it; any failure along the way is a warning on the
// result, not an error: the workspace still starts, ungrouped.
func (c CmuxBackend) Start(ctx context.Context, plan SpawnPlan) (StartResult, error) {
	groupRef, group, warning := c.resolveGroup(ctx, plan)

	args := []string{"new-workspace",
		"--name", plan.Title,
		"--cwd", plan.Cwd,
		"--focus", "false",
		"--command", "sh " + shQuote(plan.ScriptFile),
	}
	if groupRef != "" {
		args = append(args, "--group", groupRef, "--group-placement", "end")
	}
	out, err := c.run(ctx, args...)
	if err != nil {
		return StartResult{}, err
	}
	ref, ok := strings.CutPrefix(out, "OK ")
	if !ok {
		return StartResult{}, fmt.Errorf("cmux new-workspace: unexpected output %q", out)
	}
	return StartResult{Ref: ref, Group: group, Warning: warning}, nil
}

// resolveGroup resolves plan.Group to the workspace group it should join.
// ref is "" when there is nothing to join: grouping is off (plan.Group ==
// ""), or every attempt below failed, in which case warning explains why
// and the new workspace starts ungrouped, never failing the spawn over it.
// group is plan.Group when ref names a real group, "" otherwise, for the
// caller to record as the group the session actually joined.
//
//   - plan.Group == "": nothing runs at all; grouping is off.
//   - A group named plan.Group already exists (`cmux workspace-group
//     list --json`): ref is its own reference.
//   - No such group, and plan.Anchor names the caller's own workspace: a
//     new group is created from it ([CmuxBackend.createGroup]), with
//     plan.GroupMembers added alongside the anchor.
//   - No such group, and no anchor: ref stays "", with a warning; there is
//     nothing to create the group from.
func (c CmuxBackend) resolveGroup(ctx context.Context, plan SpawnPlan) (ref, group, warning string) {
	if plan.Group == "" {
		return "", "", ""
	}
	groups, err := c.listGroups(ctx)
	if err != nil {
		return "", "", fmt.Sprintf("could not list workspace groups (%v); starting %q ungrouped", err, plan.Title)
	}
	for _, g := range groups {
		if g.Name == plan.Group {
			return g.Ref, plan.Group, ""
		}
	}
	if plan.Anchor == "" {
		return "", "", fmt.Sprintf("no workspace group %q, and no anchor to create one from; starting %q ungrouped", plan.Group, plan.Title)
	}
	ref, err = c.createGroup(ctx, plan.Group, plan.Anchor, plan.GroupMembers)
	if err != nil {
		return "", "", fmt.Sprintf("could not create workspace group %q (%v); starting %q ungrouped", plan.Group, err, plan.Title)
	}
	return ref, plan.Group, ""
}

// A cmuxWorkspaceGroup is one row of `cmux workspace-group list --json`.
type cmuxWorkspaceGroup struct {
	Ref  string
	Name string
}

// listGroups parses `cmux workspace-group list --json`.
func (c CmuxBackend) listGroups(ctx context.Context) ([]cmuxWorkspaceGroup, error) {
	out, err := c.run(ctx, "workspace-group", "list", "--json")
	if err != nil {
		return nil, err
	}
	var parsed struct {
		Groups []struct {
			Ref  string `json:"ref"`
			Name string `json:"name"`
		} `json:"groups"`
	}
	if err := json.Unmarshal([]byte(out), &parsed); err != nil {
		return nil, fmt.Errorf("workspace-group list --json: %w", err)
	}
	groups := make([]cmuxWorkspaceGroup, len(parsed.Groups))
	for i, g := range parsed.Groups {
		groups[i] = cmuxWorkspaceGroup{Ref: g.Ref, Name: g.Name}
	}
	return groups, nil
}

// createGroup creates a new workspace group named name, anchored on anchor,
// then adds each of members to it: the project's other live sessions, so
// they join the anchor under the same group the moment it exists. It
// returns the new group's own reference.
func (c CmuxBackend) createGroup(ctx context.Context, name, anchor string, members []string) (string, error) {
	out, err := c.run(ctx, "workspace-group", "create", "--name", name, "--from", anchor)
	if err != nil {
		return "", err
	}
	ref, ok := strings.CutPrefix(out, "OK ")
	if !ok {
		return "", fmt.Errorf("workspace-group create: unexpected output %q", out)
	}
	for _, member := range members {
		if _, err := c.run(ctx, "workspace-group", "add", "--group", ref, "--workspace", member); err != nil {
			return "", err
		}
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

// Focus selects ref's own workspace, then raises the window that holds it
// (ACS-97): selecting alone changes cmux's own data but leaves the human
// looking at whatever else was frontmost. --json on the select itself names
// the window, so the raise never needs a listing of its own. See [Focuser].
func (c CmuxBackend) Focus(ctx context.Context, ref string) error {
	out, err := c.run(ctx, "select-workspace", "--workspace", ref, "--json")
	if err != nil {
		return err
	}
	var selected struct {
		WindowRef string `json:"window_ref"`
	}
	if err := json.Unmarshal([]byte(out), &selected); err != nil {
		return fmt.Errorf("select-workspace --json: %w", err)
	}
	_, err = c.run(ctx, "focus-window", "--window", selected.WindowRef)
	return err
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
// close-workspace whose target no longer exists: the second net,
// [CmuxBackend.Close]'s own fallback for when [CmuxBackend.workspaceExists]
// itself could not tell. A live probe against the real cmux binary (its
// output is in this PR) found two different phrasings, depending on how a
// reference is gone: "not_found: Workspace not found" for one cmux once
// knew and has since closed, and "invalid_params: Missing or invalid
// workspace_id" for one from before a cmux restart, which renumbers every
// workspace and never allocated this run's reference at all — the text
// D16 guessed at without trying, and the one that refused ACS-104's own
// finish.
var cmuxGoneMarkers = []string{"not found", "no such", "does not exist", "unknown workspace", "invalid workspace_id"}

// cmuxWorkspaceListing is the shape of `cmux list-workspaces --json` that
// [CmuxBackend.workspaceExists] needs: just the reference of each of the
// caller's window's own workspaces.
type cmuxWorkspaceListing struct {
	Workspaces []struct {
		Ref string `json:"ref"`
	} `json:"workspaces"`
}

// workspaceExists asks cmux's own workspace listing, in JSON rather than
// [parseWorkspaces]'s plain-text form, whether ref is one of the caller's
// window's workspaces right now. ok is false when the listing itself could
// not be asked or did not parse, so [CmuxBackend.Close] can fall back to
// asking close-workspace directly instead of trusting an absence it never
// actually confirmed.
func (c CmuxBackend) workspaceExists(ctx context.Context, ref string) (exists, ok bool) {
	out, err := c.run(ctx, "list-workspaces", "--json")
	if err != nil {
		return false, false
	}
	var listing cmuxWorkspaceListing
	if err := json.Unmarshal([]byte(out), &listing); err != nil {
		return false, false
	}
	for _, w := range listing.Workspaces {
		if w.Ref == ref {
			return true, true
		}
	}
	return false, true
}

// Close closes ref's workspace. It first asks
// [CmuxBackend.workspaceExists]; when the listing itself says ref is
// simply not there, Close reports [CloseGone] straight away, without ever
// running close-workspace on a reference cmux's own listing already
// disowns. When the listing could not tell, Close runs close-workspace
// anyway and falls back to [cmuxGoneMarkers] on its error text — a second
// net, not the only one.
func (c CmuxBackend) Close(ctx context.Context, ref string) (string, error) {
	if exists, ok := c.workspaceExists(ctx, ref); ok && !exists {
		return CloseGone, nil
	}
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
