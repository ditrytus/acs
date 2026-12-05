package board

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// A cmuxFake is a [CmuxBackend] that runs the fake cmux of the tests
// (e2e/support/fake-cmux), with a state file and a call log of its own.
type cmuxFake struct {
	CmuxBackend
	state, log string
	activated  []string
}

// buildFakeCmux makes the fake cmux, once in a run of the package, and returns
// its path. The Makefile rule builds it only when its sources changed.
var buildFakeCmux = sync.OnceValues(func() (string, error) {
	root, err := filepath.Abs("../..")
	if err != nil {
		return "", err
	}
	// The test cache sees the files that a test examines, and not those that
	// make reads. Without this, a changed fake gives a cached result.
	sources, err := filepath.Glob(filepath.Join(root, "e2e", "support", "fake-cmux", "*.go"))
	if err != nil {
		return "", err
	}
	for _, source := range sources {
		if _, err := os.Stat(source); err != nil {
			return "", err
		}
	}
	build := exec.Command("make", "--silent", "--no-print-directory", "bin/fake-cmux")
	build.Dir = root
	if out, err := build.CombinedOutput(); err != nil {
		return "", fmt.Errorf("make bin/fake-cmux: %w\n%s", err, out)
	}
	return filepath.Join(root, "bin", "fake-cmux"), nil
})

// newCmuxFake returns a [cmuxFake] with an empty cmux and one workspace
// group named "acs".
func newCmuxFake(t *testing.T) *cmuxFake {
	t.Helper()
	fake, err := buildFakeCmux()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	f := &cmuxFake{state: filepath.Join(dir, "state.json"), log: filepath.Join(dir, "calls.log")}
	f.seed(t, `{"next":100,"workspaces":[],"groups":[{"ref":"workspace_group:1","name":"acs","members":[]}],"surfaces":{}}`)
	noSettle := time.Duration(0)
	f.CmuxBackend = CmuxBackend{
		settle: &noSettle,
		run: func(ctx context.Context, args ...string) (string, error) {
			cmd := exec.CommandContext(ctx, fake, args...)
			cmd.Env = append(os.Environ(), "CMUX_FAKE_STATE="+f.state, "CMUX_FAKE_LOG="+f.log)
			out, err := cmd.Output()
			if err != nil {
				var exit *exec.ExitError
				if errors.As(err, &exit) {
					return "", errors.New("cmux " + args[0] + ": " + strings.TrimSpace(string(exit.Stderr)))
				}
				return "", err
			}
			return strings.TrimSpace(string(out)), nil
		},
		activate: func(_ context.Context, bundleID string) (string, error) {
			f.activated = append(f.activated, bundleID)
			return "", nil
		},
		getenv: func(string) string { return "" },
	}
	return f
}

func (f *cmuxFake) seed(t *testing.T, state string) {
	t.Helper()
	if err := os.WriteFile(f.state, []byte(state), 0o644); err != nil {
		t.Fatal(err)
	}
}

// calls returns the commands that cmux ran so far, each as its words.
func (f *cmuxFake) calls(t *testing.T) []string {
	t.Helper()
	data, err := os.ReadFile(f.log)
	if err != nil {
		return nil
	}
	var out []string
	for line := range strings.SplitSeq(strings.TrimSpace(string(data)), "\n") {
		var args []string
		if err := json.Unmarshal([]byte(line), &args); err != nil {
			t.Fatal(err)
		}
		out = append(out, strings.Join(args, " "))
	}
	return out
}

// ran reports whether a command that starts with prefix ran.
func (f *cmuxFake) ran(t *testing.T, prefix string) bool {
	t.Helper()
	for _, c := range f.calls(t) {
		if strings.HasPrefix(c, prefix) {
			return true
		}
	}
	return false
}

type fakeWorkspace struct {
	Ref         string `json:"ref"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Surfaces    []struct {
		Ref    string `json:"ref"`
		Title  string `json:"title"`
		Screen string `json:"screen"`
	} `json:"surfaces"`
}

// workspaces returns the workspaces of the fake, in order.
func (f *cmuxFake) workspaces(t *testing.T) []fakeWorkspace {
	t.Helper()
	data, err := os.ReadFile(f.state)
	if err != nil {
		t.Fatal(err)
	}
	var state struct {
		Workspaces []fakeWorkspace `json:"workspaces"`
	}
	if err := json.Unmarshal(data, &state); err != nil {
		t.Fatal(err)
	}
	return state.Workspaces
}

// tabs returns the tab names of the workspace titled title.
func (f *cmuxFake) tabs(t *testing.T, title string) []string {
	t.Helper()
	var out []string
	for _, w := range f.workspaces(t) {
		if w.Title == title {
			for _, s := range w.Surfaces {
				out = append(out, s.Title)
			}
		}
	}
	return out
}

// screen sets what the tab named tab of the workspace titled title shows.
func (f *cmuxFake) screen(t *testing.T, title, tab, text string) {
	t.Helper()
	data, err := os.ReadFile(f.state)
	if err != nil {
		t.Fatal(err)
	}
	var state map[string]any
	if err := json.Unmarshal(data, &state); err != nil {
		t.Fatal(err)
	}
	for _, w := range state["workspaces"].([]any) {
		if w.(map[string]any)["title"] != title {
			continue
		}
		for _, s := range w.(map[string]any)["surfaces"].([]any) {
			if s.(map[string]any)["title"] == tab {
				s.(map[string]any)["screen"] = text
			}
		}
	}
	out, _ := json.Marshal(state)
	f.seed(t, string(out))
}

var (
	taskDeveloper = Place{Workspace: "🕸️ T-1", Tab: "developer", Legacy: "T-1 developer", Key: "T-1", Others: "developer reviewer"}
	taskReviewer  = Place{Workspace: "🕸️ T-1", Tab: "reviewer", Legacy: "T-1 reviewer", Key: "T-1", Others: "developer reviewer"}
)

func planFor(place Place) SpawnPlan {
	return SpawnPlan{
		Place: place, Description: "The task", Cwd: "/work/t-1",
		ScriptFile: "/work/prompts/t-1-" + place.Tab + ".sh", Group: "acs",
	}
}

// Calls that overlap and each add a workspace must leave all of them in the
// state. The long names make each write slow enough for the calls to meet.
func TestFakeCmuxLosesNoChangeUnderOverlappingCalls(t *testing.T) {
	t.Parallel()
	f := newCmuxFake(t)
	name := strings.Repeat("x", 200)
	for range 25 {
		var wg sync.WaitGroup
		for range 4 {
			for _, args := range [][]string{{"new-workspace", "--name", name}, {"list-workspaces", "--json"}} {
				wg.Go(func() {
					if _, err := f.run(context.Background(), args...); err != nil {
						t.Error(err)
					}
				})
			}
		}
		wg.Wait()
		if t.Failed() {
			return
		}
	}
	if got := len(f.workspaces(t)); got != 100 {
		t.Errorf("the fake holds %d workspaces, want the 100 that the calls made", got)
	}
}

func TestCmuxBackendName(t *testing.T) {
	t.Parallel()
	if got := (CmuxBackend{}).Name(); got != "cmux" {
		t.Errorf("Name = %q", got)
	}
}

func TestPlaceString(t *testing.T) {
	t.Parallel()
	if got := taskDeveloper.String(); got != "🕸️ T-1 developer" {
		t.Errorf("String = %q", got)
	}
}

func TestCmuxBackendStartCreatesTheWorkspaceWithItsFirstTab(t *testing.T) {
	t.Parallel()
	f := newCmuxFake(t)
	started, err := f.Start(context.Background(), planFor(taskDeveloper))
	if err != nil {
		t.Fatal(err)
	}
	ws := f.workspaces(t)
	if len(ws) != 1 || ws[0].Title != "🕸️ T-1" || ws[0].Description != "The task" {
		t.Fatalf("workspaces = %+v, want one titled %q with the task's description", ws, "🕸️ T-1")
	}
	if got := f.tabs(t, "🕸️ T-1"); len(got) != 1 || got[0] != "developer" {
		t.Errorf("tabs = %v, want [developer]", got)
	}
	if want := ws[0].Ref + "/" + ws[0].Surfaces[0].Ref; started.Ref != want {
		t.Errorf("Ref = %q, want the workspace and the tab, %q", started.Ref, want)
	}
	if started.Group != "acs" || started.Warning != "" {
		t.Errorf("started = %+v, want it in the group acs and no warning", started)
	}
	if !f.ran(t, "new-workspace --name 🕸️ T-1 --cwd /work/t-1 --focus false --command cd '/work/t-1' && sh '/work/prompts/t-1-developer.sh'") {
		t.Errorf("new-workspace did not change to the working directory before the launcher: %v", f.calls(t))
	}
}

func TestCmuxBackendStartOpensASecondSessionAsATab(t *testing.T) {
	t.Parallel()
	f := newCmuxFake(t)
	if _, err := f.Start(context.Background(), planFor(taskDeveloper)); err != nil {
		t.Fatal(err)
	}
	second := planFor(taskReviewer)
	second.Description = "The renamed task"
	started, err := f.Start(context.Background(), second)
	if err != nil {
		t.Fatal(err)
	}
	ws := f.workspaces(t)
	if len(ws) != 1 {
		t.Fatalf("workspaces = %+v, want the one workspace of the task", ws)
	}
	if got := f.tabs(t, "🕸️ T-1"); len(got) != 2 || got[0] != "developer" || got[1] != "reviewer" {
		t.Errorf("tabs = %v, want developer then reviewer", got)
	}
	if ws[0].Description != "The renamed task" {
		t.Errorf("description = %q, want the task's new title", ws[0].Description)
	}
	if started.Group != "" {
		t.Errorf("Group = %q, want none: the workspace is in its group already", started.Group)
	}
	if want := ws[0].Ref + "/" + ws[0].Surfaces[1].Ref; started.Ref != want {
		t.Errorf("Ref = %q, want %q", started.Ref, want)
	}
}

// set puts value under key in the state of the fake.
func (f *cmuxFake) set(t *testing.T, key string, value any) {
	t.Helper()
	data, err := os.ReadFile(f.state)
	if err != nil {
		t.Fatal(err)
	}
	var state map[string]any
	if err := json.Unmarshal(data, &state); err != nil {
		t.Fatal(err)
	}
	state[key] = value
	out, err := json.Marshal(state)
	if err != nil {
		t.Fatal(err)
	}
	f.seed(t, string(out))
}

// failNext makes the next call of command fail with message, as cmux does for
// a workspace that closed after a listing.
func (f *cmuxFake) failNext(t *testing.T, command, message string) {
	t.Helper()
	f.set(t, "failNext", map[string]string{"command": command, "message": message})
}

func TestCmuxBackendStartReplacesAWorkspaceThatClosedAfterTheListing(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, command string
		plan          func() SpawnPlan
	}{
		{"new-surface", "new-surface", func() SpawnPlan { return planFor(taskReviewer) }},
		{"rename", "workspace-action", func() SpawnPlan {
			p := planFor(taskReviewer)
			p.Place.Workspace = "🕸️ T-1 renamed"
			return p
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newCmuxFake(t)
			if _, err := f.Start(context.Background(), planFor(taskDeveloper)); err != nil {
				t.Fatal(err)
			}
			f.failNext(t, tc.command, "Workspace not found")
			plan := tc.plan()
			started, err := f.Start(context.Background(), plan)
			if err != nil {
				t.Fatalf("Start = %v, want a new workspace", err)
			}
			if !f.ran(t, "new-workspace") {
				t.Fatalf("no new-workspace ran: %v", f.calls(t))
			}
			if started.Ref == "" {
				t.Error("Ref is empty")
			}
			if got := f.tabs(t, plan.Place.Workspace); len(got) != 1 || got[0] != "reviewer" {
				t.Errorf("tabs of the new workspace = %v, want reviewer", got)
			}
		})
	}
}

func TestCmuxBackendStartReturnsAnErrorThatIsNotAGoneAnswer(t *testing.T) {
	t.Parallel()
	f := newCmuxFake(t)
	if _, err := f.Start(context.Background(), planFor(taskDeveloper)); err != nil {
		t.Fatal(err)
	}
	before := len(f.calls(t))
	f.failNext(t, "new-surface", "Workspace crashed")
	_, err := f.Start(context.Background(), planFor(taskReviewer))
	if err == nil {
		t.Fatal("Start = nil, want the error of new-surface")
	}
	if strings.Contains(err.Error(), "may be running") {
		t.Errorf("err = %v, want no word of a running session: cmux answered", err)
	}
	for _, call := range f.calls(t)[before:] {
		if strings.HasPrefix(call, "new-workspace") {
			t.Errorf("Start made a workspace after an error it must return: %v", f.calls(t)[before:])
		}
	}
}

// fault makes every call of command fail with message; with done, cmux does
// the command first.
func (f *cmuxFake) fault(t *testing.T, command, message string, done bool) {
	t.Helper()
	f.set(t, "faults", map[string]any{command: map[string]any{"message": message, "done": done}})
}

// clearFaults makes every command work again.
func (f *cmuxFake) clearFaults(t *testing.T) {
	t.Helper()
	f.set(t, "faults", map[string]any{})
}

// startPlaces names the two ways a start makes a tab: the first one of a new
// workspace, and one more in a workspace that is there.
var startPlaces = []struct {
	name, create string
	existing     bool
}{
	{"new workspace", "new-workspace", false},
	{"existing workspace", "new-surface", true},
}

// fakeReadyForReviewer returns a fake that is ready for the start of the reviewer.
func fakeReadyForReviewer(t *testing.T, existing bool) *cmuxFake {
	t.Helper()
	f := newCmuxFake(t)
	if existing {
		if _, err := f.Start(context.Background(), planFor(taskDeveloper)); err != nil {
			t.Fatal(err)
		}
	}
	return f
}

func TestCmuxBackendStartKeepsASessionThatItCannotName(t *testing.T) {
	t.Parallel()
	for _, tc := range startPlaces {
		for _, step := range []string{"rename-tab", "list-pane-surfaces"} {
			if step == "list-pane-surfaces" && tc.existing {
				continue
			}
			t.Run(tc.name+", "+step, func(t *testing.T) {
				t.Parallel()
				ctx := context.Background()
				f := fakeReadyForReviewer(t, tc.existing)
				f.fault(t, step, "Command timed out", false)

				started, err := f.Start(ctx, planFor(taskReviewer))
				if err != nil {
					t.Fatalf("Start = %v, want a session with a warning", err)
				}
				if !strings.Contains(started.Warning, "could not name the tab") || !strings.Contains(started.Warning, step) {
					t.Errorf("Warning = %q, want it to name the tab and %s", started.Warning, step)
				}
				if started.Ref == "" {
					t.Fatal("Ref is empty")
				}

				f.clearFaults(t)
				if err := f.Wake(ctx, started.Ref, taskReviewer, "go"); err != nil {
					t.Fatalf("Wake = %v, want it to reach the tab with no name", err)
				}
				result, err := f.Close(ctx, started.Ref, taskReviewer)
				if err != nil || result != CloseClosed {
					t.Fatalf("Close = %q, %v, want %q", result, err, CloseClosed)
				}
				want := 0
				if tc.existing {
					want = 1
				}
				var left int
				for _, w := range f.workspaces(t) {
					left += len(w.Surfaces)
				}
				if left != want {
					t.Errorf("tabs left = %d, want %d", left, want)
				}
			})
		}
	}
}

func TestCmuxBackendStartFindsATabThatCmuxMadeWithoutAnAnswer(t *testing.T) {
	t.Parallel()
	for _, tc := range startPlaces {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			f := fakeReadyForReviewer(t, tc.existing)
			f.fault(t, tc.create, "Command timed out", true)

			started, err := f.Start(context.Background(), planFor(taskReviewer))
			if err != nil {
				t.Fatalf("Start = %v, want the tab that cmux made", err)
			}
			if !strings.Contains(started.Warning, tc.create) {
				t.Errorf("Warning = %q, want it to name %s", started.Warning, tc.create)
			}
			workspaces := f.workspaces(t)
			if len(workspaces) != 1 {
				t.Fatalf("workspaces = %v, want one", workspaces)
			}
			last := workspaces[0].Surfaces[len(workspaces[0].Surfaces)-1]
			if want := workspaces[0].Ref + "/" + last.Ref; started.Ref != want || last.Title != "reviewer" {
				t.Errorf("Ref = %q, tab %q, want %q named reviewer", started.Ref, last.Title, want)
			}
		})
	}
}

func TestCmuxBackendStartSaysThatASessionMayBeRunning(t *testing.T) {
	t.Parallel()
	for _, tc := range startPlaces {
		for _, made := range []int{0, 2} {
			t.Run(fmt.Sprintf("%s, %d new", tc.name, made), func(t *testing.T) {
				t.Parallel()
				f := fakeReadyForReviewer(t, tc.existing)
				run := f.run
				f.run = func(ctx context.Context, args ...string) (string, error) {
					if args[0] != tc.create {
						return run(ctx, args...)
					}
					for range made {
						if _, err := run(ctx, args...); err != nil {
							return "", err
						}
					}
					return "", errors.New("cmux " + args[0] + ": Command timed out")
				}

				_, err := f.Start(context.Background(), planFor(taskReviewer))
				if err == nil || !strings.Contains(err.Error(), "a session may be running") || !strings.Contains(err.Error(), taskReviewer.Workspace) {
					t.Fatalf("Start = %v, want an error that says a session may be running and where", err)
				}
				if f.ran(t, "close-") {
					t.Errorf("Start closed something by guess: %v", f.calls(t))
				}
			})
		}
	}
}

func TestCmuxBackendStartLeavesTheDescriptionAloneWhenItIsRight(t *testing.T) {
	t.Parallel()
	f := newCmuxFake(t)
	if _, err := f.Start(context.Background(), planFor(taskDeveloper)); err != nil {
		t.Fatal(err)
	}
	if _, err := f.Start(context.Background(), planFor(taskReviewer)); err != nil {
		t.Fatal(err)
	}
	if f.ran(t, "workspace-action") {
		t.Errorf("a start with the right description set it again: %v", f.calls(t))
	}
}

func TestCmuxBackendStartMovesANewWorkspaceToItsPlace(t *testing.T) {
	t.Parallel()
	f := newCmuxFake(t)
	for _, title := range []string{"a", "b", "c"} {
		p := planFor(Place{Workspace: title, Tab: "developer"})
		if _, err := f.Start(context.Background(), p); err != nil {
			t.Fatal(err)
		}
	}
	p := planFor(taskDeveloper)
	p.Position = 2
	if _, err := f.Start(context.Background(), p); err != nil {
		t.Fatal(err)
	}
	var titles []string
	for _, w := range f.workspaces(t) {
		titles = append(titles, w.Title)
	}
	if got := strings.Join(titles, ","); got != "a,🕸️ T-1,b,c" {
		t.Errorf("workspaces = %s, want the new one in place 2", got)
	}
}

func TestCmuxBackendStartRefusesUnexpectedOutput(t *testing.T) {
	t.Parallel()
	b := CmuxBackend{run: func(_ context.Context, args ...string) (string, error) {
		if args[0] == "list-workspaces" {
			return `{"workspaces":[]}`, nil
		}
		return "nonsense", nil
	}}
	if _, err := b.Start(context.Background(), planFor(taskDeveloper)); err == nil {
		t.Error("Start accepted output that is not OK <ref>")
	}
}

func TestCmuxBackendStartCreatesAGroupFromTheAnchor(t *testing.T) {
	t.Parallel()
	f := newCmuxFake(t)
	f.seed(t, `{"next":100,"workspaces":[{"ref":"workspace:1","title":"coordinator","index":0,"surfaces":[{"ref":"surface:1","title":"x"}]}],"groups":[],"surfaces":{}}`)
	p := planFor(taskDeveloper)
	p.Anchor = "workspace:1"
	p.GroupMembers = []string{"workspace:2/surface:3", "workspace:2/surface:4", "workspace:5"}
	started, err := f.Start(context.Background(), p)
	if err != nil {
		t.Fatal(err)
	}
	if started.Group != "acs" {
		t.Errorf("Group = %q, want acs", started.Group)
	}
	adds := 0
	for _, c := range f.calls(t) {
		if strings.HasPrefix(c, "workspace-group add") {
			adds++
		}
	}
	if adds != 2 {
		t.Errorf("%d members added, want the 2 workspaces, each once: %v", adds, f.calls(t))
	}
}

func TestCmuxBackendStartWithNoGroupAndNoAnchorWarnsAndStartsUngrouped(t *testing.T) {
	t.Parallel()
	f := newCmuxFake(t)
	f.seed(t, `{"next":100,"workspaces":[],"groups":[],"surfaces":{}}`)
	started, err := f.Start(context.Background(), planFor(taskDeveloper))
	if err != nil {
		t.Fatal(err)
	}
	if started.Group != "" || !strings.Contains(started.Warning, "no anchor") {
		t.Errorf("started = %+v, want it ungrouped, with a warning that names the missing anchor", started)
	}
	if len(f.workspaces(t)) != 1 {
		t.Error("the session did not start")
	}
}

func TestCmuxBackendStartFallsBackWhenAGroupCommandFails(t *testing.T) {
	t.Parallel()
	for _, failing := range []string{"list", "create"} {
		t.Run(failing, func(t *testing.T) {
			f := newCmuxFake(t)
			f.seed(t, `{"next":100,"workspaces":[],"groups":[],"surfaces":{}}`)
			inner := f.run
			f.run = func(ctx context.Context, args ...string) (string, error) {
				if args[0] == "workspace-group" && args[1] == failing {
					return "", errors.New("cmux: no groups today")
				}
				return inner(ctx, args...)
			}
			p := planFor(taskDeveloper)
			p.Anchor = "workspace:1"
			started, err := f.Start(context.Background(), p)
			if err != nil {
				t.Fatal(err)
			}
			if started.Group != "" || !strings.Contains(started.Warning, "no groups today") {
				t.Errorf("started = %+v, want it ungrouped, with the failure as a warning", started)
			}
		})
	}
}

func TestCmuxBackendStartWithGroupOffRunsNoGroupCommand(t *testing.T) {
	t.Parallel()
	f := newCmuxFake(t)
	p := planFor(taskDeveloper)
	p.Group = ""
	if _, err := f.Start(context.Background(), p); err != nil {
		t.Fatal(err)
	}
	if f.ran(t, "workspace-group") {
		t.Errorf("a start with grouping off ran a group command: %v", f.calls(t))
	}
}

// startBoth starts a developer and a reviewer of the task in f, and returns
// the reference of each.
func startBoth(t *testing.T, f *cmuxFake) (developer, reviewer string) {
	t.Helper()
	d, err := f.Start(context.Background(), planFor(taskDeveloper))
	if err != nil {
		t.Fatal(err)
	}
	r, err := f.Start(context.Background(), planFor(taskReviewer))
	if err != nil {
		t.Fatal(err)
	}
	return d.Ref, r.Ref
}

func TestCmuxBackendFindAndTitled(t *testing.T) {
	t.Parallel()
	f := newCmuxFake(t)
	developer, reviewer := startBoth(t, f)
	ctx := context.Background()

	for place, want := range map[Place]string{taskDeveloper: developer, taskReviewer: reviewer} {
		ref, found, err := f.Find(ctx, place)
		if err != nil || !found || ref != want {
			t.Errorf("Find(%v) = %q, %v, %v, want %q", place, ref, found, err, want)
		}
	}
	if _, found, err := f.Find(ctx, Place{Workspace: "🕸️ T-1", Tab: "deployer"}); found || err != nil {
		t.Errorf("Find of a tab that is not there = %v, %v", found, err)
	}
	titled, err := f.Titled(ctx, taskReviewer)
	if err != nil || len(titled) != 1 || titled[0].Ref != reviewer || titled[0].Position != 1 {
		t.Errorf("Titled = %+v, %v, want the reviewer tab at place 1", titled, err)
	}
}

func TestCmuxBackendFindsAWorkspaceInTheOldShape(t *testing.T) {
	t.Parallel()
	f := newCmuxFake(t)
	f.seed(t, `{"next":100,"workspaces":[{"ref":"workspace:5","title":"T-1 developer","index":0,"surfaces":[{"ref":"surface:6","title":"zsh"}]},{"ref":"workspace:8","title":"T-1 developer","index":3,"surfaces":[{"ref":"surface:9","title":"zsh"}]}],"groups":[],"surfaces":{}}`)
	titled, err := f.Titled(context.Background(), taskDeveloper)
	if err != nil {
		t.Fatal(err)
	}
	want := []PlacedRef{{Ref: "workspace:5", Position: 1}, {Ref: "workspace:8", Position: 4}}
	if len(titled) != 2 || titled[0] != want[0] || titled[1] != want[1] {
		t.Errorf("Titled = %+v, want both old workspaces with their places %+v", titled, want)
	}
}

// activatedByFocus is the list of applications that a focus activates on the
// system of the test: bundleID on macOS, and none elsewhere.
func activatedByFocus(bundleID string) []string {
	if runtime.GOOS != "darwin" {
		return nil
	}
	return []string{bundleID}
}

func TestCmuxBackendFocusSelectsTheWorkspaceAndTheTab(t *testing.T) {
	t.Parallel()
	f := newCmuxFake(t)
	developer, _ := startBoth(t, f)
	f.getenv = func(k string) string {
		if k == "CMUX_BUNDLE_ID" {
			return "com.example.other"
		}
		return ""
	}
	if err := f.Focus(context.Background(), developer, taskDeveloper); err != nil {
		t.Fatal(err)
	}
	ws, surface, _ := strings.Cut(developer, "/")
	calls := f.calls(t)
	tail := calls[len(calls)-3:]
	want := []string{"select-workspace --workspace " + ws + " --json", "focus-panel --panel " + surface + " --workspace " + ws, "focus-window --window window:1"}
	for i := range want {
		if tail[i] != want[i] {
			t.Errorf("call %d = %q, want %q", i, tail[i], want[i])
		}
	}
	if want := activatedByFocus("com.example.other"); !slices.Equal(f.activated, want) {
		t.Errorf("activated = %v, want %v (the bundle from CMUX_BUNDLE_ID on macOS, none elsewhere)", f.activated, want)
	}
}

func TestCmuxBackendFocusActivatesTheDefaultBundleWithNoEnv(t *testing.T) {
	t.Parallel()
	f := newCmuxFake(t)
	developer, _ := startBoth(t, f)
	if err := f.Focus(context.Background(), developer, taskDeveloper); err != nil {
		t.Fatal(err)
	}
	if want := activatedByFocus(cmuxDefaultBundleID); !slices.Equal(f.activated, want) {
		t.Errorf("activated = %v, want %v", f.activated, want)
	}
}

func TestCmuxBackendFocusPropagatesTheActivateError(t *testing.T) {
	t.Parallel()
	f := newCmuxFake(t)
	developer, _ := startBoth(t, f)
	f.activate = func(context.Context, string) (string, error) { return "", errors.New("open: application not found") }
	err := f.Focus(context.Background(), developer, taskDeveloper)
	if runtime.GOOS != "darwin" {
		if err != nil {
			t.Errorf("Focus = %v, want no error: it activates no application here", err)
		}
		return
	}
	if err == nil || !strings.Contains(err.Error(), "application not found") {
		t.Errorf("Focus = %v, want the activate error", err)
	}
}

func TestCmuxBackendFocusPropagatesARefusedSelect(t *testing.T) {
	t.Parallel()
	f := newCmuxFake(t)
	developer, _ := startBoth(t, f)
	inner := f.run
	f.run = func(ctx context.Context, args ...string) (string, error) {
		if args[0] == "select-workspace" {
			return "", errors.New("cmux select-workspace: refused")
		}
		return inner(ctx, args...)
	}
	if err := f.Focus(context.Background(), developer, taskDeveloper); err == nil || f.ran(t, "focus-window") {
		t.Errorf("Focus = %v: it must stop at a refused select, before it raises the window", err)
	}
}

func TestCmuxBackendFocusFindsTheTabUnderAnotherReference(t *testing.T) {
	t.Parallel()
	f := newCmuxFake(t)
	developer, _ := startBoth(t, f)
	for _, stale := range []string{"workspace:99/surface:98", "workspace:99"} {
		f.activated = nil
		if err := f.Focus(context.Background(), stale, taskDeveloper); err != nil {
			t.Fatalf("Focus(%q) = %v", stale, err)
		}
		ws, _, _ := strings.Cut(developer, "/")
		if !f.ran(t, "select-workspace --workspace "+ws) {
			t.Errorf("Focus(%q) did not select %s: %v", stale, ws, f.calls(t))
		}
	}
}

func TestCmuxBackendRefusesATabThatIsNowhere(t *testing.T) {
	t.Parallel()
	f := newCmuxFake(t)
	developer, _ := startBoth(t, f)
	other := Place{Workspace: "🕸️ T-1", Tab: "deployer", Legacy: "T-1 deployer"}
	ctx := context.Background()
	if err := f.Focus(ctx, developer, other); !errors.Is(err, ErrNotThisSession) {
		t.Errorf("Focus = %v, want ErrNotThisSession", err)
	}
	if err := f.Wake(ctx, developer, other, "hi"); !errors.Is(err, ErrNotThisSession) {
		t.Errorf("Wake = %v, want ErrNotThisSession", err)
	}
	if _, err := f.Nudge(ctx, developer, other, "hi"); !errors.Is(err, ErrNotThisSession) {
		t.Errorf("Nudge = %v, want ErrNotThisSession", err)
	}
	if f.ran(t, "send") {
		t.Error("a refused wake typed anyway")
	}
}

func TestCmuxBackendRefusesTwoTabsWithTheSameName(t *testing.T) {
	t.Parallel()
	f := newCmuxFake(t)
	developer, _ := startBoth(t, f)
	ws, first, _ := strings.Cut(developer, "/")
	out, err := f.run(context.Background(), "new-surface", "--type", "terminal", "--workspace", ws)
	if err != nil {
		t.Fatal(err)
	}
	twin, _ := cmuxFirstRef(out, "surface:")
	if _, err := f.run(context.Background(), "rename-tab", "--workspace", ws, "--surface", twin, "--title", "developer"); err != nil {
		t.Fatal(err)
	}
	for name, err := range map[string]error{
		"Focus": f.Focus(context.Background(), developer, taskDeveloper),
		"Wake":  f.Wake(context.Background(), developer, taskDeveloper, "hi"),
	} {
		if !errors.Is(err, ErrNotThisSession) || !strings.Contains(err.Error(), first) || !strings.Contains(err.Error(), twin) {
			t.Errorf("%s = %v, want ErrNotThisSession naming both tabs", name, err)
		}
	}
}

var _ WakeNudger = CmuxBackend{}

func TestCmuxBackendWakeTypesIntoTheRightTab(t *testing.T) {
	t.Parallel()
	f := newCmuxFake(t)
	developer, reviewer := startBoth(t, f)
	if err := f.Wake(context.Background(), developer, taskDeveloper, "T-1 is now in-progress"); err != nil {
		t.Fatal(err)
	}
	ws, surface, _ := strings.Cut(developer, "/")
	if want := `send --workspace ` + ws + ` --surface ` + surface + ` T-1 is now in-progress`; !f.ran(t, want) {
		t.Errorf("Wake did not type into the developer tab: %v", f.calls(t))
	}
	if want := `send-key --workspace ` + ws + ` --surface ` + surface + ` enter`; !f.ran(t, want) {
		t.Errorf("Wake did not send Enter as a key to the developer tab: %v", f.calls(t))
	}
	for _, call := range f.calls(t) {
		if strings.HasPrefix(call, "send ") && strings.HasSuffix(call, `\n`) {
			t.Errorf("Wake typed a line break with the text: %s", call)
		}
	}
	_, other, _ := strings.Cut(reviewer, "/")
	if f.ran(t, "send --workspace "+ws+" --surface "+other) {
		t.Error("Wake typed into the reviewer tab")
	}
}

func TestCmuxBackendWakeFindsTheTabUnderAnotherReference(t *testing.T) {
	t.Parallel()
	f := newCmuxFake(t)
	developer, _ := startBoth(t, f)
	if err := f.Wake(context.Background(), "workspace:77", taskDeveloper, "hi"); err != nil {
		t.Fatal(err)
	}
	ws, surface, _ := strings.Cut(developer, "/")
	if !f.ran(t, "send --workspace "+ws+" --surface "+surface) {
		t.Errorf("Wake did not find the tab by its place: %v", f.calls(t))
	}
}

func TestCmuxBackendWakePropagatesTheSendError(t *testing.T) {
	t.Parallel()
	f := newCmuxFake(t)
	developer, _ := startBoth(t, f)
	inner := f.run
	f.run = func(ctx context.Context, args ...string) (string, error) {
		if args[0] == "send" {
			return "", errors.New("cmux send: nobody listens")
		}
		return inner(ctx, args...)
	}
	if err := f.Wake(context.Background(), developer, taskDeveloper, "hi"); err == nil {
		t.Error("Wake swallowed the send error")
	}
}

func TestCmuxBackendNudge(t *testing.T) {
	t.Parallel()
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
			f := newCmuxFake(t)
			developer, _ := startBoth(t, f)
			f.screen(t, "🕸️ T-1", "developer", tc.screen)
			got, err := f.Nudge(context.Background(), developer, taskDeveloper, msg)
			if err != nil || got != tc.wantSend {
				t.Fatalf("Nudge = %v, %v, want %v", got, err, tc.wantSend)
			}
			ws, surface, _ := strings.Cut(developer, "/")
			if sent := f.ran(t, `send-key --workspace `+ws+` --surface `+surface+` enter`); sent != tc.wantSend {
				t.Errorf("sent a bare Enter = %v, want %v: %v", sent, tc.wantSend, f.calls(t))
			}
		})
	}
}

func TestCmuxBackendCallerRef(t *testing.T) {
	t.Parallel()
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
	t.Parallel()
	b := CmuxBackend{run: func(context.Context, ...string) (string, error) { return "", errors.New("boom") }}
	if _, _, err := b.Find(context.Background(), taskDeveloper); err == nil {
		t.Error("Find swallowed the error")
	}
}

func TestCmuxBackendConfirmReadsTheTabOfItsRef(t *testing.T) {
	t.Parallel()
	var got []string
	b := CmuxBackend{run: func(_ context.Context, args ...string) (string, error) {
		got = args
		return "screen", nil
	}}
	if ok, err := b.Confirm(context.Background(), "workspace:1/surface:4"); !ok || err != nil {
		t.Fatalf("Confirm = %v, %v", ok, err)
	}
	if strings.Join(got, " ") != "read-screen --workspace workspace:1 --surface surface:4" {
		t.Errorf("Confirm ran %v", got)
	}
	if _, err := b.Confirm(context.Background(), "workspace:1"); err != nil || strings.Join(got, " ") != "read-screen --workspace workspace:1" {
		t.Errorf("Confirm of a plain workspace ran %v, %v", got, err)
	}
}

func TestCmuxBackendConfirmSucceedsAfterARetry(t *testing.T) {
	t.Parallel()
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
	t.Parallel()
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

func TestCmuxBackendCloseClosesOnlyTheTabWhenOthersRemain(t *testing.T) {
	t.Parallel()
	f := newCmuxFake(t)
	developer, _ := startBoth(t, f)
	result, err := f.Close(context.Background(), developer, taskDeveloper)
	if err != nil || result != CloseClosed {
		t.Fatalf("Close = %q, %v", result, err)
	}
	if got := f.tabs(t, "🕸️ T-1"); len(got) != 1 || got[0] != "reviewer" {
		t.Errorf("tabs = %v, want only the reviewer", got)
	}
	if f.ran(t, "close-workspace") {
		t.Error("Close closed the workspace although a tab remained")
	}
}

func TestCmuxBackendCloseClosesTheWorkspaceWithItsLastTab(t *testing.T) {
	t.Parallel()
	f := newCmuxFake(t)
	developer, reviewer := startBoth(t, f)
	for _, c := range []struct {
		ref   string
		place Place
	}{{developer, taskDeveloper}, {reviewer, taskReviewer}} {
		if result, err := f.Close(context.Background(), c.ref, c.place); err != nil || result != CloseClosed {
			t.Fatalf("Close = %q, %v", result, err)
		}
	}
	if ws := f.workspaces(t); len(ws) != 0 {
		t.Errorf("workspaces = %+v, want none after the last tab closed", ws)
	}
}

func TestCmuxBackendCloseClosesAWorkspaceInTheOldShape(t *testing.T) {
	t.Parallel()
	f := newCmuxFake(t)
	f.seed(t, `{"next":100,"workspaces":[{"ref":"workspace:5","title":"T-1 developer","index":0,"surfaces":[{"ref":"surface:6","title":"zsh"}]}],"groups":[],"surfaces":{}}`)
	result, err := f.Close(context.Background(), "workspace:5", taskDeveloper)
	if err != nil || result != CloseClosed || len(f.workspaces(t)) != 0 {
		t.Errorf("Close = %q, %v, workspaces %+v, want the old workspace closed", result, err, f.workspaces(t))
	}
}

func TestCmuxBackendCloseFindsTheTabUnderAnotherReference(t *testing.T) {
	t.Parallel()
	f := newCmuxFake(t)
	startBoth(t, f)
	result, err := f.Close(context.Background(), "workspace:99/surface:98", taskReviewer)
	if err != nil || result != CloseClosed {
		t.Fatalf("Close = %q, %v", result, err)
	}
	if got := f.tabs(t, "🕸️ T-1"); len(got) != 1 || got[0] != "developer" {
		t.Errorf("tabs = %v, want the reviewer closed and the developer left", got)
	}
}

func TestCmuxBackendCloseReportsGoneWhenThePlaceIsNowhere(t *testing.T) {
	t.Parallel()
	f := newCmuxFake(t)
	startBoth(t, f)
	result, err := f.Close(context.Background(), "workspace:1/surface:2", Place{Workspace: "🕸️ T-1", Tab: "deployer"})
	if err != nil || result != CloseGone {
		t.Errorf("Close = %q, %v, want %q", result, err, CloseGone)
	}
	if f.ran(t, "close-") {
		t.Errorf("Close closed something that is not the session's: %v", f.calls(t))
	}
}

func TestCmuxBackendCloseNeverClosesARowWithNoCustomTitle(t *testing.T) {
	t.Parallel()
	f := newCmuxFake(t)
	f.seed(t, `{"next":100,"workspaces":[{"ref":"workspace:5","title":"","index":0,"surfaces":[{"ref":"surface:6","title":""}]}],"groups":[],"surfaces":{}}`)
	result, err := f.Close(context.Background(), "workspace:5", Place{})
	if err != nil || result != CloseGone || f.ran(t, "close-") {
		t.Errorf("Close = %q, %v, calls %v, want gone and nothing closed", result, err, f.calls(t))
	}
}

func TestCmuxBackendCloseClassifiesTheErrorTextOfARaceAfterTheListing(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, text string
		want       string
		wantErr    bool
	}{
		{"closed in between", "not_found: Workspace not found", CloseGone, false},
		{"before a restart", "invalid_params: Missing or invalid workspace_id", CloseGone, false},
		{"a genuine failure", "internal_error: the socket is down", "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newCmuxFake(t)
			developer, _ := startBoth(t, f)
			inner := f.run
			f.run = func(ctx context.Context, args ...string) (string, error) {
				if strings.HasPrefix(args[0], "close-") {
					return "", errors.New(tc.text)
				}
				return inner(ctx, args...)
			}
			result, err := f.Close(context.Background(), developer, taskDeveloper)
			if (err != nil) != tc.wantErr || result != tc.want {
				t.Errorf("Close = %q, %v, want %q, error %v", result, err, tc.want, tc.wantErr)
			}
		})
	}
}

func TestCmuxBackendCloseClosesTheWorkspaceWhenCmuxRefusesTheLastSurface(t *testing.T) {
	t.Parallel()
	f := newCmuxFake(t)
	developer, _ := startBoth(t, f)
	inner := f.run
	f.run = func(ctx context.Context, args ...string) (string, error) {
		if args[0] == "close-surface" {
			return "", errors.New("cmux close-surface: Error: invalid_state: Cannot close the last surface")
		}
		return inner(ctx, args...)
	}
	result, err := f.Close(context.Background(), developer, taskDeveloper)
	if err != nil || result != CloseClosed {
		t.Fatalf("Close = %q, %v, want %q", result, err, CloseClosed)
	}
	if !f.ran(t, "close-workspace") {
		t.Error("Close did not close the workspace after the refusal")
	}
	if ws := f.workspaces(t); len(ws) != 0 {
		t.Errorf("workspaces = %+v, want none", ws)
	}
}

func TestCmuxBackendClosePropagatesAListingFailure(t *testing.T) {
	t.Parallel()
	b := CmuxBackend{run: func(context.Context, ...string) (string, error) { return "", errors.New("boom") }}
	if _, err := b.Close(context.Background(), "workspace:1", taskDeveloper); err == nil {
		t.Error("Close swallowed the listing failure")
	}
}

func TestCmuxBackendStartRenamesAWorkspaceWhoseEmojiChanged(t *testing.T) {
	t.Parallel()
	f := newCmuxFake(t)
	oldPlace := taskDeveloper
	oldPlace.Workspace, oldPlace.Key = "🐶 T-1", "T-1"
	if _, err := f.Start(context.Background(), planFor(oldPlace)); err != nil {
		t.Fatal(err)
	}
	started, err := f.Start(context.Background(), planFor(taskReviewer))
	if err != nil {
		t.Fatal(err)
	}
	ws := f.workspaces(t)
	if len(ws) != 1 || ws[0].Title != "🕸️ T-1" || len(ws[0].Surfaces) != 2 {
		t.Fatalf("workspaces = %+v, want the one workspace renamed, with both tabs", ws)
	}
	if ref, found, err := f.Find(context.Background(), taskDeveloper); err != nil || !found || !strings.HasPrefix(ref, ws[0].Ref) {
		t.Errorf("Find of the first session = %q, %v, %v", ref, found, err)
	}
	if !strings.HasPrefix(started.Ref, ws[0].Ref) {
		t.Errorf("Ref = %q, want a tab of %s", started.Ref, ws[0].Ref)
	}
}

func TestCmuxBackendReachesAnUnnamedTabBesideASecondTab(t *testing.T) {
	t.Parallel()
	for _, step := range []string{"rename-tab", "list-pane-surfaces"} {
		t.Run(step, func(t *testing.T) {
			t.Parallel()
			ctx := context.Background()
			f := newCmuxFake(t)
			f.fault(t, step, "Command timed out", false)
			developer, err := f.Start(ctx, planFor(taskDeveloper))
			if err != nil {
				t.Fatal(err)
			}
			f.clearFaults(t)
			if _, err := f.Start(ctx, planFor(taskReviewer)); err != nil {
				t.Fatal(err)
			}
			first := f.workspaces(t)[0].Surfaces[0].Ref

			if err := f.Wake(ctx, developer.Ref, taskDeveloper, "go"); err != nil {
				t.Fatalf("Wake = %v, want the developer's tab", err)
			}
			if got := f.workspaces(t)[0].Surfaces[0].Screen; !strings.Contains(got, "go") {
				t.Errorf("screen of the developer's tab %s = %q, want the wake", first, got)
			}
			if result, err := f.Close(ctx, developer.Ref, taskDeveloper); err != nil || result != CloseClosed {
				t.Fatalf("Close = %q, %v, want %q", result, err, CloseClosed)
			}
			if got := f.tabs(t, taskDeveloper.Workspace); !slices.Equal(got, []string{"reviewer"}) {
				t.Errorf("tabs = %v, want only the reviewer", got)
			}
			if result, err := f.Close(ctx, developer.Ref, taskDeveloper); err != nil || result != CloseGone {
				t.Errorf("second Close = %q, %v, want %q: the reviewer's tab is not the developer's", result, err, CloseGone)
			}
		})
	}
}

func TestCmuxBackendStartListsTheTabsOnceMore(t *testing.T) {
	t.Parallel()
	f := newCmuxFake(t)
	run, failed := f.run, false
	f.run = func(ctx context.Context, args ...string) (string, error) {
		if args[0] == "list-pane-surfaces" && !failed {
			failed = true
			return "", errors.New("cmux list-pane-surfaces: Command timed out")
		}
		return run(ctx, args...)
	}
	started, err := f.Start(context.Background(), planFor(taskDeveloper))
	if err != nil {
		t.Fatal(err)
	}
	if got := f.tabs(t, taskDeveloper.Workspace); !slices.Equal(got, []string{"developer"}) {
		t.Errorf("tabs = %v, want the developer named", got)
	}
	if strings.HasSuffix(started.Ref, cmuxUnnamed) || started.Warning != "" {
		t.Errorf("started = %+v, want a named tab and no warning", started)
	}
}
