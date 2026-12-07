package board

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/ditrytus/acs/internal/harness"
	_ "github.com/ditrytus/acs/internal/harness/claudecode" // registers the harness these tests spawn
	"github.com/ditrytus/acs/internal/promptkind"
	"github.com/ditrytus/acs/internal/traceid"
)

// fakeHarnessName is a harness registered only by this test file, so that
// [TestSpawnUsesTheHarnessTheProfileNames] and
// [TestDetectActorAsksEveryRegisteredHarness] prove that Spawn and
// DetectActor go through [harness]'s registry instead of assuming
// claude-code is the only harness there is.
const fakeHarnessName = "fake-harness"

// fakeHarnessSessionVar is the environment variable that fakeHarness reports
// a session by, standing in for whatever a real second harness would use.
const fakeHarnessSessionVar = "FAKE_HARNESS_SESSION"

type fakeHarness struct{}

func (fakeHarness) Name() string { return fakeHarnessName }

func (fakeHarness) Launch(plan harness.LaunchPlan) ([]harness.Arg, error) {
	return []harness.Arg{
		{Value: "fake-agent", Literal: true},
		{Value: "--session", Literal: true},
		{Value: plan.SessionName},
	}, nil
}

// Resume returns [harness.ErrResumeNotSupported] for sessionID
// "no-such-session", standing in for a harness that cannot resume a
// particular session, and fakeHarness's usual argv, with a --resume flag
// added, for any other sessionID.
func (fakeHarness) Resume(plan harness.LaunchPlan, sessionID string) ([]harness.Arg, error) {
	if sessionID == fakeHarnessUnresumableSession {
		return nil, harness.ErrResumeNotSupported
	}
	return []harness.Arg{
		{Value: "fake-agent", Literal: true},
		{Value: "--session", Literal: true},
		{Value: plan.SessionName},
		{Value: "--resume", Literal: true},
		{Value: sessionID},
	}, nil
}

// fakeHarnessUnresumableSession is the sessionID [fakeHarness.Resume]
// treats as one it cannot resume, for a test of [harness.ErrResumeNotSupported]'s
// own path through [Project.Start].
const fakeHarnessUnresumableSession = "no-such-session"

func (fakeHarness) ValidateModel(string) error { return nil }

func (fakeHarness) PermissionModes() []string { return []string{"only-mode"} }

func (fakeHarness) DefaultPermissionMode() string { return "only-mode" }

func (fakeHarness) ValidatePermissionMode(mode string) error {
	if mode != "only-mode" {
		return errors.New("fake-harness: permission mode " + mode + " is not known (known: only-mode)")
	}
	return nil
}

func (fakeHarness) DetectSession(getenv func(string) string) (string, bool) {
	id := getenv(fakeHarnessSessionVar)
	if id == "" {
		return "", false
	}
	return id, true
}

func (fakeHarness) PromptSection(promptkind.Kind, bool) (string, error) { return "", nil }

func (fakeHarness) HasQuestionTool() bool { return true }
func (fakeHarness) IsSessionProcess(proc harness.Process, name string) bool {
	return strings.HasPrefix(proc.Args, "fake-harness") && strings.Fields(proc.Args)[len(strings.Fields(proc.Args))-1] == name
}

func (fakeHarness) FindProcess(ancestors []harness.Process) (int, bool) {
	for _, a := range ancestors {
		if strings.HasPrefix(a.Args, "fake-harness") {
			return a.PID, true
		}
	}
	return 0, false
}

func (fakeHarness) HookDir(harness.HookKind) (string, error)    { return "", nil }
func (fakeHarness) HookScriptName() string                      { return "" }
func (fakeHarness) DefaultHookDir() (string, error)             { return "", nil }
func (fakeHarness) HookScript(harness.HookKind) ([]byte, error) { return nil, nil }
func (fakeHarness) IsHookScript([]byte) bool                    { return false }

// fakeHookInput is the shape of stdin that the hook tests in this package
// give fakeHarness: enough to exercise [Project.Hook]'s own logic without
// depending on Claude Code's exact JSON.
type fakeHookInput struct {
	SessionID        string `json:"session_id"`
	StopHookActive   bool   `json:"stop_hook_active"`
	NoRefusalSupport bool   `json:"no_refusal_support"`
}

func (fakeHarness) ParseHook(kind harness.HookKind, stdin []byte) (harness.HookData, error) {
	var in fakeHookInput
	if err := json.Unmarshal(stdin, &in); err != nil {
		return harness.HookData{}, err
	}
	return harness.HookData{SessionID: in.SessionID}, nil
}

// fakeStopRefusalOutput is what [fakeHarness.RefuseStop] writes when it
// refuses a stop, so a test can tell it apart from a real harness's own
// JSON without depending on that shape.
const fakeStopRefusalOutput = "fake-harness refuses: "

// RefuseStop reads stdin the same way [fakeHarness.ParseHook] does:
// no_refusal_support stands in for a harness with no way to refuse a stop
// at all. Otherwise it always writes the refusal, whatever stop_hook_active
// says: [Project.stopGuard], not the harness, decides when a session has
// refused enough. It reports stop_hook_active back as continuation, purely
// for a test to inspect.
func (fakeHarness) RefuseStop(stdin []byte, reason string) ([]byte, bool, error) {
	var in fakeHookInput
	if err := json.Unmarshal(stdin, &in); err != nil {
		return nil, false, err
	}
	if in.NoRefusalSupport {
		return nil, false, harness.ErrStopRefusalNotSupported
	}
	return []byte(fakeStopRefusalOutput + reason), in.StopHookActive, nil
}

// CompactAtEnv reports that fakeHarness has no compact-at control at all,
// standing in for a harness with none.
func (fakeHarness) CompactAtEnv(int) (string, string, bool) { return "", "", false }

func init() {
	harness.Register(fakeHarnessName, fakeHarness{})
}

// runShell runs cmd with the real sh binary and returns its stdout. It
// checks that [shQuote] produces words a real shell parses back correctly,
// not just words that look right.
func runShell(t *testing.T, cmd string) (string, error) {
	t.Helper()
	out, err := exec.Command("sh", "-c", cmd).Output()
	return string(out), err
}

func spawnProject(t *testing.T) *Project {
	return newProject(t, "testdata/spawn/profile.yaml")
}

// spawnableTask creates a real task in p and moves it to status, so that
// p.Spawn can record a session.spawned event against it: [Project.Spawn]
// checks that its task exists in the log, unlike [Project.PlanSpawn], which
// works on any *Task value a caller builds by hand.
func spawnableTask(t *testing.T, p *Project, status string) *Task {
	t.Helper()
	task := mustCreate(t, p, "work")
	switch status {
	case "new":
	case "in-progress":
		mustMove(t, p, coordinator, task.ID, "in-progress")
	case "in-testing":
		mustMove(t, p, coordinator, task.ID, "in-progress")
		mustMove(t, p, developer, task.ID, "in-testing")
	default:
		t.Fatalf("spawnableTask: unknown status %q", status)
	}
	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	return s.Tasks[task.ID]
}

// A fakeBackend is a [Backend] whose answers and calls a test controls and
// observes.
type fakeBackend struct {
	name string

	findRef, startRef        string
	startGroup, startWarning string
	findFound, confirmOK     bool
	findErr, startErr        error
	confirmErr               error
	findCalled, startCalled  bool
	confirmCalled            bool
	findTitle                string
	startPlan                SpawnPlan
	startPlans               []SpawnPlan // every plan Start was called with, in order
	onStart                  func(SpawnPlan)
	calls                    []string // "close:REF" and "start", in the order of the calls

	callerRef string
	callerOK  bool

	closeResult string
	closeErr    error
	closeCalled bool
	closeRef    string
	closeTitle  string
	closeRefs   []string // every ref Close was called with, in order
}

func (f *fakeBackend) Name() string { return f.name }

func (f *fakeBackend) Find(_ context.Context, place Place) (string, bool, error) {
	f.findCalled, f.findTitle = true, place.Legacy
	return f.findRef, f.findFound, f.findErr
}

func (f *fakeBackend) Start(_ context.Context, plan SpawnPlan) (StartResult, error) {
	f.startCalled, f.startPlan = true, plan
	f.calls = append(f.calls, "start")
	f.startPlans = append(f.startPlans, plan)
	if f.onStart != nil {
		f.onStart(plan)
	}
	if f.startErr != nil {
		return StartResult{}, f.startErr
	}
	return StartResult{Ref: f.startRef, Group: f.startGroup, Warning: f.startWarning}, nil
}

func (f *fakeBackend) Confirm(context.Context, string) (bool, error) {
	f.confirmCalled = true
	return f.confirmOK, f.confirmErr
}

func (f *fakeBackend) Close(_ context.Context, ref string, place Place) (string, error) {
	f.closeCalled, f.closeRef, f.closeTitle = true, ref, place.Legacy
	f.closeRefs = append(f.closeRefs, ref)
	f.calls = append(f.calls, "close:"+ref)
	return f.closeResult, f.closeErr
}

func (f *fakeBackend) CallerRef() (string, bool) {
	return f.callerRef, f.callerOK
}

func TestPlanSpawn(t *testing.T) {
	t.Parallel()
	p := spawnProject(t)
	cwd := t.TempDir()

	plan, err := p.PlanSpawn(&Task{ID: "T-1", Workflow: "delivery", Status: "in-progress"}, cwd, "")
	if err != nil {
		t.Fatal(err)
	}
	if plan.SessionName != "acs-test-T-1-developer" {
		t.Errorf("SessionName = %q", plan.SessionName)
	}
	if plan.Place.Legacy != "T-1 developer" {
		t.Errorf("Place = %q", plan.Place.Legacy)
	}
	if plan.Model != "sonnet" {
		t.Errorf("Model = %q", plan.Model)
	}
	if plan.PermissionMode != DefaultPermissionMode() {
		t.Errorf("PermissionMode = %q, want the default", plan.PermissionMode)
	}
	if !strings.Contains(plan.PromptText, "developer prose") {
		t.Errorf("PromptText = %q, want the developer's own agent prose", plan.PromptText)
	}
	if plan.Message != "You are the developer of T-1. Start with: acs show T-1" {
		t.Errorf("Message = %q", plan.Message)
	}
	if plan.CompactAt != 42 {
		t.Errorf("CompactAt = %d, want 42, the developer's own compact_at", plan.CompactAt)
	}
	want := map[string]string{"ACS_AGENT": "developer", "ACS_TASK": "T-1", "ACS_BOARD": p.Root}
	for k, v := range want {
		if plan.Env[k] != v {
			t.Errorf("Env[%s] = %q, want %q", k, plan.Env[k], v)
		}
	}
}

// TestGroupPlanFillsTheAnchorOnlyForAWatchingProjectScopeCaller is the
// acceptance criterion for the anchor: [Project.groupPlan] asks the
// backend's own [Backend.CallerRef] for it only when the process actually
// running is a session of a project-scope agent type with watch: true
// (testdata/spawn/profile.yaml's coordinator) — not for a task-scope
// agent, not for a human (empty ACS_AGENT), and not for an agent type the
// profile does not know at all. It reads this fresh from ACS_AGENT
// ([Project.getenv]), not from any Actor value, because a triggered move
// always logs "system" regardless of who ran the poll that fired it.
func TestGroupPlanFillsTheAnchorOnlyForAWatchingProjectScopeCaller(t *testing.T) {
	t.Parallel()
	p := spawnProject(t)
	b := &fakeBackend{name: "fake", callerRef: "workspace:1", callerOK: true}
	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name     string
		acsAgent string
		want     string
	}{
		{"a watching project-scope agent gets the anchor", "coordinator", "workspace:1"},
		{"a task-scope agent gets none", "developer", ""},
		{"a human (no ACS_AGENT) gets none", "", ""},
		{"an agent type the profile does not know gets none", "nobody", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			p.getenv = func(k string) string {
				if k == "ACS_AGENT" {
					return c.acsAgent
				}
				return ""
			}
			_, anchor, _ := mustGroupPlan(t, p, b, s)
			if anchor != c.want {
				t.Errorf("anchor = %q, want %q", anchor, c.want)
			}
		})
	}
}

// TestGroupPlanSkipsEverythingWhenGroupingIsOff proves that group == ""
// (acs.yaml's group: "") short-circuits groupPlan entirely: no anchor, no
// members, and no call to the backend's CallerRef at all.
func TestGroupPlanSkipsEverythingWhenGroupingIsOff(t *testing.T) {
	t.Parallel()
	p := spawnProject(t)
	p.Config.Backends = map[string]map[string]string{"fake": {"group": ""}}
	b := &fakeBackend{name: "fake", callerRef: "workspace:1", callerOK: true}
	p.getenv = func(string) string { return "coordinator" }
	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}

	group, anchor, members := mustGroupPlan(t, p, b, s)
	if group != "" || anchor != "" || members != nil {
		t.Errorf("groupPlan = %q, %q, %v, want all empty", group, anchor, members)
	}
}

func TestPlanSpawnRefusesAMissingWorktree(t *testing.T) {
	t.Parallel()
	p := spawnProject(t)
	if _, err := p.PlanSpawn(&Task{ID: "T-1", Workflow: "delivery", Status: "in-progress"}, filepath.Join(t.TempDir(), "does-not-exist"), ""); err == nil {
		t.Error("a worktree that does not exist must be an error")
	}
	if _, err := p.PlanSpawn(&Task{ID: "T-1", Workflow: "delivery", Status: "in-progress"}, "", ""); err == nil {
		t.Error("an empty cwd must be an error")
	}
}

func TestPlanSpawnRefusesAnUnknownPermissionMode(t *testing.T) {
	t.Parallel()
	p := spawnProject(t)
	if _, err := p.PlanSpawn(&Task{ID: "T-1", Workflow: "delivery", Status: "in-progress"}, t.TempDir(), "not-a-mode"); err == nil {
		t.Error("an unknown permission mode must be an error")
	}
}

func TestPlanSpawnRefusesAStatusOwnedByAHuman(t *testing.T) {
	t.Parallel()
	p := spawnProject(t)
	_, err := p.PlanSpawn(&Task{ID: "T-1", Workflow: "delivery", Status: "review"}, t.TempDir(), "")
	if err == nil {
		t.Fatal("a status owned by human must be an error, because there is nothing to spawn")
	}
	want := "T-1 is in 'review', which the human owns; acs spawn starts only task agents (developer, tester)"
	if err.Error() != want {
		t.Errorf("error = %q, want %q", err.Error(), want)
	}
}

func TestPlanSpawnRefusesAProjectScopeOwner(t *testing.T) {
	t.Parallel()
	p := spawnProject(t)
	_, err := p.PlanSpawn(&Task{ID: "T-1", Workflow: "delivery", Status: "new"}, t.TempDir(), "")
	if err == nil {
		t.Fatal("a status owned by a project-scope agent type must be an error: acs spawn never starts a second coordinator")
	}
	want := "T-1 is in 'new', which the coordinator owns; acs spawn starts only task agents (developer, tester)"
	if err.Error() != want {
		t.Errorf("error = %q, want %q", err.Error(), want)
	}
}

func TestPlanSpawnRefusesAStatusWithNoOwner(t *testing.T) {
	t.Parallel()
	p := spawnProject(t)
	_, err := p.PlanSpawn(&Task{ID: "T-1", Workflow: "delivery", Status: "done"}, t.TempDir(), "")
	if err == nil {
		t.Fatal("a status with no owner must be an error, because there is nothing to spawn")
	}
	want := "T-1 is in 'done', which nobody owns; acs spawn starts only task agents (developer, tester)"
	if err.Error() != want {
		t.Errorf("error = %q, want %q", err.Error(), want)
	}
}

// TestPlanSpawnRefusesWriteNothing proves that a refused PlanSpawn writes no
// prompt or launcher file: [Project.doSpawn] calls PlanSpawn before it ever
// calls writeSpawnFiles, so a refusal here means nothing under [PromptDir]
// exists yet.
func TestPlanSpawnRefusesWriteNothing(t *testing.T) {
	t.Parallel()
	p := spawnProject(t)
	if _, err := p.PlanSpawn(&Task{ID: "T-1", Workflow: "delivery", Status: "new"}, t.TempDir(), ""); err == nil {
		t.Fatal("want a refusal")
	}
	if _, err := os.Stat(filepath.Join(p.Root, PromptDir)); !os.IsNotExist(err) {
		t.Errorf("PromptDir must not exist after a refused spawn, got err = %v", err)
	}
}

func TestSpawnReusesAnExistingSession(t *testing.T) {
	t.Parallel()
	p := spawnProject(t)
	b := &fakeBackend{name: "fake", findFound: true, findRef: "workspace:9"}

	res, err := p.Spawn(context.Background(), developer, b, &Task{ID: "T-1", Workflow: "delivery", Status: "in-progress"}, t.TempDir(), "", false)
	if err != nil {
		t.Fatal(err)
	}
	if !b.findCalled {
		t.Error("Spawn did not call Find for an instance: reuse status")
	}
	if b.startCalled {
		t.Error("Spawn started a new session although Find found one")
	}
	if !res.Reused || res.Ref != "workspace:9" {
		t.Errorf("result = %+v", res)
	}
}

func TestSpawnRecordsASessionSpawnedEvent(t *testing.T) {
	t.Parallel()
	p := spawnProject(t)
	task := spawnableTask(t, p, "in-progress")
	b := &fakeBackend{name: "fake", startRef: "workspace:20", confirmOK: true}

	res, err := p.Spawn(context.Background(), developer, b, task, t.TempDir(), "", false)
	if err != nil {
		t.Fatal(err)
	}

	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	tt := s.Tasks[task.ID]
	if len(tt.Sessions) != 1 {
		t.Fatalf("Sessions = %+v, want one recorded session", tt.Sessions)
	}
	want := Session{Agent: "developer", Name: res.Plan.SessionName, Backend: "fake", Ref: "workspace:20", PromptHash: res.Plan.PromptHash, SpawnStatus: "in-progress", recordedSpawnStatus: "in-progress"}
	if tt.Sessions[0] != want {
		t.Errorf("recorded session = %+v, want %+v", tt.Sessions[0], want)
	}
	if res.Plan.PromptHash == "" {
		t.Error("the recorded plan carries no PromptHash")
	}
}

// TestSpawnRecordsTheSessionSpawnedCompactAt proves that the session.spawned
// event carries the agent type's own compact_at (testdata/spawn/profile.yaml
// gives developer 42), the same fact [SpawnPlan.CompactAt] resolved for the
// launcher script.
func TestSpawnRecordsTheSessionSpawnedCompactAt(t *testing.T) {
	t.Parallel()
	p := spawnProject(t)
	task := spawnableTask(t, p, "in-progress")
	b := &fakeBackend{name: "fake", startRef: "workspace:23", confirmOK: true}

	if _, err := p.Spawn(context.Background(), developer, b, task, t.TempDir(), "", false); err != nil {
		t.Fatal(err)
	}

	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	var found bool
	for _, e := range s.Tasks[task.ID].events {
		if e.ShortType() != TypeSessionSpawned {
			continue
		}
		var d SessionSpawned
		if err := e.DecodeData(&d); err != nil {
			t.Fatal(err)
		}
		found = true
		if d.CompactAt != 42 {
			t.Errorf("session.spawned CompactAt = %d, want 42", d.CompactAt)
		}
	}
	if !found {
		t.Fatal("no session.spawned event")
	}
}

// TestSpawnRecordsTheGroupTheBackendReports proves the wiring end to end:
// [Project.decideAndSpawn] hands the backend a plan with the project's
// default group name (no backends section at all, in testdata/spawn's
// acs.yaml), and once the backend reports back which group the session
// actually joined, the session.spawned event records it.
func TestSpawnRecordsTheGroupTheBackendReports(t *testing.T) {
	t.Parallel()
	p := spawnProject(t)
	task := spawnableTask(t, p, "in-progress")
	b := &fakeBackend{name: "fake", startRef: "workspace:22", startGroup: "test", confirmOK: true}

	if _, err := p.Spawn(context.Background(), developer, b, task, t.TempDir(), "", false); err != nil {
		t.Fatal(err)
	}
	if b.startPlan.Group != "test" {
		t.Errorf("Start got Group = %q, want the project's own name (no backends section is configured)", b.startPlan.Group)
	}

	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	var found bool
	for _, e := range s.Tasks[task.ID].events {
		if e.ShortType() != TypeSessionSpawned {
			continue
		}
		var d SessionSpawned
		if err := e.DecodeData(&d); err != nil {
			t.Fatal(err)
		}
		found = true
		if d.Group != "test" {
			t.Errorf("session.spawned Group = %q, want %q", d.Group, "test")
		}
	}
	if !found {
		t.Fatal("no session.spawned event")
	}
}

func TestSpawnReuseRecordsNoSession(t *testing.T) {
	t.Parallel()
	p := spawnProject(t)
	task := spawnableTask(t, p, "in-progress")
	b := &fakeBackend{name: "fake", findFound: true, findRef: "workspace:21"}

	if _, err := p.Spawn(context.Background(), developer, b, task, t.TempDir(), "", false); err != nil {
		t.Fatal(err)
	}

	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	if sessions := s.Tasks[task.ID].Sessions; len(sessions) != 0 {
		t.Errorf("Sessions = %+v, want none: reusing a session must record nothing", sessions)
	}
}

func TestSpawnStartsWhenReuseFindsNothing(t *testing.T) {
	t.Parallel()
	p := spawnProject(t)
	b := &fakeBackend{name: "fake", findFound: false, startRef: "workspace:10", confirmOK: true}
	cwd := t.TempDir()

	res, err := p.Spawn(context.Background(), developer, b, spawnableTask(t, p, "in-progress"), cwd, "", false)
	if err != nil {
		t.Fatal(err)
	}
	if !b.findCalled || !b.startCalled {
		t.Errorf("findCalled = %v, startCalled = %v", b.findCalled, b.startCalled)
	}
	if res.Reused || res.Ref != "workspace:10" || !res.Confirmed {
		t.Errorf("result = %+v", res)
	}
	if b.startPlan.Cwd != cwd {
		t.Errorf("Start got Cwd = %q, want %q", b.startPlan.Cwd, cwd)
	}
}

func TestSpawnSkipsFindWhenInstanceIsNotReuse(t *testing.T) {
	t.Parallel()
	p := spawnProject(t)
	b := &fakeBackend{name: "fake", startRef: "workspace:11"}

	res, err := p.Spawn(context.Background(), developer, b, spawnableTask(t, p, "in-testing"), t.TempDir(), "", false)
	if err != nil {
		t.Fatal(err)
	}
	if b.findCalled {
		t.Error("Spawn called Find for a status without instance: reuse")
	}
	if !b.startCalled || res.Ref != "workspace:11" {
		t.Errorf("result = %+v", res)
	}
}

func TestSpawnConfirmFailureIsNotFatal(t *testing.T) {
	t.Parallel()
	p := spawnProject(t)
	confirmErr := errors.New("could not read the screen")
	b := &fakeBackend{name: "fake", startRef: "workspace:12", confirmOK: false, confirmErr: confirmErr}

	res, err := p.Spawn(context.Background(), developer, b, spawnableTask(t, p, "in-progress"), t.TempDir(), "", false)
	if err != nil {
		t.Fatalf("a confirm failure must not fail Spawn: %v", err)
	}
	if res.Confirmed || !errors.Is(res.ConfirmError, confirmErr) {
		t.Errorf("result = %+v", res)
	}
}

func TestSpawnWritesThePromptAndTheLauncherScript(t *testing.T) {
	// Not parallel: it sets an environment variable of the process.
	t.Setenv("OTEL_RESOURCE_ATTRIBUTES", "")
	p := spawnProject(t)
	b := &fakeBackend{name: "fake", startRef: "workspace:13"}

	res, err := p.Spawn(context.Background(), developer, b, spawnableTask(t, p, "in-progress"), t.TempDir(), "", false)
	if err != nil {
		t.Fatal(err)
	}

	prompt, err := os.ReadFile(res.Plan.PromptFile)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(prompt), "developer prose") {
		t.Errorf("prompt file = %q, want the developer's own agent prose", prompt)
	}

	script, err := os.ReadFile(res.Plan.ScriptFile)
	if err != nil {
		t.Fatal(err)
	}
	golden, err := os.ReadFile("testdata/spawn/launcher.sh.golden")
	if err != nil {
		t.Fatal(err)
	}
	want := strings.NewReplacer(
		"{{ROOT}}", shQuote(p.Root),
		"{{PROMPT_FILE}}", shQuote(res.Plan.PromptFile),
		"{{PROMPT_HASH}}", shQuote(res.Plan.PromptHash),
		"{{TRACEPARENT}}", shQuote(res.Plan.Env["TRACEPARENT"]),
	).Replace(string(golden))
	if tp := res.Plan.Env["TRACEPARENT"]; !regexp.MustCompile(`^00-[0-9a-f]{32}-[0-9a-f]{16}-01$`).MatchString(tp) {
		t.Errorf("TRACEPARENT = %q, want the W3C form", tp)
	}
	if string(script) != want {
		t.Errorf("script file =\n%q\nwant (from the golden file)\n%q", script, want)
	}

	ignore, err := os.ReadFile(filepath.Join(p.Root, ".gitignore"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(ignore), "/"+PromptDir+"\n") {
		t.Errorf(".gitignore = %q, want it to ignore /%s", ignore, PromptDir)
	}
}

// TestSpawnLauncherScriptOmitsCompactAtWhenTheProfileSetsNone is
// [TestSpawnWritesThePromptAndTheLauncherScript]'s own negative case: the
// golden file it checks proves the launcher script has the harness's
// compact-at variable when testdata/spawn/profile.yaml's developer sets
// compact_at: 42; this test proves the same script has no such variable at
// all for tester, whose entry sets none.
func TestSpawnLauncherScriptOmitsCompactAtWhenTheProfileSetsNone(t *testing.T) {
	t.Parallel()
	p := spawnProject(t)
	b := &fakeBackend{name: "fake", startRef: "workspace:14"}

	res, err := p.Spawn(context.Background(), developer, b, spawnableTask(t, p, "in-testing"), t.TempDir(), "", false)
	if err != nil {
		t.Fatal(err)
	}
	if res.Plan.CompactAt != 0 {
		t.Errorf("Plan.CompactAt = %d, want 0: tester's own profile entry sets no compact_at", res.Plan.CompactAt)
	}

	script, err := os.ReadFile(res.Plan.ScriptFile)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(script), "CLAUDE_AUTOCOMPACT_PCT_OVERRIDE") {
		t.Errorf("script = %q, want no compact-at variable at all", script)
	}
}

// TestSpawnLauncherScriptKeepsTheInWindowQuestionToolForQuestionsWindow
// (ACS-95) proves the launcher script end to end for an agent type that
// sets questions: window: testdata/spawn/profile.yaml's tester does, and
// [TestSpawnWritesThePromptAndTheLauncherScript]'s own golden file already
// proves developer, which sets none, keeps the --disallowedTools flag.
func TestSpawnLauncherScriptKeepsTheInWindowQuestionToolForQuestionsWindow(t *testing.T) {
	t.Parallel()
	p := spawnProject(t)
	b := &fakeBackend{name: "fake", startRef: "workspace:15"}

	res, err := p.Spawn(context.Background(), developer, b, spawnableTask(t, p, "in-testing"), t.TempDir(), "", false)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Plan.KeepQuestionTool {
		t.Error("Plan.KeepQuestionTool = false, want true: tester's own profile entry sets questions: window")
	}

	script, err := os.ReadFile(res.Plan.ScriptFile)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(script), "--disallowedTools") {
		t.Errorf("script = %q, want no --disallowedTools flag: tester keeps its in-window question tool", script)
	}
}

// TestSpawnWithNoneBackendRecordsANotStartedSessionSpawnedEvent proves the
// acceptance criterion behind ACS_BACKEND=none: [Project.Spawn] on
// [NoneBackend] still folds the log, still records a session.spawned event
// (Backend "none", a "none:<n>" reference), and starts no real session —
// there is no backend call left that could have opened a real window.
func TestSpawnWithNoneBackendRecordsANotStartedSessionSpawnedEvent(t *testing.T) {
	t.Parallel()
	p := spawnProject(t)
	task := spawnableTask(t, p, "in-progress")

	res, err := p.Spawn(context.Background(), developer, NewNoneBackend(), task, t.TempDir(), "", false)
	if err != nil {
		t.Fatal(err)
	}
	if res.Reused {
		t.Fatal("NoneBackend never finds an existing session: Spawn must not report Reused")
	}
	if res.Backend != NoneBackendName {
		t.Errorf("Backend = %q, want %q", res.Backend, NoneBackendName)
	}
	if !strings.HasPrefix(res.Ref, "none:") {
		t.Errorf("Ref = %q, want a none: prefix", res.Ref)
	}

	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	tt := s.Tasks[task.ID]
	if len(tt.Sessions) != 1 {
		t.Fatalf("Sessions = %+v, want one recorded session", tt.Sessions)
	}
	want := Session{Agent: "developer", Name: res.Plan.SessionName, Backend: NoneBackendName, Ref: res.Ref, PromptHash: res.Plan.PromptHash, SpawnStatus: "in-progress", recordedSpawnStatus: "in-progress"}
	if tt.Sessions[0] != want {
		t.Errorf("recorded session = %+v, want %+v", tt.Sessions[0], want)
	}
}

func TestShQuoteRoundTripsThroughARealShell(t *testing.T) {
	t.Parallel()
	cases := []string{
		"",
		"plain",
		"has spaces",
		"it's got a quote",
		`a "double" quote, a $var, a ` + "`backtick`",
		"'''",
	}
	for _, s := range cases {
		got, err := runShell(t, "printf '%s' "+shQuote(s))
		if err != nil {
			t.Fatalf("shQuote(%q): %v", s, err)
		}
		if got != s {
			t.Errorf("shQuote(%q) round-tripped to %q", s, got)
		}
	}
}

func TestSpawnUsesTheHarnessTheProfileNames(t *testing.T) {
	t.Parallel()
	p := newProject(t, "testdata/spawn/fake-harness-profile.yaml")
	b := &fakeBackend{name: "fake-backend", startRef: "workspace:1"}
	task := mustCreate(t, p, "work")

	res, err := p.Spawn(context.Background(), developer, b, task, t.TempDir(), "", false)
	if err != nil {
		t.Fatal(err)
	}
	if res.Plan.Harness != fakeHarnessName {
		t.Errorf("Plan.Harness = %q, want %q", res.Plan.Harness, fakeHarnessName)
	}
	if res.Plan.PermissionMode != "only-mode" {
		t.Errorf("Plan.PermissionMode = %q, want the fake harness's own default", res.Plan.PermissionMode)
	}

	script, err := os.ReadFile(res.Plan.ScriptFile)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(script), "exec fake-agent --session ") {
		t.Errorf("script did not come from the fake harness: %q", script)
	}
}

func TestDetectActorAsksEveryRegisteredHarness(t *testing.T) {
	t.Parallel()
	p := spawnProject(t)
	env := func(kv map[string]string) func(string) string {
		return func(k string) string { return kv[k] }
	}

	_, err := DetectActor(p.Profile, env(map[string]string{fakeHarnessSessionVar: "f-1"}))
	if err == nil || !strings.Contains(err.Error(), fakeHarnessName) {
		t.Errorf("err = %v, want it to name %q", err, fakeHarnessName)
	}

	a, err := DetectActor(p.Profile, env(map[string]string{fakeHarnessSessionVar: "f-1", "ACS_AGENT": "developer"}))
	if err != nil || a.Session != "f-1" {
		t.Errorf("actor = %+v, %v", a, err)
	}
}

// notATest and isATest stand in for [testing.Testing] in
// [chooseBackend]'s own tests, so that a test can choose the answer instead
// of depending on its own status as a test binary.
func notATest() bool { return false }
func isATest() bool  { return true }

// noBackendEnv stands in for [os.Getenv] with ACS_BACKEND unset.
func noBackendEnv(string) string { return "" }

func TestChooseBackend(t *testing.T) {
	t.Parallel()
	found := func(string) (string, error) { return "/usr/local/bin/cmux", nil }
	notFound := func(string) (string, error) { return "", errors.New("not found") }

	b, err := chooseBackend(found, noBackendEnv, notATest)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := b.(CmuxBackend); !ok {
		t.Error("chooseBackend must return a CmuxBackend when cmux is on PATH")
	}

	b, err = chooseBackend(notFound, noBackendEnv, notATest)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := b.(TerminalBackend); !ok {
		t.Error("chooseBackend must return a TerminalBackend when cmux is not on PATH")
	}
}

// TestChooseBackendACSBackendOverridesThePathChoice proves that
// [backendEnvVar] picks the backend directly, whatever lookPath would have
// said, and that a value that names none of the three known backends is an
// error.
func TestChooseBackendACSBackendOverridesThePathChoice(t *testing.T) {
	t.Parallel()
	foundCmux := func(string) (string, error) { return "/usr/local/bin/cmux", nil }
	envOf := func(v string) func(string) string {
		return func(string) string { return v }
	}

	b, err := chooseBackend(foundCmux, envOf("terminal"), notATest)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := b.(TerminalBackend); !ok {
		t.Errorf("ACS_BACKEND=terminal must win over cmux on PATH, got %T", b)
	}

	b, err = chooseBackend(foundCmux, envOf(NoneBackendName), notATest)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := b.(NoneBackend); !ok {
		t.Errorf("ACS_BACKEND=none must select NoneBackend, got %T", b)
	}

	if _, err := chooseBackend(foundCmux, envOf("bogus"), notATest); err == nil {
		t.Error("an unknown ACS_BACKEND value must be an error")
	}
}

// TestChooseBackendGuardsATestThatSetNoBackend proves that a test binary
// (isTest reporting true) with ACS_BACKEND unset gets a backend that
// refuses every operation, and never even consults lookPath: the real
// backend must not be reachable at all, not merely unlikely to be reached.
func TestChooseBackendGuardsATestThatSetNoBackend(t *testing.T) {
	t.Parallel()
	lookPathCalled := false
	lookPath := func(string) (string, error) {
		lookPathCalled = true
		return "/usr/local/bin/cmux", nil
	}

	b, err := chooseBackend(lookPath, noBackendEnv, isATest)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := b.(guardBackend); !ok {
		t.Fatalf("chooseBackend = %T, want guardBackend", b)
	}
	if lookPathCalled {
		t.Error("chooseBackend must not consult lookPath once isTest reports true")
	}

	if _, _, err := b.Find(context.Background(), Place{}); !errors.Is(err, errRealSpawnBackendInTest) {
		t.Errorf("Find err = %v, want errRealSpawnBackendInTest", err)
	}
	if _, err := b.Start(context.Background(), SpawnPlan{}); !errors.Is(err, errRealSpawnBackendInTest) {
		t.Errorf("Start err = %v, want errRealSpawnBackendInTest", err)
	}
	if _, ok := b.CallerRef(); ok {
		t.Error("CallerRef must report false for guardBackend")
	}
	if _, err := b.Confirm(context.Background(), "ref"); !errors.Is(err, errRealSpawnBackendInTest) {
		t.Errorf("Confirm err = %v, want errRealSpawnBackendInTest", err)
	}
	if _, err := b.Close(context.Background(), "ref", Place{}); !errors.Is(err, errRealSpawnBackendInTest) {
		t.Errorf("Close err = %v, want errRealSpawnBackendInTest", err)
	}
}

// TestNoneBackendStartsNothingAndReturnsAFreshReference proves
// [NoneBackend]'s own shape: it never finds a session, it hands back a
// distinct "none:<n>" reference on each Start, and it reports every close as
// already gone.
func TestNoneBackendStartsNothingAndReturnsAFreshReference(t *testing.T) {
	t.Parallel()
	b := NewNoneBackend()

	if _, found, err := b.Find(context.Background(), Place{}); found || err != nil {
		t.Errorf("Find = %v, %v, want false, nil", found, err)
	}

	started1, err := b.Start(context.Background(), SpawnPlan{})
	if err != nil {
		t.Fatal(err)
	}
	started2, err := b.Start(context.Background(), SpawnPlan{})
	if err != nil {
		t.Fatal(err)
	}
	ref1, ref2 := started1.Ref, started2.Ref
	if ref1 == ref2 {
		t.Errorf("Start returned the same reference twice: %q", ref1)
	}
	if !strings.HasPrefix(ref1, "none:") || !strings.HasPrefix(ref2, "none:") {
		t.Errorf("references = %q, %q, want a none: prefix", ref1, ref2)
	}

	if confirmed, err := b.Confirm(context.Background(), ref1); !confirmed || err != nil {
		t.Errorf("Confirm = %v, %v, want true, nil", confirmed, err)
	}
	if result, err := b.Close(context.Background(), ref1, Place{}); result != CloseGone || err != nil {
		t.Errorf("Close = %q, %v, want %q, nil", result, err, CloseGone)
	}
}

// closeLoggedSession records, as `acs agents close` does, that task id's last
// open session is closed: the log then knows no session of the agent, and
// only a window that the backend finds by title is left.
func closeLoggedSession(t *testing.T, p *Project, id string) {
	t.Helper()
	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	task, err := s.Task(id)
	if err != nil {
		t.Fatal(err)
	}
	for i := len(task.Sessions) - 1; i >= 0; i-- {
		if sess := task.Sessions[i]; !sess.Closed {
			injectEvent(t, p, "system", TypeSessionClosed, id, SessionClosed{Backend: sess.Backend, Ref: sess.Ref, Result: CloseClosed})
			return
		}
	}
	t.Fatal("closeLoggedSession: no open session")
}

// recordDeadSession records a session.started hook event of a's session on
// task (the project when task is ""), from a harness process that has since
// exited.
func recordDeadSession(t *testing.T, p *Project, a Actor, task, sessionID string) {
	t.Helper()
	table := map[int]time.Time{4242: time.Date(2026, 1, 1, 8, 59, 0, 0, time.UTC)}
	p.processStartTimeFunc = fakeProcessTable(table)
	p.getenv = func(k string) string {
		if k == HarnessPIDEnv {
			return "4242"
		}
		return ""
	}
	if err := p.RecordHook(a, task, harness.HookSessionStart, harness.HookData{SessionID: sessionID}); err != nil {
		t.Fatal(err)
	}
	delete(table, 4242)
}

// reportSessionStart returns an onStart function for a [fakeBackend] that
// reports the session.started hook event that a resumed session sends: it
// has the ID that the resume continues.
func reportSessionStart(t *testing.T, p *Project, a Actor, task string) func(SpawnPlan) {
	return func(plan SpawnPlan) {
		t.Helper()
		id := plan.ResumeSessionID
		if id == "" {
			id = "fresh-session"
		}
		if err := p.RecordHook(a, task, harness.HookSessionStart, harness.HookData{SessionID: id}); err != nil {
			t.Fatal(err)
		}
	}
}

func TestResourceAttributesKeepTheSpawnersAndOverrideOnlyAcsKeys(t *testing.T) {
	t.Parallel()
	p := &Project{Config: Config{Name: "proj"}}
	p.getenv = func(string) string { return "team=me,acs.agent=wrong,acs.task.id=X-9" }

	if got, want := p.resourceAttributes("T-1", "developer"), "team=me,acs.project=proj,acs.task.id=T-1,acs.agent=developer"; got != want {
		t.Errorf("task session = %q, want %q", got, want)
	}
	if got, want := p.resourceAttributes("", "coordinator"), "team=me,acs.project=proj,acs.agent=coordinator"; got != want {
		t.Errorf("project session = %q, want %q", got, want)
	}
}

func TestResourceAttributesEncodeUnsafeCharacters(t *testing.T) {
	t.Parallel()
	p := &Project{Config: Config{Name: "my proj,x"}}
	p.getenv = func(string) string { return "" }
	if got, want := p.resourceAttributes("", "architect"), "acs.project=my%20proj%2Cx,acs.agent=architect"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestTraceparentNamesTheStayTheSessionRunsIn(t *testing.T) {
	t.Parallel()
	p := &Project{Config: Config{Name: "proj"}}
	task := &Task{ID: "T-1", StayStatus: "in-development", StayCount: 3}
	trace, span := traceid.StayParent("proj", "T-1", 3)
	if got, want := p.traceparent(task), fmt.Sprintf("00-%x-%x-01", trace, span); got != want {
		t.Errorf("traceparent = %q, want %q", got, want)
	}
}

func TestStayOrdinalOnMove(t *testing.T) {
	t.Parallel()
	task := &Task{StayStatus: "in-development", StayCount: 3}
	for _, c := range []struct {
		name, to, transition string
		want                 int
	}{
		{"another status", "in-review", "hand-over", 4},
		{"the same status, by a transition", "in-development", "send-back", 4},
		{"the same status, without a transition", "in-development", "", 3},
	} {
		if got := task.StayOrdinalOnMove(c.to, c.transition); got != c.want {
			t.Errorf("%s: ordinal = %d, want %d", c.name, got, c.want)
		}
	}
}

func TestPlanSpawnCarriesTheStackVariablesOfAStackedTaskOnly(t *testing.T) {
	t.Parallel()
	p := spawnProject(t)
	base := mustCreate(t, p, "base")
	stacked := mustStack(t, p, "stacked", base.ID)
	stacked.Status = "in-progress"
	alone := mustCreate(t, p, "alone")
	alone.Status = "in-progress"

	for _, c := range []struct {
		name string
		task *Task
		want map[string]string
	}{
		{"stacked on a base with no branch", stacked, map[string]string{"ACS_STACKED_ON": base.ID}},
		{"not stacked", alone, map[string]string{}},
	} {
		plan, err := p.PlanSpawn(c.task, t.TempDir(), "")
		if err != nil {
			t.Fatal(err)
		}
		got := map[string]string{}
		for name, value := range plan.Env {
			if strings.HasPrefix(name, "ACS_STACKED") {
				got[name] = value
			}
		}
		if !maps.Equal(got, c.want) {
			t.Errorf("%s: stack variables = %v, want %v", c.name, got, c.want)
		}
	}
}

func (fakeHarness) RefuseToolCall(string) ([]byte, error) {
	return nil, harness.ErrToolRefusalNotSupported
}
