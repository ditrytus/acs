package board

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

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

// A fakeBackend is a [Backend] whose answers and calls a test controls and
// observes.
type fakeBackend struct {
	name string

	findRef, startRef       string
	findFound, confirmOK    bool
	findErr, startErr       error
	confirmErr              error
	findCalled, startCalled bool
	confirmCalled           bool
	startPlan               SpawnPlan
}

func (f *fakeBackend) Name() string { return f.name }

func (f *fakeBackend) Find(context.Context, string) (string, bool, error) {
	f.findCalled = true
	return f.findRef, f.findFound, f.findErr
}

func (f *fakeBackend) Start(_ context.Context, plan SpawnPlan) (string, error) {
	f.startCalled, f.startPlan = true, plan
	return f.startRef, f.startErr
}

func (f *fakeBackend) Confirm(context.Context, string) (bool, error) {
	f.confirmCalled = true
	return f.confirmOK, f.confirmErr
}

func TestPlanSpawn(t *testing.T) {
	p := spawnProject(t)
	cwd := t.TempDir()

	plan, err := p.PlanSpawn(&Task{ID: "T-1", Workflow: "delivery", Status: "in-progress"}, cwd, "")
	if err != nil {
		t.Fatal(err)
	}
	if plan.SessionName != "acs-test-T-1-developer" {
		t.Errorf("SessionName = %q", plan.SessionName)
	}
	if plan.Title != "T-1 developer" {
		t.Errorf("Title = %q", plan.Title)
	}
	if plan.Model != "sonnet" {
		t.Errorf("Model = %q", plan.Model)
	}
	if plan.PermissionMode != DefaultPermissionMode {
		t.Errorf("PermissionMode = %q, want the default", plan.PermissionMode)
	}
	if plan.PromptText != "developer prose\n" {
		t.Errorf("PromptText = %q", plan.PromptText)
	}
	if plan.Message != "You are the developer of T-1. Start with: acs show T-1" {
		t.Errorf("Message = %q", plan.Message)
	}
	want := map[string]string{"ACS_AGENT": "developer", "ACS_TASK": "T-1", "ACS_BOARD": p.Root}
	for k, v := range want {
		if plan.Env[k] != v {
			t.Errorf("Env[%s] = %q, want %q", k, plan.Env[k], v)
		}
	}
}

func TestPlanSpawnRefusesAMissingWorktree(t *testing.T) {
	p := spawnProject(t)
	if _, err := p.PlanSpawn(&Task{ID: "T-1", Workflow: "delivery", Status: "in-progress"}, filepath.Join(t.TempDir(), "does-not-exist"), ""); err == nil {
		t.Error("a worktree that does not exist must be an error")
	}
	if _, err := p.PlanSpawn(&Task{ID: "T-1", Workflow: "delivery", Status: "in-progress"}, "", ""); err == nil {
		t.Error("an empty cwd must be an error")
	}
}

func TestPlanSpawnRefusesAnUnknownPermissionMode(t *testing.T) {
	p := spawnProject(t)
	if _, err := p.PlanSpawn(&Task{ID: "T-1", Workflow: "delivery", Status: "in-progress"}, t.TempDir(), "not-a-mode"); err == nil {
		t.Error("an unknown permission mode must be an error")
	}
}

func TestPlanSpawnRefusesAStatusOwnedByAHuman(t *testing.T) {
	p := spawnProject(t)
	if _, err := p.PlanSpawn(&Task{ID: "T-1", Workflow: "delivery", Status: "review"}, t.TempDir(), ""); err == nil {
		t.Error("a status owned by human must be an error, because there is nothing to spawn")
	}
}

func TestSpawnReusesAnExistingSession(t *testing.T) {
	p := spawnProject(t)
	b := &fakeBackend{name: "fake", findFound: true, findRef: "workspace:9"}

	res, err := p.Spawn(context.Background(), b, &Task{ID: "T-1", Workflow: "delivery", Status: "in-progress"}, t.TempDir(), "")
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

func TestSpawnStartsWhenReuseFindsNothing(t *testing.T) {
	p := spawnProject(t)
	b := &fakeBackend{name: "fake", findFound: false, startRef: "workspace:10", confirmOK: true}
	cwd := t.TempDir()

	res, err := p.Spawn(context.Background(), b, &Task{ID: "T-1", Workflow: "delivery", Status: "in-progress"}, cwd, "")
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
	p := spawnProject(t)
	b := &fakeBackend{name: "fake", startRef: "workspace:11"}

	res, err := p.Spawn(context.Background(), b, &Task{ID: "T-1", Workflow: "delivery", Status: "in-testing"}, t.TempDir(), "")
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
	p := spawnProject(t)
	confirmErr := errors.New("could not read the screen")
	b := &fakeBackend{name: "fake", startRef: "workspace:12", confirmOK: false, confirmErr: confirmErr}

	res, err := p.Spawn(context.Background(), b, &Task{ID: "T-1", Workflow: "delivery", Status: "in-progress"}, t.TempDir(), "")
	if err != nil {
		t.Fatalf("a confirm failure must not fail Spawn: %v", err)
	}
	if res.Confirmed || !errors.Is(res.ConfirmError, confirmErr) {
		t.Errorf("result = %+v", res)
	}
}

func TestSpawnWritesThePromptAndTheLauncherScript(t *testing.T) {
	p := spawnProject(t)
	b := &fakeBackend{name: "fake", startRef: "workspace:13"}

	res, err := p.Spawn(context.Background(), b, &Task{ID: "T-1", Workflow: "delivery", Status: "in-progress"}, t.TempDir(), "")
	if err != nil {
		t.Fatal(err)
	}

	prompt, err := os.ReadFile(res.Plan.PromptFile)
	if err != nil {
		t.Fatal(err)
	}
	if string(prompt) != "developer prose\n" {
		t.Errorf("prompt file = %q", prompt)
	}

	script, err := os.ReadFile(res.Plan.ScriptFile)
	if err != nil {
		t.Fatal(err)
	}
	want := "#!/bin/sh\n" +
		"export ACS_AGENT='developer'\n" +
		"export ACS_BOARD=" + shQuote(p.Root) + "\n" +
		"export ACS_TASK='T-1'\n" +
		"exec claude --name 'acs-test-T-1-developer' --model 'sonnet' --permission-mode 'bypassPermissions'" +
		" --append-system-prompt-file " + shQuote(res.Plan.PromptFile) +
		" 'You are the developer of T-1. Start with: acs show T-1'\n"
	if string(script) != want {
		t.Errorf("script file =\n%q\nwant\n%q", script, want)
	}

	ignore, err := os.ReadFile(filepath.Join(p.Root, ".gitignore"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(ignore), "/"+PromptDir+"\n") {
		t.Errorf(".gitignore = %q, want it to ignore /%s", ignore, PromptDir)
	}
}

func TestShQuoteRoundTripsThroughARealShell(t *testing.T) {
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

func TestChooseBackend(t *testing.T) {
	found := func(string) (string, error) { return "/usr/local/bin/cmux", nil }
	notFound := func(string) (string, error) { return "", errors.New("not found") }

	if _, ok := chooseBackend(found).(CmuxBackend); !ok {
		t.Error("chooseBackend must return a CmuxBackend when cmux is on PATH")
	}
	if _, ok := chooseBackend(notFound).(TerminalBackend); !ok {
		t.Error("chooseBackend must return a TerminalBackend when cmux is not on PATH")
	}
}
