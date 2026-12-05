package board

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"slices"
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
	// settle overrides [wakeSettleDelay]; a test sets it.
	settle *time.Duration
	getenv func(string) string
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

// Start opens the session that plan describes as a tab of its place's
// workspace, and creates the workspace first when none carries the title.
// When the workspace closed after the listing, so that cmux answers "gone" to
// the rename, the description or the new tab, Start makes a new workspace.
//
// Once cmux holds the session's tab, no later step fails Start: a tab that
// cannot be listed or named is a warning on the result, and its reference is
// marked ([cmuxUnnamed]). When the command that makes the tab gives no answer,
// Start takes the one new tab that cmux shows, and otherwise returns an error
// that says a session may be running.
//
// A new workspace is made at plan.Cwd with plan.Place's workspace title and
// plan.Description, and its first terminal runs the session. For an existing
// workspace Start brings its description up to plan.Description, then opens
// the session as a new terminal tab. Either way the tab is renamed to the
// agent type, and runs "cd <cwd> && sh <launcher>", so that it does not
// depend on where cmux starts a new tab. cmux types the command in after it
// creates the shell, so the session takes a moment to appear;
// [CmuxBackend.Confirm] allows for that.
//
// When plan.Group names a group, Start resolves it first with
// [CmuxBackend.resolveGroup] and joins a new workspace to it; any failure
// along the way is a warning on the result, not an error: the session still
// starts, ungrouped. The result's Ref names the workspace and the tab, as
// [cmuxRef] builds it.
func (c CmuxBackend) Start(ctx context.Context, plan SpawnPlan) (StartResult, error) {
	listing, err := c.listWorkspacesJSON(ctx)
	if err != nil {
		return StartResult{}, err
	}
	command := "cd " + shQuote(plan.Cwd) + " && sh " + shQuote(plan.ScriptFile)

	if row, ok := listing.byPlace(plan.Place); ok {
		surface, noAnswerWarning, err := c.startInRow(ctx, row, plan, command)
		if err == nil {
			sessionRef, nameWarning := c.nameTab(ctx, row.Ref, surface, plan.Place.Tab)
			return StartResult{Ref: sessionRef, Warning: joinWarnings(noAnswerWarning, nameWarning)}, nil
		}
		if !cmuxGone(err) {
			return StartResult{}, err
		}
	}

	groupRef, group, warning := c.resolveGroup(ctx, plan)
	args := []string{"new-workspace",
		"--name", plan.Place.Workspace,
		"--cwd", plan.Cwd,
		"--focus", "false",
		"--command", command,
	}
	if plan.Description != "" {
		args = append(args, "--description", plan.Description)
	}
	if groupRef != "" {
		args = append(args, "--group", groupRef, "--group-placement", "end")
	}
	workspace, noAnswerWarning, err := c.newWorkspace(ctx, listing, plan.Place.Workspace, args)
	if err != nil {
		return StartResult{}, err
	}
	warning = joinWarnings(warning, noAnswerWarning)
	if plan.Position > 0 {
		if _, err := c.run(ctx, "reorder-workspace", "--workspace", workspace, "--index", strconv.Itoa(plan.Position-1)); err != nil {
			warning = joinWarnings(warning, "could not place the workspace at its old position: "+err.Error())
		}
	}
	tabs, err := c.tabs(ctx, workspace)
	if err != nil {
		tabs, err = c.tabs(ctx, workspace)
	}
	if err == nil && len(tabs) == 0 {
		err = errors.New("list-pane-surfaces: the workspace shows no tab")
	}
	if err != nil {
		warning = joinWarnings(warning, fmt.Sprintf("could not name the tab %q: %v", plan.Place.Tab, err))
		return StartResult{Ref: cmuxRef(workspace, "") + cmuxUnnamed, Group: group, Warning: warning}, nil
	}
	sessionRef, nameWarning := c.nameTab(ctx, workspace, tabs[0].Ref, plan.Place.Tab)
	return StartResult{Ref: sessionRef, Group: group, Warning: joinWarnings(warning, nameWarning)}, nil
}

// newWorkspace runs the new-workspace command args and returns the reference
// of the workspace. When cmux gives no answer, it takes the one workspace
// titled title that before does not list, and says so in warning.
func (c CmuxBackend) newWorkspace(ctx context.Context, before cmuxWorkspaceListing, title string, args []string) (ref, warning string, err error) {
	out, err := c.run(ctx, args...)
	if err == nil {
		if ref, ok := strings.CutPrefix(out, "OK "); ok {
			return ref, "", nil
		}
		err = fmt.Errorf("cmux new-workspace: %w %q", errCmuxUnexpectedOutput, out)
	}
	if !cmuxAnswerLost(err) {
		return "", "", err
	}
	after, listErr := c.listWorkspacesJSON(ctx)
	if listErr == nil {
		var made []string
		for _, w := range after.Workspaces {
			known := slices.ContainsFunc(before.Workspaces, func(b cmuxWorkspaceRow) bool { return b.Ref == w.Ref })
			if !known && titleMatches(w.CustomTitle, title) {
				made = append(made, w.Ref)
			}
		}
		if len(made) == 1 {
			return made[0], fmt.Sprintf("new-workspace gave no answer, took the new workspace %s: %v", made[0], err), nil
		}
	}
	return "", "", fmt.Errorf("a session may be running: look in cmux for a workspace titled %q: %w", title, err)
}

// startInRow opens the session as a new tab of the existing workspace row,
// after it brings the workspace's title and description up to plan, and
// returns the reference of the tab. An error that [cmuxGone] accepts means the
// workspace closed after the listing that found row. The tab is not named
// here: once it exists, an error must not start the session a second time.
//
// When cmux gives no answer to new-surface, startInRow takes the one tab that
// the workspace did not have before, and says so in warning.
func (c CmuxBackend) startInRow(ctx context.Context, row cmuxWorkspaceRow, plan SpawnPlan, command string) (surface, warning string, err error) {
	if row.CustomTitle != plan.Place.Workspace {
		if _, err := c.run(ctx, "workspace-action", "--action", "rename", "--workspace", row.Ref, "--title", plan.Place.Workspace); err != nil {
			return "", "", err
		}
	}
	if plan.Description != "" && row.Description != plan.Description {
		if _, err := c.run(ctx, "workspace-action", "--action", "set-description", "--workspace", row.Ref, "--description", plan.Description); err != nil {
			return "", "", err
		}
	}
	before, beforeErr := c.tabs(ctx, row.Ref)
	if beforeErr != nil && cmuxGone(beforeErr) {
		return "", "", beforeErr
	}
	out, err := c.run(ctx, "new-surface", "--type", "terminal", "--workspace", row.Ref, "--command", command, "--focus", "false")
	if err == nil {
		if surface, ok := cmuxFirstRef(out, "surface:"); ok {
			return surface, "", nil
		}
		err = fmt.Errorf("cmux new-surface: %w %q", errCmuxUnexpectedOutput, out)
	}
	if !cmuxAnswerLost(err) {
		return "", "", err
	}
	if after, listErr := c.tabs(ctx, row.Ref); beforeErr == nil && listErr == nil {
		made := slices.DeleteFunc(after, func(t cmuxTab) bool {
			return slices.ContainsFunc(before, func(b cmuxTab) bool { return b.Ref == t.Ref })
		})
		if len(made) == 1 {
			return made[0].Ref, fmt.Sprintf("new-surface gave no answer, took the new tab %s: %v", made[0].Ref, err), nil
		}
	}
	return "", "", fmt.Errorf("a session may be running: look for a new tab in the cmux workspace %q (%s): %w", plan.Place.Workspace, row.Ref, err)
}

// errCmuxUnexpectedOutput is a command that succeeded with output that names
// no reference.
var errCmuxUnexpectedOutput = errors.New("unexpected output")

// cmuxAnswerLostMarkers are substrings of a command's error that leave open
// whether cmux did the command.
var cmuxAnswerLostMarkers = []string{"timed out", "signal: killed"}

// cmuxAnswerLost reports whether err leaves open that cmux did the command.
func cmuxAnswerLost(err error) bool {
	return errors.Is(err, errCmuxUnexpectedOutput) || cmuxSays(err, cmuxAnswerLostMarkers)
}

// cmuxSays reports whether the text of err holds one of markers, in any case.
func cmuxSays(err error, markers []string) bool {
	msg := strings.ToLower(err.Error())
	return slices.ContainsFunc(markers, func(m string) bool { return strings.Contains(msg, m) })
}

// nameTab gives the tab surface of workspace the name title, and returns the
// reference of the session. A tab that cmux does not name gets a marked
// reference ([cmuxUnnamed]) and a warning.
func (c CmuxBackend) nameTab(ctx context.Context, workspace, surface, title string) (ref, warning string) {
	if err := c.renameTab(ctx, workspace, surface, title); err != nil {
		return cmuxRef(workspace, surface) + cmuxUnnamed, fmt.Sprintf("could not name the tab %q: %v", title, err)
	}
	return cmuxRef(workspace, surface), ""
}

// joinWarnings joins the warnings that are not empty.
func joinWarnings(warnings ...string) string {
	return strings.Join(slices.DeleteFunc(warnings, func(w string) bool { return w == "" }), "; ")
}

// renameTab gives the tab surface of workspace the name title.
func (c CmuxBackend) renameTab(ctx context.Context, workspace, surface, title string) error {
	_, err := c.run(ctx, "rename-tab", "--workspace", workspace, "--surface", surface, "--title", title)
	return err
}

// cmuxFirstRef returns the first word of out that starts with prefix: the
// reference that an "OK surface:3 pane:2 workspace:1" answer names.
func cmuxFirstRef(out, prefix string) (string, bool) {
	for _, w := range strings.Fields(out) {
		if strings.HasPrefix(w, prefix) {
			return w, true
		}
	}
	return "", false
}

// cmuxRef joins a workspace reference and a tab reference into the one
// reference that the log records for a session: "workspace:12/surface:30".
// [splitCmuxRef] undoes it.
func cmuxRef(workspace, surface string) string {
	if surface == "" {
		return workspace
	}
	return workspace + "/" + surface
}

// cmuxUnnamed ends the reference of a session whose tab cmux did not name:
// "workspace:12/surface:30/unnamed", or "workspace:12/unnamed" when the tab
// is not known either. Such a tab is found by its reference, not by its name.
const cmuxUnnamed = "/unnamed"

// splitCmuxRef returns the workspace and the tab of a reference. The tab is
// "" for a plain workspace reference: a session that was a workspace of its
// own, or the caller's [CmuxBackend.CallerRef].
func splitCmuxRef(ref string) (workspace, surface string) {
	workspace, surface, _ = strings.Cut(strings.TrimSuffix(ref, cmuxUnnamed), "/")
	return workspace, surface
}

// A cmuxSeat is where a session sits in cmux: a tab of its place's
// workspace, or a workspace that still carries the session's old title and
// holds the session alone, with no tab of its own to name.
type cmuxSeat struct {
	Workspace string
	Surface   string // "" for a workspace in the old shape
	Position  int    // the workspace's place, counted from 1
	Tabs      int    // how many tabs the workspace has, 1 in the old shape
}

// ref returns the reference that the log records for s.
func (s cmuxSeat) ref() string { return cmuxRef(s.Workspace, s.Surface) }

// target returns the flags that select s in a cmux command.
func (s cmuxSeat) target() []string {
	if s.Surface == "" {
		return []string{"--workspace", s.Workspace}
	}
	return []string{"--workspace", s.Workspace, "--surface", s.Surface}
}

// A cmuxTab is one row of `cmux list-pane-surfaces --json`.
type cmuxTab struct {
	Ref   string `json:"ref"`
	Title string `json:"title"`
}

// tabs lists the tabs of workspace.
func (c CmuxBackend) tabs(ctx context.Context, workspace string) ([]cmuxTab, error) {
	out, err := c.run(ctx, "list-pane-surfaces", "--workspace", workspace, "--json")
	if err != nil {
		return nil, err
	}
	var parsed struct {
		Surfaces []cmuxTab `json:"surfaces"`
	}
	if err := json.Unmarshal([]byte(out), &parsed); err != nil {
		return nil, fmt.Errorf("list-pane-surfaces --json: %w", err)
	}
	return parsed.Surfaces, nil
}

// seats lists every seat of place, in listing order: the tabs named
// place.Tab in each workspace titled place.Workspace, then each workspace
// that carries place.Legacy. After a restart of cmux one title can name more
// than one workspace.
func (c CmuxBackend) seats(ctx context.Context, place Place) ([]cmuxSeat, error) {
	listing, err := c.listWorkspacesJSON(ctx)
	if err != nil {
		return nil, err
	}
	var out []cmuxSeat
	for _, w := range listing.Workspaces {
		switch {
		case workspaceOf(w.CustomTitle, place):
			tabs, err := c.tabs(ctx, w.Ref)
			if err != nil {
				return nil, err
			}
			for _, t := range tabs {
				if t.Title == place.Tab {
					out = append(out, cmuxSeat{Workspace: w.Ref, Surface: t.Ref, Position: w.Index + 1, Tabs: len(tabs)})
				}
			}
		case place.Legacy != "" && titleMatches(w.CustomTitle, place.Legacy):
			out = append(out, cmuxSeat{Workspace: w.Ref, Position: w.Index + 1, Tabs: 1})
		}
	}
	return out, nil
}

// seatsFor returns the seats where the session that ref names can sit. These
// are the seats that [CmuxBackend.seats] finds by name, except for a ref that
// [cmuxUnnamed] marks. For such a ref, the one seat is the tab that ref names,
// if the workspace that ref names is still a workspace of place and still
// holds that tab. A marked ref that names no tab matches the first tab of that
// workspace, because new-workspace made that tab and cmux adds every later tab
// after it. A tab that carries the name of a different session
// ([Place.Others]) never matches. When nothing matches a marked ref, seatsFor
// returns the seats found by name.
func (c CmuxBackend) seatsFor(ctx context.Context, ref string, place Place) ([]cmuxSeat, error) {
	if !strings.HasSuffix(ref, cmuxUnnamed) {
		return c.seats(ctx, place)
	}
	listing, err := c.listWorkspacesJSON(ctx)
	if err != nil {
		return nil, err
	}
	workspace, surface := splitCmuxRef(ref)
	for _, w := range listing.Workspaces {
		if w.Ref != workspace || !workspaceOf(w.CustomTitle, place) {
			continue
		}
		tabs, err := c.tabs(ctx, w.Ref)
		if err != nil {
			return nil, err
		}
		for i, t := range tabs {
			other := t.Title != place.Tab && slices.Contains(strings.Fields(place.Others), t.Title)
			if !other && (t.Ref == surface || surface == "" && i == 0) {
				return []cmuxSeat{{Workspace: w.Ref, Surface: t.Ref, Position: w.Index + 1, Tabs: len(tabs)}}, nil
			}
		}
	}
	return c.seats(ctx, place)
}

// seatOf returns the one seat of place that ref names. When ref's workspace
// holds a seat of place, only the seats of that workspace count; otherwise
// ref is stale — cmux reuses a closed workspace's number, and a restart
// renumbers every workspace — and every seat of place counts. No seat is
// [ErrNotThisSession], and more than one is too, rather than a guess between
// them.
func (c CmuxBackend) seatOf(ctx context.Context, ref string, place Place) (cmuxSeat, error) {
	seats, err := c.seatsFor(ctx, ref, place)
	if err != nil {
		return cmuxSeat{}, err
	}
	workspace, _ := splitCmuxRef(ref)
	if own := slices.DeleteFunc(slices.Clone(seats), func(s cmuxSeat) bool { return s.Workspace != workspace }); len(own) > 0 {
		seats = own
	}
	switch len(seats) {
	case 0:
		return cmuxSeat{}, fmt.Errorf("%w: no tab %q in a workspace titled %q", ErrNotThisSession, place.Tab, place.Workspace)
	case 1:
		return seats[0], nil
	}
	refs := make([]string, len(seats))
	for i, s := range seats {
		refs[i] = s.ref()
	}
	return cmuxSeat{}, fmt.Errorf("%w: %q titles more than one tab (%s)", ErrNotThisSession, place, strings.Join(refs, ", "))
}

// Titled lists every seat of place, in listing order, with the place of its
// workspace counted from 1. A session in the old shape sits in a workspace
// of its own, so the new workspace of its replacement starts at that place.
func (c CmuxBackend) Titled(ctx context.Context, place Place) ([]PlacedRef, error) {
	seats, err := c.seats(ctx, place)
	if err != nil {
		return nil, err
	}
	var out []PlacedRef
	for _, s := range seats {
		out = append(out, PlacedRef{Ref: s.ref(), Position: s.Position})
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
		return "", "", fmt.Sprintf("could not list workspace groups (%v); starting %q ungrouped", err, plan.Place)
	}
	for _, g := range groups {
		if g.Name == plan.Group {
			return g.Ref, plan.Group, ""
		}
	}
	if plan.Anchor == "" {
		return "", "", fmt.Sprintf("no workspace group %q, and no anchor to create one from; starting %q ungrouped", plan.Group, plan.Place)
	}
	ref, err = c.createGroup(ctx, plan.Group, plan.Anchor, plan.GroupMembers)
	if err != nil {
		return "", "", fmt.Sprintf("could not create workspace group %q (%v); starting %q ungrouped", plan.Group, err, plan.Place)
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
	added := map[string]bool{}
	for _, member := range members {
		member, _ = splitCmuxRef(member)
		if added[member] {
			continue
		}
		added[member] = true
		if _, err := c.run(ctx, "workspace-group", "add", "--group", ref, "--workspace", member); err != nil {
			return "", err
		}
	}
	return ref, nil
}

// Find looks for a session at place among the workspaces of the caller's
// window, and returns the reference of the first seat that it finds.
func (c CmuxBackend) Find(ctx context.Context, place Place) (string, bool, error) {
	seats, err := c.seats(ctx, place)
	if err != nil || len(seats) == 0 {
		return "", false, err
	}
	return seats[0].ref(), true, nil
}

// Focus selects the session's own workspace and its tab, raises the window
// that holds it (ACS-97), then activates the cmux application itself through
// Launch Services (ACS-111). Selecting alone changes cmux's own data but
// leaves the human looking at whatever else was frontmost. Once a real click
// in the browser gave it the focus, macOS also refuses cmux's own request to
// raise itself, so focus-window alone is not enough either; "open -b" asks
// Launch Services to activate cmux instead, which macOS grants even then.
// --json on the select itself names the window, so the raise never needs a
// listing of its own for that part.
//
// Focus finds the session's seat with [CmuxBackend.seatOf]: ref when its
// workspace still holds a tab named place.Tab under place.Workspace
// (ACS-137), otherwise a lookup by place. No seat, or more than one, is
// [ErrNotThisSession]. Unlike [CmuxBackend.Close], a mismatch here is never
// final, so there is no reason to guess.
//
// On a platform with no Launch Services (anything but darwin), Focus skips
// the activate step: the workspace still switches, only the window does
// not come to the front on its own. See [Focuser].
func (c CmuxBackend) Focus(ctx context.Context, ref string, place Place) error {
	seat, err := c.seatOf(ctx, ref, place)
	if err != nil {
		return err
	}
	out, err := c.run(ctx, "select-workspace", "--workspace", seat.Workspace, "--json")
	if err != nil {
		return err
	}
	var selected struct {
		WindowRef string `json:"window_ref"`
	}
	if err := json.Unmarshal([]byte(out), &selected); err != nil {
		return fmt.Errorf("select-workspace --json: %w", err)
	}
	if seat.Surface != "" {
		if _, err := c.run(ctx, "focus-panel", "--panel", seat.Surface, "--workspace", seat.Workspace); err != nil {
			return err
		}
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

// Wake types message into the tab of the session at place and submits it
// (ACS-140). It finds the tab with [CmuxBackend.seatOf], so a wake never
// reaches another tab of the same workspace, and never a session that it
// cannot confirm is the right one: it refuses with [ErrNotThisSession] when
// no tab, or more than one, is the session's.
//
// The text and the Enter are two keystrokes: `cmux send` types the text with
// no line break, and after [wakeSettleDelay] `cmux send-key enter` submits
// it. A text and an Enter that reach the harness in one write can be taken
// as a paste, and the Enter then stays in the input box as a line break. An
// idle session starts a new turn with the submitted message, and a busy one
// queues it for after the current turn.
func (c CmuxBackend) Wake(ctx context.Context, ref string, place Place, message string) error {
	seat, err := c.seatOf(ctx, ref, place)
	if err != nil {
		return err
	}
	if _, err = c.run(ctx, append(append([]string{"send"}, seat.target()...), message)...); err != nil {
		return err
	}
	time.Sleep(c.settleDelay())
	return c.enter(ctx, seat)
}

// wakeSettleDelay is the pause between the typed text and the Enter of a
// wake. A harness takes input that arrives in one burst as a paste, and a
// paste does not submit; the pause lets the burst end, so the Enter that
// follows is a key press of its own.
const wakeSettleDelay = 400 * time.Millisecond

// settleDelay returns [wakeSettleDelay], or the delay that a test sets.
func (c CmuxBackend) settleDelay() time.Duration {
	if c.settle != nil {
		return *c.settle
	}
	return wakeSettleDelay
}

// enter sends the Enter key to seat as a key event of its own.
func (c CmuxBackend) enter(ctx context.Context, seat cmuxSeat) error {
	_, err := c.run(ctx, append(append([]string{"send-key"}, seat.target()...), "enter")...)
	return err
}

// Nudge is the second net for [CmuxBackend.Wake]: it reads the screen of
// the tab Wake typed into and, if the harness's input box still holds
// message ([inputHolds]), sends the Enter key once (`cmux send-key enter`). A
// message that the harness did not submit stays in the box; a submitted one
// leaves it.
// It finds the tab the way Wake does, so it never touches a session that
// is not the session at place.
func (c CmuxBackend) Nudge(ctx context.Context, ref string, place Place, message string) (bool, error) {
	seat, err := c.seatOf(ctx, ref, place)
	if err != nil {
		return false, err
	}
	screen, err := c.run(ctx, append([]string{"read-screen"}, seat.target()...)...)
	if err != nil {
		return false, err
	}
	if !inputHolds(screen, message) {
		return false, nil
	}
	if err := c.enter(ctx, seat); err != nil {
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

// Confirm reads the screen of the tab that ref names, retrying a few times:
// a workspace that was just created is not always ready right away.
func (c CmuxBackend) Confirm(ctx context.Context, ref string) (bool, error) {
	var lastErr error
	for i := range cmuxConfirmAttempts {
		if i > 0 {
			time.Sleep(c.confirmDelay)
		}
		workspace, surface := splitCmuxRef(ref)
		args := []string{"read-screen", "--workspace", workspace}
		if surface != "" {
			args = append(args, "--surface", surface)
		}
		if _, err := c.run(ctx, args...); err == nil {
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

// cmuxLastSurfaceMarkers are substrings of cmux's own error text for a
// close-surface of the only surface left in its workspace, as cmux 0.64.25
// prints it: "invalid_state: Cannot close the last surface". The listing that
// [CmuxBackend.Close] reads can still show a tab that the previous call just
// closed, so a tab that the listing counts as one of two can already be the
// last.
var cmuxLastSurfaceMarkers = []string{"cannot close the last surface"}

// cmuxLastSurface reports whether err is cmux's refusal to close the last
// surface of a workspace, as [cmuxLastSurfaceMarkers] classify it.
func cmuxLastSurface(err error) bool { return cmuxSays(err, cmuxLastSurfaceMarkers) }

// cmuxGone reports whether err is cmux's answer for a workspace that no
// longer exists, as [cmuxGoneMarkers] classify it.
func cmuxGone(err error) bool { return cmuxSays(err, cmuxGoneMarkers) }

// A cmuxWorkspaceRow is one workspace of `cmux list-workspaces --json`: its
// reference, its custom title and its description. A row cmux gave no custom
// title to comes back with CustomTitle "" — a JSON null unmarshals to the
// field's zero value, without error.
type cmuxWorkspaceRow struct {
	Ref         string `json:"ref"`
	CustomTitle string `json:"custom_title"`
	Description string `json:"description"`
	Index       int    `json:"index"`
}

// cmuxWorkspaceListing is the shape of `cmux list-workspaces --json`.
type cmuxWorkspaceListing struct {
	Workspaces []cmuxWorkspaceRow `json:"workspaces"`
}

// listWorkspacesJSON asks cmux's own workspace listing, in JSON form, which
// carries each row's custom_title separately from whatever title cmux falls
// back to displaying for a row that has none.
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

// byPlace returns the first row in l that is the workspace of place; see
// [workspaceOf].
func (l cmuxWorkspaceListing) byPlace(place Place) (cmuxWorkspaceRow, bool) {
	for _, w := range l.Workspaces {
		if workspaceOf(w.CustomTitle, place) {
			return w, true
		}
	}
	return cmuxWorkspaceRow{}, false
}

// workspaceOf reports whether rowTitle is the title of place's workspace:
// the title itself, or one that ends in place's key after a space or is
// the key, which is the same workspace under an emoji that has since
// changed.
func workspaceOf(rowTitle string, place Place) bool {
	if titleMatches(rowTitle, place.Workspace) {
		return true
	}
	return place.Key != "" && (rowTitle == place.Key || strings.HasSuffix(rowTitle, " "+place.Key))
}

// titleMatches reports whether rowTitle, a row's own custom_title from
// cmux's listing, is title. A row with no custom title of its own
// (rowTitle == "") never matches, even against an empty title: a workspace
// cmux gave no title to is never "this session's own".
func titleMatches(rowTitle, title string) bool {
	return rowTitle != "" && rowTitle == title
}

// Close closes the session at place that ref names, and only it. It picks
// the seat with the listing: the one that ref names exactly, else a seat in
// ref's workspace, else the first seat of place — ref is stale when cmux
// renumbered it after a restart (ACS-104) or reused the number for an
// unrelated session (ACS-107). With no seat anywhere, Close reports
// [CloseGone] without running anything on a reference that the listing never
// confirmed as this session's own.
//
// A tab closes with close-surface. The last tab of a workspace, and a
// workspace in the old shape, close the whole workspace. A tab that cmux
// refuses to close as the last surface (see [cmuxLastSurfaceMarkers]) closes
// the workspace with it: a task is a workspace, so that surface is the session
// being closed and nothing else.
//
// Once Close has settled on a seat, the close can still fail with cmux's own
// "gone" text: the listing and the close are separate calls, and the seat
// can close in between. That text is classified through [cmuxGoneMarkers], a
// second net, not the only one; any other failure is a genuine error.
func (c CmuxBackend) Close(ctx context.Context, ref string, place Place) (string, error) {
	seats, err := c.seatsFor(ctx, ref, place)
	if err != nil {
		return "", err
	}
	if len(seats) == 0 {
		return CloseGone, nil
	}
	workspace, surface := splitCmuxRef(ref)
	seat := seats[0]
	for _, s := range seats {
		if s.Workspace == workspace && (s.Surface == surface || surface == "") {
			seat = s
			break
		}
		if s.Workspace == workspace {
			seat = s
		}
	}

	closeWorkspace := []string{"close-workspace", "--workspace", seat.Workspace}
	args := closeWorkspace
	if seat.Surface != "" && seat.Tabs > 1 {
		args = []string{"close-surface", "--workspace", seat.Workspace, "--surface", seat.Surface}
	}
	_, err = c.run(ctx, args...)
	if err != nil && cmuxLastSurface(err) {
		_, err = c.run(ctx, closeWorkspace...)
	}
	if err != nil {
		if cmuxGone(err) {
			return CloseGone, nil
		}
		return "", err
	}
	return CloseClosed, nil
}

// OpenTerminal makes a new cmux workspace named name at dir, with no command,
// and brings it to the front.
func (c CmuxBackend) OpenTerminal(ctx context.Context, name, dir string) error {
	if _, err := c.run(ctx, "new-workspace", "--name", name, "--cwd", dir, "--focus", "true"); err != nil {
		return err
	}
	if runtime.GOOS != "darwin" {
		return nil
	}
	if _, err := c.activate(ctx, c.bundleID()); err != nil {
		return fmt.Errorf("bring cmux to the front: %w", err)
	}
	return nil
}
