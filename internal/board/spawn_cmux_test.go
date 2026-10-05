package board

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
)

// workspaceListFixture is a synthetic `cmux list-workspaces` listing, in the
// exact two-space-separated format cmux prints, with a low, a high and a
// two-digit ref, a selected row, and a title that repeats a word to make
// sure the parser does not stop at the first match.
const workspaceListFixture = "* workspace:1  Group 1  [selected]\n" +
	"  workspace:9  Build Build\n" +
	"  workspace:12  T-1 developer\n"

func TestParseWorkspaces(t *testing.T) {
	got := parseWorkspaces(workspaceListFixture)
	want := []cmuxWorkspace{
		{Ref: "workspace:1", Title: "Group 1", Selected: true},
		{Ref: "workspace:9", Title: "Build Build", Selected: false},
		{Ref: "workspace:12", Title: "T-1 developer", Selected: false},
	}
	if len(got) != len(want) {
		t.Fatalf("parseWorkspaces returned %d rows, want %d: %+v", len(got), len(want), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("row %d = %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestParseWorkspacesIgnoresLinesItDoesNotUnderstand(t *testing.T) {
	got := parseWorkspaces("\nnot a workspace line\n  workspace:2  OK\n")
	if len(got) != 1 || got[0].Ref != "workspace:2" {
		t.Errorf("got = %+v", got)
	}
}

func TestCmuxBackendFind(t *testing.T) {
	b := CmuxBackend{run: func(_ context.Context, args ...string) (string, error) {
		if len(args) != 1 || args[0] != "list-workspaces" {
			t.Fatalf("Find ran %v, want [list-workspaces]", args)
		}
		return workspaceListFixture, nil
	}}

	ref, found, err := b.Find(context.Background(), "T-1 developer")
	if err != nil || !found || ref != "workspace:12" {
		t.Errorf("Find = %q, %v, %v", ref, found, err)
	}

	_, found, err = b.Find(context.Background(), "no such title")
	if err != nil || found {
		t.Errorf("Find of an unknown title = _, %v, %v", found, err)
	}
}

// newFocusFake returns a [CmuxBackend] whose run and activate steps all
// succeed, recording every call — cmux's own and the final "open" activate
// (ACS-111) alike — into one ordered list, and reading CMUX_BUNDLE_ID from
// env.
func newFocusFake(calls *[][]string, env map[string]string) CmuxBackend {
	return CmuxBackend{
		run: func(_ context.Context, args ...string) (string, error) {
			*calls = append(*calls, args)
			switch args[0] {
			case "list-workspaces":
				return `{"workspaces":[{"ref":"workspace:12","custom_title":"T-1 developer"}]}`, nil
			case "select-workspace":
				return `{"window_ref":"window:1","workspace_ref":"workspace:12"}`, nil
			}
			return "", nil
		},
		activate: func(_ context.Context, bundleID string) (string, error) {
			*calls = append(*calls, []string{"open", "-b", bundleID})
			return "", nil
		},
		getenv: func(k string) string { return env[k] },
	}
}

// TestCmuxBackendFocus is ACS-111's own acceptance criterion 1: Focus runs
// select-workspace, focus-window and open (ACS-111's activate step) in that
// order, with the bundle id from CMUX_BUNDLE_ID when it is set.
func TestCmuxBackendFocus(t *testing.T) {
	var calls [][]string
	b := newFocusFake(&calls, map[string]string{"CMUX_BUNDLE_ID": "com.example.other"})
	if err := b.Focus(context.Background(), "workspace:12", "T-1 developer"); err != nil {
		t.Fatal(err)
	}
	want := [][]string{
		{"list-workspaces", "--json"},
		{"select-workspace", "--workspace", "workspace:12", "--json"},
		{"focus-window", "--window", "window:1"},
		{"open", "-b", "com.example.other"},
	}
	if len(calls) != len(want) {
		t.Fatalf("Focus ran %d calls, want %d: %v", len(calls), len(want), calls)
	}
	for i := range want {
		if strings.Join(calls[i], " ") != strings.Join(want[i], " ") {
			t.Errorf("call %d = %v, want %v", i, calls[i], want[i])
		}
	}
}

// TestCmuxBackendFocusActivatesTheDefaultBundleWithNoEnv checks the other
// half of ACS-111's first acceptance criterion: with no CMUX_BUNDLE_ID at
// all, Focus activates cmux's own default bundle identifier.
func TestCmuxBackendFocusActivatesTheDefaultBundleWithNoEnv(t *testing.T) {
	var calls [][]string
	b := newFocusFake(&calls, nil)
	if err := b.Focus(context.Background(), "workspace:12", "T-1 developer"); err != nil {
		t.Fatal(err)
	}
	want := []string{"open", "-b", cmuxDefaultBundleID}
	if got := calls[len(calls)-1]; strings.Join(got, " ") != strings.Join(want, " ") {
		t.Errorf("final call = %v, want %v", got, want)
	}
}

// TestCmuxBackendFocusPropagatesTheActivateError checks that a failed
// activate (ACS-111) — the request that raises cmux even after a real click
// gave another application focus — comes back as Focus's own error, in its
// own text.
func TestCmuxBackendFocusPropagatesTheActivateError(t *testing.T) {
	var calls [][]string
	b := newFocusFake(&calls, nil)
	b.activate = func(_ context.Context, bundleID string) (string, error) {
		return "", errors.New("open: application not found")
	}
	err := b.Focus(context.Background(), "workspace:12", "T-1 developer")
	if err == nil || !strings.Contains(err.Error(), "application not found") {
		t.Errorf("Focus err = %v, want it to name the activate's own error", err)
	}
}

// TestCmuxBackendFocusRefusesAMismatchedTitle covers ACS-137's own
// acceptance criterion for a title the fallback still cannot find: a
// reference cmux has since retitled, or reused for an unrelated session,
// with title nowhere else in the listing either, so there is no window left
// to raise. Focus never reaches select-workspace once both checks fail.
func TestCmuxBackendFocusRefusesAMismatchedTitle(t *testing.T) {
	cases := []struct {
		name    string
		listing string
	}{
		{"another title at the reference", `{"workspaces":[{"ref":"workspace:12","custom_title":"someone else's session"}]}`},
		{"no custom title at all", `{"workspaces":[{"ref":"workspace:12","custom_title":null}]}`},
		{"no row for the reference", `{"workspaces":[]}`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var selected bool
			b := CmuxBackend{run: func(_ context.Context, args ...string) (string, error) {
				if args[0] == "list-workspaces" {
					return c.listing, nil
				}
				selected = true
				return "", nil
			}}
			err := b.Focus(context.Background(), "workspace:12", "T-1 developer")
			if !errors.Is(err, ErrNotThisSession) {
				t.Errorf("Focus err = %v, want ErrNotThisSession", err)
			}
			if err == nil || !strings.Contains(err.Error(), "T-1 developer") {
				t.Errorf("Focus err = %v, want it to name the title", err)
			}
			if selected {
				t.Error("Focus must not select a workspace whose title does not match")
			}
		})
	}
}

// TestCmuxBackendFocusFindsTheTitleUnderAnotherReference is ACS-137's own
// acceptance criterion: ref's own row carries another title (cmux
// renumbered, or reused ref for an unrelated session), but title is still
// in the listing, under a different reference — the same fallback
// [CmuxBackend.Close] already had. Focus selects that other reference
// instead of ref, and the raise (focus-window, ACS-97) and the activate
// (open -b, ACS-111) both follow through on it too.
func TestCmuxBackendFocusFindsTheTitleUnderAnotherReference(t *testing.T) {
	var calls [][]string
	b := newFocusFake(&calls, nil)
	b.run = func(ctx context.Context, args ...string) (string, error) {
		calls = append(calls, args)
		switch args[0] {
		case "list-workspaces":
			return `{"workspaces":[
				{"ref":"workspace:12","custom_title":"someone else's session"},
				{"ref":"workspace:6","custom_title":"T-1 developer"}
			]}`, nil
		case "select-workspace":
			return `{"window_ref":"window:6"}`, nil
		}
		return "", nil
	}
	if err := b.Focus(context.Background(), "workspace:12", "T-1 developer"); err != nil {
		t.Fatal(err)
	}
	want := [][]string{
		{"list-workspaces", "--json"},
		{"select-workspace", "--workspace", "workspace:6", "--json"},
		{"focus-window", "--window", "window:6"},
		{"open", "-b", cmuxDefaultBundleID},
	}
	if len(calls) != len(want) {
		t.Fatalf("Focus ran %d calls, want %d: %v", len(calls), len(want), calls)
	}
	for i := range want {
		if strings.Join(calls[i], " ") != strings.Join(want[i], " ") {
			t.Errorf("call %d = %v, want %v (workspace:12 must never be selected or raised)", i, calls[i], want[i])
		}
	}
}

// TestCmuxBackendFocusRefusesTwoRowsWithTheSameTitle is ACS-137's own
// acceptance criterion for an ambiguous fallback: ref's own row does not
// carry title, and title sits on two rows of the listing at once. Focus
// refuses rather than guess between them, naming both references, and
// never reaches select-workspace.
func TestCmuxBackendFocusRefusesTwoRowsWithTheSameTitle(t *testing.T) {
	var selected bool
	b := CmuxBackend{run: func(_ context.Context, args ...string) (string, error) {
		if args[0] == "list-workspaces" {
			return `{"workspaces":[
				{"ref":"workspace:12","custom_title":"someone else's session"},
				{"ref":"workspace:6","custom_title":"T-1 developer"},
				{"ref":"workspace:9","custom_title":"T-1 developer"}
			]}`, nil
		}
		selected = true
		return "", nil
	}}
	err := b.Focus(context.Background(), "workspace:12", "T-1 developer")
	if !errors.Is(err, ErrNotThisSession) {
		t.Errorf("Focus err = %v, want ErrNotThisSession", err)
	}
	if err == nil || !strings.Contains(err.Error(), "workspace:6") || !strings.Contains(err.Error(), "workspace:9") {
		t.Errorf("Focus err = %v, want it to name both workspace:6 and workspace:9", err)
	}
	if selected {
		t.Error("Focus must not select either row once title is ambiguous")
	}
}

// TestCmuxBackendFocusStopsAtARefusedSelect checks that a select-workspace
// failure comes back as Focus's own error, in cmux's own text, and that
// Focus never goes on to raise a window over a workspace it could not even
// select.
func TestCmuxBackendFocusStopsAtARefusedSelect(t *testing.T) {
	raised := false
	b := CmuxBackend{run: func(_ context.Context, args ...string) (string, error) {
		switch args[0] {
		case "list-workspaces":
			return `{"workspaces":[{"ref":"workspace:99","custom_title":"T-1 developer"}]}`, nil
		case "select-workspace":
			return "", errors.New("no such workspace")
		}
		raised = true
		return "", nil
	}}
	err := b.Focus(context.Background(), "workspace:99", "T-1 developer")
	if err == nil || !strings.Contains(err.Error(), "no such workspace") {
		t.Errorf("Focus err = %v, want it to name the select's own error", err)
	}
	if raised {
		t.Error("Focus must not raise a window once the select itself failed")
	}
}

// TestCmuxBackendFocusPropagatesTheRaisesError checks that a selected
// workspace whose window will not raise still reports cmux's own error
// text, not a generic one.
func TestCmuxBackendFocusPropagatesTheRaisesError(t *testing.T) {
	b := CmuxBackend{run: func(_ context.Context, args ...string) (string, error) {
		switch args[0] {
		case "list-workspaces":
			return `{"workspaces":[{"ref":"workspace:12","custom_title":"T-1 developer"}]}`, nil
		case "select-workspace":
			return `{"window_ref":"window:1"}`, nil
		}
		return "", errors.New("no such window")
	}}
	err := b.Focus(context.Background(), "workspace:12", "T-1 developer")
	if err == nil || !strings.Contains(err.Error(), "no such window") {
		t.Errorf("Focus err = %v, want it to name the raise's own error", err)
	}
}

// A [CmuxBackend] must implement [Focuser]: it is what makes the dashboard's
// "jump to a window" button appear for a cmux-backed session.
var _ Focuser = CmuxBackend{}

// A [CmuxBackend] must implement [Waker]: it is what lets agent.spawn
// deliver a wake to a session it only found (ACS-140).
var _ Waker = CmuxBackend{}

func TestCmuxBackendWake(t *testing.T) {
	var calls [][]string
	b := CmuxBackend{run: func(_ context.Context, args ...string) (string, error) {
		calls = append(calls, args)
		if args[0] == "list-workspaces" {
			return `{"workspaces":[{"ref":"workspace:12","custom_title":"T-1 developer"}]}`, nil
		}
		return "", nil
	}}
	if err := b.Wake(context.Background(), "workspace:12", "T-1 developer", "T-1 is now in-progress: read acs show T-1"); err != nil {
		t.Fatal(err)
	}
	want := [][]string{
		{"list-workspaces", "--json"},
		{"send", "--workspace", "workspace:12", `T-1 is now in-progress: read acs show T-1\n`},
	}
	if len(calls) != len(want) {
		t.Fatalf("Wake ran %d calls, want %d: %v", len(calls), len(want), calls)
	}
	for i := range want {
		if strings.Join(calls[i], " ") != strings.Join(want[i], " ") {
			t.Errorf("call %d = %v, want %v", i, calls[i], want[i])
		}
	}
}

var _ WakeNudger = CmuxBackend{}

func TestCmuxBackendNudge(t *testing.T) {
	const msg = "T-1 is now in-progress: read acs show T-1"
	for _, tc := range []struct {
		name, screen string
		wantSend     bool
	}{
		{"unsent in a bordered box", "history\n│ > " + msg + " │\n\n", true},
		{"unsent above the status lines", "─────\n❯ " + msg + "\n─────\n  status\n  ⏵⏵ auto mode\n", true},
		{"submitted: the text is in the history, the box is empty", "❯ " + msg + "\nworking...\n─────\n❯ \n─────\n  status\n", false},
		{"nothing there", "idle\n", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var sends [][]string
			b := CmuxBackend{run: func(_ context.Context, args ...string) (string, error) {
				switch args[0] {
				case "list-workspaces":
					return `{"workspaces":[{"ref":"workspace:12","custom_title":"T-1 developer"}]}`, nil
				case "read-screen":
					return tc.screen, nil
				}
				sends = append(sends, args)
				return "", nil
			}}
			got, err := b.Nudge(context.Background(), "workspace:12", "T-1 developer", msg)
			if err != nil || got != tc.wantSend {
				t.Fatalf("Nudge = %v, %v, want %v", got, err, tc.wantSend)
			}
			if tc.wantSend {
				if len(sends) != 1 || strings.Join(sends[0], " ") != `send --workspace workspace:12 \n` {
					t.Errorf("sent %v, want one bare Enter", sends)
				}
			} else if len(sends) != 0 {
				t.Errorf("sent %v, want nothing", sends)
			}
		})
	}
}

// TestCmuxBackendWakeFindsTheTitleUnderAnotherReference mirrors
// [TestCmuxBackendFocusFindsTheTitleUnderAnotherReference]: ref's own row
// carries another title, but title is still in the listing, under a
// different reference, so Wake types into that reference instead of ref.
func TestCmuxBackendWakeFindsTheTitleUnderAnotherReference(t *testing.T) {
	var calls [][]string
	b := CmuxBackend{run: func(_ context.Context, args ...string) (string, error) {
		calls = append(calls, args)
		if args[0] == "list-workspaces" {
			return `{"workspaces":[
				{"ref":"workspace:12","custom_title":"someone else's session"},
				{"ref":"workspace:6","custom_title":"T-1 developer"}
			]}`, nil
		}
		return "", nil
	}}
	if err := b.Wake(context.Background(), "workspace:12", "T-1 developer", "wake up"); err != nil {
		t.Fatal(err)
	}
	want := [][]string{
		{"list-workspaces", "--json"},
		{"send", "--workspace", "workspace:6", `wake up\n`},
	}
	if len(calls) != len(want) {
		t.Fatalf("Wake ran %d calls, want %d: %v", len(calls), len(want), calls)
	}
	for i := range want {
		if strings.Join(calls[i], " ") != strings.Join(want[i], " ") {
			t.Errorf("call %d = %v, want %v (workspace:12 must never be typed into)", i, calls[i], want[i])
		}
	}
}

// TestCmuxBackendWakeRefusesAMismatchedTitle mirrors
// [TestCmuxBackendFocusRefusesAMismatchedTitle]: with title nowhere else in
// the listing either, Wake never types into any workspace.
func TestCmuxBackendWakeRefusesAMismatchedTitle(t *testing.T) {
	var sent bool
	b := CmuxBackend{run: func(_ context.Context, args ...string) (string, error) {
		if args[0] == "list-workspaces" {
			return `{"workspaces":[{"ref":"workspace:12","custom_title":"someone else's session"}]}`, nil
		}
		sent = true
		return "", nil
	}}
	err := b.Wake(context.Background(), "workspace:12", "T-1 developer", "wake up")
	if !errors.Is(err, ErrNotThisSession) {
		t.Errorf("Wake err = %v, want ErrNotThisSession", err)
	}
	if err == nil || !strings.Contains(err.Error(), "T-1 developer") {
		t.Errorf("Wake err = %v, want it to name the title", err)
	}
	if sent {
		t.Error("Wake must not type into a workspace whose title does not match")
	}
}

// TestCmuxBackendWakePropagatesTheSendError checks that a failed cmux send
// comes back as Wake's own error, in its own text, so agent.spawn can record
// it on WakeError without failing the move.
func TestCmuxBackendWakePropagatesTheSendError(t *testing.T) {
	b := CmuxBackend{run: func(_ context.Context, args ...string) (string, error) {
		if args[0] == "list-workspaces" {
			return `{"workspaces":[{"ref":"workspace:12","custom_title":"T-1 developer"}]}`, nil
		}
		return "", errors.New("cmux is not running")
	}}
	err := b.Wake(context.Background(), "workspace:12", "T-1 developer", "wake up")
	if err == nil || !strings.Contains(err.Error(), "cmux is not running") {
		t.Errorf("Wake err = %v, want it to name send's own error", err)
	}
}

func TestCmuxBackendCallerRef(t *testing.T) {
	b := CmuxBackend{getenv: func(k string) string {
		if k == "CMUX_WORKSPACE_ID" {
			return "workspace:7"
		}
		return ""
	}}
	if ref, ok := b.CallerRef(); !ok || ref != "workspace:7" {
		t.Errorf("CallerRef = %q, %v, want %q, true", ref, ok, "workspace:7")
	}

	b = CmuxBackend{getenv: func(string) string { return "" }}
	if _, ok := b.CallerRef(); ok {
		t.Error("CallerRef must report false when CMUX_WORKSPACE_ID is empty")
	}
}

func TestCmuxBackendFindPropagatesAnError(t *testing.T) {
	b := CmuxBackend{run: func(context.Context, ...string) (string, error) {
		return "", errors.New("cmux is not running")
	}}
	if _, _, err := b.Find(context.Background(), "x"); err == nil {
		t.Error("Find must return the error that run returned")
	}
}

func TestCmuxBackendStart(t *testing.T) {
	var gotArgs []string
	b := CmuxBackend{run: func(_ context.Context, args ...string) (string, error) {
		gotArgs = args
		return "OK workspace:37", nil
	}}
	plan := SpawnPlan{Title: "T-1 developer", Cwd: "/work/T-1", ScriptFile: "/board/prompts/x.sh"}

	started, err := b.Start(context.Background(), plan)
	if err != nil {
		t.Fatal(err)
	}
	if started.Ref != "workspace:37" {
		t.Errorf("ref = %q", started.Ref)
	}
	if started.Group != "" || started.Warning != "" {
		t.Errorf("Group = %q, Warning = %q, want both empty: plan.Group is unset", started.Group, started.Warning)
	}
	want := []string{"new-workspace", "--name", "T-1 developer", "--cwd", "/work/T-1", "--focus", "false", "--command", "sh " + shQuote("/board/prompts/x.sh")}
	if strings.Join(gotArgs, "\x00") != strings.Join(want, "\x00") {
		t.Errorf("args = %#v, want %#v", gotArgs, want)
	}
}

func TestCmuxBackendStartRefusesUnexpectedOutput(t *testing.T) {
	b := CmuxBackend{run: func(context.Context, ...string) (string, error) { return "something odd", nil }}
	if _, err := b.Start(context.Background(), SpawnPlan{}); err == nil {
		t.Error("Start must refuse output that does not start with \"OK \"")
	}
}

// cmuxCall is one call [scriptedCmux] recorded.
type cmuxCall struct{ args []string }

// scriptedCmux returns a [CmuxBackend] run func driven by responses, keyed
// by the call's first two args (for example "workspace-group list"). A
// response with a non-nil err is returned as an error instead of output. An
// unscripted call fails the test outright, so a test only ever lists the
// calls its scenario expects. *calls records every call, in order, so a
// test can also check the exact sequence and the exact args of each one.
func scriptedCmux(t *testing.T, calls *[]cmuxCall, responses map[string]struct {
	out string
	err error
}) func(context.Context, ...string) (string, error) {
	t.Helper()
	return func(_ context.Context, args ...string) (string, error) {
		*calls = append(*calls, cmuxCall{args: args})
		key := strings.Join(args[:min(2, len(args))], " ")
		r, ok := responses[key]
		if !ok {
			t.Fatalf("unscripted cmux call: %v", args)
		}
		return r.out, r.err
	}
}

// TestCmuxBackendStartJoinsAnExistingGroup proves the "found" case: Start
// looks the group up by name, finds it, and joins the new workspace to it
// with no attempt to create anything.
func TestCmuxBackendStartJoinsAnExistingGroup(t *testing.T) {
	var calls []cmuxCall
	b := CmuxBackend{run: scriptedCmux(t, &calls, map[string]struct {
		out string
		err error
	}{
		"workspace-group list": {out: `{"groups":[{"ref":"workspace_group:4","name":"ACS"},{"ref":"workspace_group:9","name":"Other"}]}`},
		"new-workspace --name": {out: "OK workspace:99"},
	})}
	plan := SpawnPlan{Title: "T-1 developer", Cwd: "/work/T-1", ScriptFile: "/x.sh", Group: "ACS"}

	started, err := b.Start(context.Background(), plan)
	if err != nil {
		t.Fatal(err)
	}
	if started.Ref != "workspace:99" || started.Group != "ACS" || started.Warning != "" {
		t.Errorf("started = %+v", started)
	}
	if len(calls) != 2 {
		t.Fatalf("calls = %+v, want exactly 2: no create, no add", calls)
	}
	want := []string{"new-workspace", "--name", "T-1 developer", "--cwd", "/work/T-1", "--focus", "false",
		"--command", "sh " + shQuote("/x.sh"), "--group", "workspace_group:4", "--group-placement", "end"}
	if strings.Join(calls[1].args, "\x00") != strings.Join(want, "\x00") {
		t.Errorf("new-workspace args = %#v, want %#v", calls[1].args, want)
	}
}

// TestCmuxBackendStartCreatesAGroupFromTheAnchor proves the "not found, with
// an anchor" case: Start creates the group from plan.Anchor, adds each of
// plan.GroupMembers to it, and only then joins the new workspace to it.
func TestCmuxBackendStartCreatesAGroupFromTheAnchor(t *testing.T) {
	var calls []cmuxCall
	b := CmuxBackend{run: scriptedCmux(t, &calls, map[string]struct {
		out string
		err error
	}{
		"workspace-group list":   {out: `{"groups":[]}`},
		"workspace-group create": {out: "OK workspace_group:9"},
		"workspace-group add":    {out: "OK"},
		"new-workspace --name":   {out: "OK workspace:100"},
	})}
	plan := SpawnPlan{
		Title: "T-1 developer", Cwd: "/work/T-1", ScriptFile: "/x.sh",
		Group: "ACS", Anchor: "workspace:1", GroupMembers: []string{"workspace:5", "workspace:6"},
	}

	started, err := b.Start(context.Background(), plan)
	if err != nil {
		t.Fatal(err)
	}
	if started.Ref != "workspace:100" || started.Group != "ACS" || started.Warning != "" {
		t.Errorf("started = %+v", started)
	}
	if len(calls) != 5 {
		t.Fatalf("calls = %+v, want list, create, two adds, new-workspace (5 calls)", calls)
	}
	wantCreate := []string{"workspace-group", "create", "--name", "ACS", "--from", "workspace:1"}
	if strings.Join(calls[1].args, "\x00") != strings.Join(wantCreate, "\x00") {
		t.Errorf("create args = %#v, want %#v", calls[1].args, wantCreate)
	}
	wantAdd1 := []string{"workspace-group", "add", "--group", "workspace_group:9", "--workspace", "workspace:5"}
	if strings.Join(calls[2].args, "\x00") != strings.Join(wantAdd1, "\x00") {
		t.Errorf("first add args = %#v, want %#v", calls[2].args, wantAdd1)
	}
	wantAdd2 := []string{"workspace-group", "add", "--group", "workspace_group:9", "--workspace", "workspace:6"}
	if strings.Join(calls[3].args, "\x00") != strings.Join(wantAdd2, "\x00") {
		t.Errorf("second add args = %#v, want %#v", calls[3].args, wantAdd2)
	}
}

// TestCmuxBackendStartWithNoGroupAndNoAnchorWarnsAndStartsUngrouped proves
// the fallback that needs no failure at all: no group of that name exists,
// and there is no anchor to create one from, so Start starts the workspace
// ungrouped and reports why, without failing the spawn.
func TestCmuxBackendStartWithNoGroupAndNoAnchorWarnsAndStartsUngrouped(t *testing.T) {
	var calls []cmuxCall
	b := CmuxBackend{run: scriptedCmux(t, &calls, map[string]struct {
		out string
		err error
	}{
		"workspace-group list": {out: `{"groups":[]}`},
		"new-workspace --name": {out: "OK workspace:1"},
	})}
	plan := SpawnPlan{Title: "T-1 developer", Cwd: "/work/T-1", ScriptFile: "/x.sh", Group: "ACS"}

	started, err := b.Start(context.Background(), plan)
	if err != nil {
		t.Fatal(err)
	}
	if started.Ref != "workspace:1" {
		t.Errorf("Ref = %q, want the workspace to start anyway", started.Ref)
	}
	if started.Group != "" {
		t.Errorf("Group = %q, want empty: it started ungrouped", started.Group)
	}
	if started.Warning == "" {
		t.Error("Warning must explain why it started ungrouped")
	}
	for _, a := range calls[len(calls)-1].args {
		if a == "--group" {
			t.Error("new-workspace must not be given --group when nothing was found to join")
		}
	}
}

// TestCmuxBackendStartFallsBackWhenListingGroupsFails proves that a failing
// group command is a warning, never a failed spawn.
func TestCmuxBackendStartFallsBackWhenListingGroupsFails(t *testing.T) {
	var calls []cmuxCall
	b := CmuxBackend{run: scriptedCmux(t, &calls, map[string]struct {
		out string
		err error
	}{
		"workspace-group list": {err: errors.New("cmux is not running")},
		"new-workspace --name": {out: "OK workspace:1"},
	})}
	plan := SpawnPlan{Title: "T-1 developer", Cwd: "/work/T-1", ScriptFile: "/x.sh", Group: "ACS", Anchor: "workspace:1"}

	started, err := b.Start(context.Background(), plan)
	if err != nil {
		t.Fatalf("a failing group command must not fail the spawn: %v", err)
	}
	if started.Group != "" || started.Warning == "" {
		t.Errorf("started = %+v, want ungrouped with a warning", started)
	}
}

// TestCmuxBackendStartFallsBackWhenCreatingTheGroupFails covers the other
// failing command: the group is not found, an anchor is given, but
// creating it from that anchor fails.
func TestCmuxBackendStartFallsBackWhenCreatingTheGroupFails(t *testing.T) {
	b := CmuxBackend{run: func(_ context.Context, args ...string) (string, error) {
		switch {
		case args[0] == "workspace-group" && args[1] == "list":
			return `{"groups":[]}`, nil
		case args[0] == "workspace-group" && args[1] == "create":
			return "", errors.New("workspace not found")
		case args[0] == "new-workspace":
			return "OK workspace:1", nil
		}
		t.Fatalf("unscripted cmux call: %v", args)
		return "", nil
	}}
	plan := SpawnPlan{Title: "T-1 developer", Cwd: "/work/T-1", ScriptFile: "/x.sh", Group: "ACS", Anchor: "workspace:1"}

	started, err := b.Start(context.Background(), plan)
	if err != nil {
		t.Fatalf("a failing group command must not fail the spawn: %v", err)
	}
	if started.Group != "" || started.Warning == "" {
		t.Errorf("started = %+v, want ungrouped with a warning", started)
	}
}

// TestCmuxBackendStartWithGroupOffNeverCallsAGroupCommand proves that
// plan.Group == "" (acs.yaml's group: "") skips the whole group machinery:
// only new-workspace ever runs.
func TestCmuxBackendStartWithGroupOffNeverCallsAGroupCommand(t *testing.T) {
	var calls []cmuxCall
	b := CmuxBackend{run: scriptedCmux(t, &calls, map[string]struct {
		out string
		err error
	}{
		"new-workspace --name": {out: "OK workspace:1"},
	})}
	plan := SpawnPlan{Title: "T-1 developer", Cwd: "/work/T-1", ScriptFile: "/x.sh", Anchor: "workspace:1", GroupMembers: []string{"workspace:5"}}

	started, err := b.Start(context.Background(), plan)
	if err != nil {
		t.Fatal(err)
	}
	if started.Group != "" || started.Warning != "" {
		t.Errorf("started = %+v, want no group and no warning", started)
	}
	if len(calls) != 1 {
		t.Fatalf("calls = %+v, want exactly the one new-workspace call: group: \"\" must call no group command", calls)
	}
}

func TestCmuxBackendConfirmSucceedsAfterARetry(t *testing.T) {
	attempts := 0
	b := CmuxBackend{run: func(context.Context, ...string) (string, error) {
		attempts++
		if attempts < 3 {
			return "", errors.New("internal_error: Failed to read terminal text")
		}
		return "screen text", nil
	}}
	ok, err := b.Confirm(context.Background(), "workspace:1")
	if err != nil || !ok {
		t.Errorf("Confirm = %v, %v", ok, err)
	}
	if attempts != 3 {
		t.Errorf("attempts = %d, want 3", attempts)
	}
}

func TestCmuxBackendConfirmGivesUpAfterItsAttemptBudget(t *testing.T) {
	attempts := 0
	failure := errors.New("internal_error: Failed to read terminal text")
	b := CmuxBackend{run: func(context.Context, ...string) (string, error) {
		attempts++
		return "", failure
	}}
	ok, err := b.Confirm(context.Background(), "workspace:1")
	if ok || !errors.Is(err, failure) {
		t.Errorf("Confirm = %v, %v", ok, err)
	}
	if attempts != cmuxConfirmAttempts {
		t.Errorf("attempts = %d, want %d", attempts, cmuxConfirmAttempts)
	}
}

// TestCmuxBackendCloseClosesWhenTheTitleMatches is ACS-107's own first
// acceptance criterion: ref's own row in the listing carries title, so
// Close closes ref directly.
func TestCmuxBackendCloseClosesWhenTheTitleMatches(t *testing.T) {
	var closeArgs []string
	b := CmuxBackend{run: func(_ context.Context, args ...string) (string, error) {
		switch args[0] {
		case "list-workspaces":
			return `{"workspaces":[{"ref":"workspace:44","custom_title":"T-1 developer"}]}`, nil
		case "close-workspace":
			closeArgs = args
			return "OK workspace:44", nil
		default:
			t.Fatalf("unexpected command %v", args)
			return "", nil
		}
	}}
	result, err := b.Close(context.Background(), "workspace:44", "T-1 developer")
	if err != nil || result != CloseClosed {
		t.Errorf("Close = %q, %v, want %q", result, err, CloseClosed)
	}
	want := []string{"close-workspace", "--workspace", "workspace:44"}
	if strings.Join(closeArgs, " ") != strings.Join(want, " ") {
		t.Errorf("close-workspace args = %v, want %v", closeArgs, want)
	}
}

// TestCmuxBackendCloseFindsTheTitleUnderAnotherReference is ACS-107's own
// second acceptance criterion: ref's own row carries another title (cmux
// reused the number for an unrelated session), but title is still in the
// listing, under a different reference — the restart case ACS-104 built,
// now settled inside Close itself. Close closes that other reference
// instead, never ref.
func TestCmuxBackendCloseFindsTheTitleUnderAnotherReference(t *testing.T) {
	var closeArgs []string
	b := CmuxBackend{run: func(_ context.Context, args ...string) (string, error) {
		switch args[0] {
		case "list-workspaces":
			return `{"workspaces":[
				{"ref":"workspace:44","custom_title":"someone else's session"},
				{"ref":"workspace:6","custom_title":"T-1 developer"}
			]}`, nil
		case "close-workspace":
			closeArgs = args
			return "OK workspace:6", nil
		default:
			t.Fatalf("unexpected command %v", args)
			return "", nil
		}
	}}
	result, err := b.Close(context.Background(), "workspace:44", "T-1 developer")
	if err != nil || result != CloseClosed {
		t.Errorf("Close = %q, %v, want %q", result, err, CloseClosed)
	}
	want := []string{"close-workspace", "--workspace", "workspace:6"}
	if strings.Join(closeArgs, " ") != strings.Join(want, " ") {
		t.Errorf("close-workspace args = %v, want %v (workspace:44 must never be closed)", closeArgs, want)
	}
}

// TestCmuxBackendCloseReportsGoneWhenTheTitleIsNowhere is ACS-107's own
// third acceptance criterion: ref's own row carries another title, and
// title is not in the listing at all, so Close gives up as gone without
// ever running close-workspace.
func TestCmuxBackendCloseReportsGoneWhenTheTitleIsNowhere(t *testing.T) {
	var closeCalled bool
	b := CmuxBackend{run: func(_ context.Context, args ...string) (string, error) {
		switch args[0] {
		case "list-workspaces":
			return `{"workspaces":[{"ref":"workspace:44","custom_title":"someone else's session"}]}`, nil
		case "close-workspace":
			closeCalled = true
			return "OK workspace:44", nil
		default:
			t.Fatalf("unexpected command %v", args)
			return "", nil
		}
	}}
	result, err := b.Close(context.Background(), "workspace:44", "T-1 developer")
	if err != nil || result != CloseGone {
		t.Errorf("Close = %q, %v, want %q", result, err, CloseGone)
	}
	if closeCalled {
		t.Error("Close must not run close-workspace once title is nowhere in the listing")
	}
}

// TestCmuxBackendCloseNeverClosesARowWithNoCustomTitle is ACS-107's own
// fourth acceptance criterion: ref's own row carries no custom title at
// all (cmux gave it none), which is a mismatch like any other — Close must
// not treat an untitled row as "this session's own" just because it is the
// only row for ref.
func TestCmuxBackendCloseNeverClosesARowWithNoCustomTitle(t *testing.T) {
	var closeCalled bool
	b := CmuxBackend{run: func(_ context.Context, args ...string) (string, error) {
		switch args[0] {
		case "list-workspaces":
			return `{"workspaces":[{"ref":"workspace:44","custom_title":null}]}`, nil
		case "close-workspace":
			closeCalled = true
			return "OK workspace:44", nil
		default:
			t.Fatalf("unexpected command %v", args)
			return "", nil
		}
	}}
	result, err := b.Close(context.Background(), "workspace:44", "T-1 developer")
	if err != nil || result != CloseGone {
		t.Errorf("Close = %q, %v, want %q", result, err, CloseGone)
	}
	if closeCalled {
		t.Error("Close must not close a row with no custom title")
	}
}

// TestCmuxBackendClosePropagatesAListingFailure proves that Close, unable
// to verify title at all, refuses rather than closing blind: only a
// confirmed match, from the listing, ever reaches close-workspace.
func TestCmuxBackendClosePropagatesAListingFailure(t *testing.T) {
	failure := errors.New("cmux: connection refused")
	b := CmuxBackend{run: func(_ context.Context, args ...string) (string, error) {
		if args[0] == "close-workspace" {
			t.Fatal("Close must not run close-workspace once the listing itself failed")
		}
		return "", failure
	}}
	_, err := b.Close(context.Background(), "workspace:44", "T-1 developer")
	if !errors.Is(err, failure) {
		t.Errorf("err = %v, want it to wrap %v", err, failure)
	}
}

// TestCmuxBackendCloseFallsBackToTheErrorTextForARaceAfterTheListing proves
// the second net: the listing and the close-workspace call are two
// separate cmux calls, and the workspace can close in between; that race is
// still [CloseGone], not a failure. Both error strings here are copied
// verbatim from a live cmux, closing a workspace already closed and a
// reference from before a restart, that this PR's own description records:
// "not_found: Workspace not found" and "invalid_params: Missing or invalid
// workspace_id", the text D16 guessed at without ever trying it for real.
func TestCmuxBackendCloseFallsBackToTheErrorTextForARaceAfterTheListing(t *testing.T) {
	cases := []struct {
		name    string
		errText string
	}{
		{"already closed", "cmux close-workspace: exit status 1: Error: not_found: Workspace not found"},
		{"from before a restart", "cmux close-workspace: exit status 1: Error: invalid_params: Missing or invalid workspace_id"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			b := CmuxBackend{run: func(_ context.Context, args ...string) (string, error) {
				switch args[0] {
				case "list-workspaces":
					return `{"workspaces":[{"ref":"workspace:44","custom_title":"T-1 developer"}]}`, nil
				case "close-workspace":
					return "", errors.New(c.errText)
				default:
					t.Fatalf("unexpected command %v", args)
					return "", nil
				}
			}}
			result, err := b.Close(context.Background(), "workspace:44", "T-1 developer")
			if err != nil || result != CloseGone {
				t.Errorf("Close = %q, %v, want %q from the error text", result, err, CloseGone)
			}
		})
	}
}

// TestCmuxBackendClosePropagatesAGenuineFailure proves that an error
// close-workspace gives that matches none of [cmuxGoneMarkers] still
// refuses: only a confirmed absence, from the listing or from the error
// text, is not a failure.
func TestCmuxBackendClosePropagatesAGenuineFailure(t *testing.T) {
	failure := errors.New("internal_error: something else entirely")
	b := CmuxBackend{run: func(_ context.Context, args ...string) (string, error) {
		switch args[0] {
		case "list-workspaces":
			return `{"workspaces":[{"ref":"workspace:44","custom_title":"T-1 developer"}]}`, nil
		case "close-workspace":
			return "", failure
		default:
			t.Fatalf("unexpected command %v", args)
			return "", nil
		}
	}}
	_, err := b.Close(context.Background(), "workspace:44", "T-1 developer")
	if !errors.Is(err, failure) {
		t.Errorf("err = %v, want it to wrap %v", err, failure)
	}
}

// TestCmuxBackendTitledListsEveryWorkspaceWithThePlace proves that Titled
// returns each workspace that carries the title, with its place counted
// from 1, and nothing for an untitled one.
func TestCmuxBackendTitledListsEveryWorkspaceWithThePlace(t *testing.T) {
	var calls []cmuxCall
	b := CmuxBackend{run: scriptedCmux(t, &calls, map[string]struct {
		out string
		err error
	}{
		"list-workspaces --json": {out: `{"workspaces":[
			{"ref":"workspace:1","custom_title":"other","index":0},
			{"ref":"workspace:5","custom_title":"T-1 developer","index":1},
			{"ref":"workspace:6","custom_title":null,"index":2},
			{"ref":"workspace:8","custom_title":"T-1 developer","index":3}]}`},
	})}
	got, err := b.Titled(context.Background(), "T-1 developer")
	if err != nil {
		t.Fatal(err)
	}
	want := []PlacedRef{{Ref: "workspace:5", Position: 2}, {Ref: "workspace:8", Position: 4}}
	if !slices.Equal(got, want) {
		t.Errorf("Titled = %+v, want %+v", got, want)
	}
}

// TestCmuxBackendStartMovesTheWorkspaceToItsPlace proves that a plan with a
// Position reorders the new workspace to that place, counted from 0 by cmux,
// and that a failure of the move is a warning, not an error.
func TestCmuxBackendStartMovesTheWorkspaceToItsPlace(t *testing.T) {
	var calls []cmuxCall
	b := CmuxBackend{run: scriptedCmux(t, &calls, map[string]struct {
		out string
		err error
	}{
		"new-workspace --name":          {out: "OK workspace:99"},
		"reorder-workspace --workspace": {err: errors.New("no such index")},
	})}
	started, err := b.Start(context.Background(), SpawnPlan{Title: "T-1 developer", Cwd: "/w", ScriptFile: "/x.sh", Position: 4})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"reorder-workspace", "--workspace", "workspace:99", "--index", "3"}
	if len(calls) != 2 || strings.Join(calls[1].args, " ") != strings.Join(want, " ") {
		t.Errorf("calls = %+v, want a reorder-workspace to index 3", calls)
	}
	if !strings.Contains(started.Warning, "could not place") {
		t.Errorf("Warning = %q, want a warning about the place", started.Warning)
	}
}
