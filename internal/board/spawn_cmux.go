package board

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// cmuxDefaultBundleID is the bundle identifier [CmuxBackend.Focus] activates
// through Launch Services when CMUX_BUNDLE_ID is unset.
const cmuxDefaultBundleID = "com.cmuxterm.app"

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
	activate     func(ctx context.Context, bundleID string) (string, error)
	confirmDelay time.Duration
	getenv       func(string) string
}

// NewCmuxBackend returns a [CmuxBackend] that runs the cmux binary on PATH.
func NewCmuxBackend() CmuxBackend {
	return CmuxBackend{run: runCmux, activate: runOpen, confirmDelay: cmuxConfirmDelay, getenv: os.Getenv}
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

// runOpen runs "open -b bundleID", the Launch Services request that brings
// an already-running application to the front. Unlike cmux's own
// focus-window (ACS-111), macOS grants this one even right after a real
// click gave focus to another application.
func runOpen(ctx context.Context, bundleID string) (string, error) {
	cmd := exec.CommandContext(ctx, "open", "-b", bundleID)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("open -b %s: %w: %s", bundleID, err, strings.TrimSpace(stderr.String()))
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
	if plan.Position > 0 {
		if _, err := c.run(ctx, "reorder-workspace", "--workspace", ref, "--index", strconv.Itoa(plan.Position-1)); err != nil {
			warning = strings.TrimSpace(warning + " could not place the workspace at its old position: " + err.Error())
		}
	}
	return StartResult{Ref: ref, Group: group, Warning: warning}, nil
}

// Titled lists every workspace that carries title, in listing order, with
// its place counted from 1. After a restart of cmux one title can name more
// than one workspace.
func (c CmuxBackend) Titled(ctx context.Context, title string) ([]PlacedRef, error) {
	listing, err := c.listWorkspacesJSON(ctx)
	if err != nil {
		return nil, err
	}
	var out []PlacedRef
	for _, w := range listing.Workspaces {
		if titleMatches(w.CustomTitle, title) {
			out = append(out, PlacedRef{Ref: w.Ref, Position: w.Index + 1})
		}
	}
	return out, nil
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

// Focus selects the session's own workspace, raises the window that holds
// it (ACS-97), then activates the cmux application itself through Launch
// Services (ACS-111). Selecting alone changes cmux's own data but leaves
// the human looking at whatever else was frontmost. Once a real click in
// the browser gave it the focus, macOS also refuses cmux's own request to
// raise itself, so focus-window alone is not enough either; "open -b" asks
// Launch Services to activate cmux instead, which macOS grants even then.
// --json on the select itself names the window, so the raise never needs a
// listing of its own for that part.
//
// Focus asks cmux's own workspace listing first, the same one
// [CmuxBackend.Close] reads, and follows the same fallback (ACS-137): when
// ref's own row carries title, Focus selects ref directly. Otherwise it
// looks title up in the same listing (see [cmuxWorkspaceListing.refsByTitle])
// — cmux reuses a closed workspace's number, and a restart renumbers every
// workspace, either way leaving title, not ref, as the session's actual
// identity. One row carrying title: Focus selects that row instead of ref.
// No row carries it: Focus refuses with [ErrNotThisSession], naming title.
// More than one row carries it: Focus refuses the same way rather than
// guess which one is the session's own, naming every reference it found.
// Unlike [CmuxBackend.Close], a mismatch here is never final, so there is
// no matching reason to guess.
//
// On a platform with no Launch Services (anything but darwin), Focus skips
// the activate step: the workspace still switches, only the window does
// not come to the front on its own. See [Focuser].
func (c CmuxBackend) Focus(ctx context.Context, ref, title string) error {
	listing, err := c.listWorkspacesJSON(ctx)
	if err != nil {
		return err
	}
	target := ref
	if !titleMatches(listing.titleAt(ref), title) {
		switch matches := listing.refsByTitle(title); len(matches) {
		case 0:
			return fmt.Errorf("%w: no workspace is titled %q", ErrNotThisSession, title)
		case 1:
			target = matches[0]
		default:
			return fmt.Errorf("%w: %q titles more than one workspace (%s)", ErrNotThisSession, title, strings.Join(matches, ", "))
		}
	}

	out, err := c.run(ctx, "select-workspace", "--workspace", target, "--json")
	if err != nil {
		return err
	}
	var selected struct {
		WindowRef string `json:"window_ref"`
	}
	if err := json.Unmarshal([]byte(out), &selected); err != nil {
		return fmt.Errorf("select-workspace --json: %w", err)
	}
	if _, err := c.run(ctx, "focus-window", "--window", selected.WindowRef); err != nil {
		return err
	}
	if runtime.GOOS != "darwin" {
		return nil
	}
	_, err = c.activate(ctx, c.bundleID())
	return err
}

// bundleID returns CMUX_BUNDLE_ID from the environment, or cmux's own
// default bundle identifier when the variable is unset.
func (c CmuxBackend) bundleID() string {
	if id := c.getenv("CMUX_BUNDLE_ID"); id != "" {
		return id
	}
	return cmuxDefaultBundleID
}

// Wake types message into ref's own workspace and submits it (ACS-140),
// following the same title fallback [CmuxBackend.Focus] and
// [CmuxBackend.Close] already use: when ref's own row does not carry title
// any more — cmux renumbered it after a restart, or reused it for an
// unrelated session — Wake looks title up in the listing instead, and
// refuses with [ErrNotThisSession], the same way Focus does, when title
// matches none, or more than one, of cmux's own rows, rather than typing
// into a session it cannot confirm is the right one.
//
// The trailing `\n` is cmux's own escape sequence for Enter (`cmux send
// --help`), submitting the message the same way a human pressing Enter
// would: an idle session starts a new turn with it, and a busy one queues
// it for after the current turn — a live probe against a real cmux
// workspace and a real harness session, while building this, confirmed
// both.
func (c CmuxBackend) Wake(ctx context.Context, ref, title, message string) error {
	target, err := c.wakeTarget(ctx, ref, title)
	if err != nil {
		return err
	}
	_, err = c.run(ctx, "send", "--workspace", target, message+`\n`)
	return err
}

// wakeTarget returns the workspace that is title's own session: ref when its
// row carries title, else the one row the listing gives title.
func (c CmuxBackend) wakeTarget(ctx context.Context, ref, title string) (string, error) {
	listing, err := c.listWorkspacesJSON(ctx)
	if err != nil {
		return "", err
	}
	if titleMatches(listing.titleAt(ref), title) {
		return ref, nil
	}
	switch matches := listing.refsByTitle(title); len(matches) {
	case 0:
		return "", fmt.Errorf("%w: no workspace is titled %q", ErrNotThisSession, title)
	case 1:
		return matches[0], nil
	default:
		return "", fmt.Errorf("%w: %q titles more than one workspace (%s)", ErrNotThisSession, title, strings.Join(matches, ", "))
	}
}

// Nudge is the second net for [CmuxBackend.Wake]: it reads the screen of
// the workspace Wake typed into and, if the harness's input box still holds
// message ([inputHolds]), sends a bare Enter once (`cmux send` with `\n`). A
// message that the harness did not submit stays in the box; a submitted one
// leaves it.
// It resolves title the way Wake does, so it never touches a session that
// is not title's own.
func (c CmuxBackend) Nudge(ctx context.Context, ref, title, message string) (bool, error) {
	target, err := c.wakeTarget(ctx, ref, title)
	if err != nil {
		return false, err
	}
	screen, err := c.run(ctx, "read-screen", "--workspace", target)
	if err != nil {
		return false, err
	}
	if !inputHolds(screen, message) {
		return false, nil
	}
	if _, err := c.run(ctx, "send", "--workspace", target, `\n`); err != nil {
		return false, err
	}
	return true, nil
}

// inputHolds reports whether the harness's input box on screen holds the
// start of message. The box is the last line that begins with a prompt
// marker ("❯" or ">"), inside or outside a border: the harness prints status
// lines below it, and a submitted message is in the history above it, not
// in the box. Only the start of message is compared, since a long message
// wraps in a narrow window.
func inputHolds(screen, message string) bool {
	lines := strings.Split(screen, "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		line := strings.TrimLeft(lines[i], " \t│|")
		if rest, ok := strings.CutPrefix(line, "❯"); ok {
			return promptHolds(rest, message)
		}
		if rest, ok := strings.CutPrefix(line, ">"); ok {
			return promptHolds(rest, message)
		}
	}
	return false
}

// promptHolds reports whether the input text rest begins with the start of
// message.
func promptHolds(rest, message string) bool {
	head := []rune(message)
	if len(head) > 30 {
		head = head[:30]
	}
	return strings.HasPrefix(strings.TrimSpace(rest), string(head))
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
// [CmuxBackend.Close]'s own fallback for the race between its own listing
// call and the close-workspace call that follows it — the workspace can
// close in between. A live probe against the real cmux binary (its output
// is in this PR) found two different phrasings, depending on how a
// reference is gone: "not_found: Workspace not found" for one cmux once
// knew and has since closed, and "invalid_params: Missing or invalid
// workspace_id" for one from before a cmux restart, which renumbers every
// workspace and never allocated this run's reference at all — the text
// D16 guessed at without trying, and the one that refused ACS-104's own
// finish.
var cmuxGoneMarkers = []string{"not found", "no such", "does not exist", "unknown workspace", "invalid workspace_id"}

// cmuxWorkspaceListing is the shape of `cmux list-workspaces --json` that
// [CmuxBackend.Close] and [CmuxBackend.Focus] both need: each row's own
// reference and its custom title. A row cmux gave no custom title to comes
// back with CustomTitle "" — a JSON null unmarshals to the field's zero
// value, without error.
type cmuxWorkspaceListing struct {
	Workspaces []struct {
		Ref         string `json:"ref"`
		CustomTitle string `json:"custom_title"`
		Index       int    `json:"index"`
	} `json:"workspaces"`
}

// listWorkspacesJSON asks cmux's own workspace listing, in JSON form —
// unlike [parseWorkspaces]'s plain-text one, which [CmuxBackend.Find] reads
// instead, this carries each row's custom_title separately from whatever
// title cmux falls back to displaying for a row that has none.
func (c CmuxBackend) listWorkspacesJSON(ctx context.Context) (cmuxWorkspaceListing, error) {
	out, err := c.run(ctx, "list-workspaces", "--json")
	if err != nil {
		return cmuxWorkspaceListing{}, err
	}
	var listing cmuxWorkspaceListing
	if err := json.Unmarshal([]byte(out), &listing); err != nil {
		return cmuxWorkspaceListing{}, fmt.Errorf("list-workspaces --json: %w", err)
	}
	return listing, nil
}

// titleAt returns the custom title of l's own row for ref, "" if there is
// no such row, or the row has none of its own.
func (l cmuxWorkspaceListing) titleAt(ref string) string {
	for _, w := range l.Workspaces {
		if w.Ref == ref {
			return w.CustomTitle
		}
	}
	return ""
}

// refByTitle returns the reference of the first row in l whose custom title
// is title, "" if none carries it; see [titleMatches] for how "carries it"
// is decided. [CmuxBackend.Close] takes the first match because closing is
// final either way, so settling on one is strictly safer than leaving a
// stale reference marked open forever. [CmuxBackend.Focus] instead uses
// [cmuxWorkspaceListing.refsByTitle], since raising a window has no such
// asymmetry: it can refuse instead of guessing.
func (l cmuxWorkspaceListing) refByTitle(title string) string {
	matches := l.refsByTitle(title)
	if len(matches) == 0 {
		return ""
	}
	return matches[0]
}

// refsByTitle returns the reference of every row in l whose custom title is
// title, in listing order; see [titleMatches] for how a match is decided.
func (l cmuxWorkspaceListing) refsByTitle(title string) []string {
	var matches []string
	for _, w := range l.Workspaces {
		if titleMatches(w.CustomTitle, title) {
			matches = append(matches, w.Ref)
		}
	}
	return matches
}

// titleMatches reports whether rowTitle, a row's own custom_title from
// cmux's listing, is title. A row with no custom title of its own
// (rowTitle == "") never matches, even against an empty title: a workspace
// cmux gave no title to is never "this session's own", the one case
// [CmuxBackend.Close] and [CmuxBackend.Focus] must both refuse to treat as
// a match regardless of what title happens to be.
func titleMatches(rowTitle, title string) bool {
	return rowTitle != "" && rowTitle == title
}

// Close closes ref's workspace, but only the one that still carries title.
// It first asks [CmuxBackend.listWorkspacesJSON]: when ref's own row
// carries title, Close closes ref directly. Otherwise — another title, no
// title at all, or no row for ref at all — ref is not this session any
// more, whether cmux renumbered it after a restart (ACS-104) or simply
// reused the number for an unrelated session (ACS-107): Close looks title
// up in the same listing instead. Finding it there, under a different
// reference, Close closes that reference instead. Finding it nowhere,
// Close reports [CloseGone] without ever running close-workspace on a
// reference the listing never actually confirmed as this session's own.
//
// Once Close has settled on a reference, close-workspace can still fail
// with cmux's own "gone" text: the listing and the close are two separate
// calls, and the workspace can close in between. That text is classified
// through [cmuxGoneMarkers], a second net, not the only one; any other
// close-workspace failure is a genuine error.
func (c CmuxBackend) Close(ctx context.Context, ref, title string) (string, error) {
	listing, err := c.listWorkspacesJSON(ctx)
	if err != nil {
		return "", err
	}
	target := ref
	if !titleMatches(listing.titleAt(ref), title) {
		target = listing.refByTitle(title)
		if target == "" {
			return CloseGone, nil
		}
	}
	if _, err := c.run(ctx, "close-workspace", "--workspace", target); err != nil {
		msg := strings.ToLower(err.Error())
		for _, marker := range cmuxGoneMarkers {
			if strings.Contains(msg, marker) {
				return CloseGone, nil
			}
		}
		return "", err
	}
	return CloseClosed, nil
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
