package board

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/ditrytus/acs/internal/harness"
	_ "github.com/ditrytus/acs/internal/harness/claudecode" // registers the harness these tests spawn
)

func startProject(t *testing.T) *Project {
	return newProject(t, "testdata/start/profile.yaml")
}

// fakeHarnessProject uses testdata/start/profile-fake-harness.yaml, whose
// coordinator runs on [fakeHarness] instead of claude-code, so a test can
// drive [harness.ErrResumeNotSupported]'s own path through
// [Project.decideAndStart].
func fakeHarnessProject(t *testing.T) *Project {
	return newProject(t, "testdata/start/profile-fake-harness.yaml")
}

func TestPlanStart(t *testing.T) {
	p := startProject(t)
	plan, err := p.PlanStart("coordinator", "")
	if err != nil {
		t.Fatal(err)
	}
	if plan.SessionName != "acs-test-coordinator" {
		t.Errorf("SessionName = %q", plan.SessionName)
	}
	if plan.Cwd != p.Root {
		t.Errorf("Cwd = %q, want the project root %q", plan.Cwd, p.Root)
	}
	if plan.Message != startMessage {
		t.Errorf("Message = %q, want %q", plan.Message, startMessage)
	}
	if !strings.Contains(plan.PromptText, "coordinator prose") {
		t.Errorf("PromptText = %q, want the coordinator's own agent prose", plan.PromptText)
	}
	want := map[string]string{"ACS_AGENT": "coordinator", "ACS_BOARD": p.Root}
	for k, v := range want {
		if plan.Env[k] != v {
			t.Errorf("Env[%s] = %q, want %q", k, plan.Env[k], v)
		}
	}
	if _, ok := plan.Env["ACS_TASK"]; ok {
		t.Error("a project session's env must carry no ACS_TASK")
	}
	if plan.PromptHash == "" {
		t.Error("PlanStart must fill in a prompt hash")
	}
}

func TestPlanStartRefusesATaskScopeType(t *testing.T) {
	p := startProject(t)
	_, err := p.PlanStart("developer", "")
	if err == nil {
		t.Fatal("a task-scope type must be refused")
	}
	if !strings.Contains(err.Error(), "not a project-scope agent type") {
		t.Errorf("error = %q", err.Error())
	}
}

func TestPlanStartRefusesAnUnknownType(t *testing.T) {
	p := startProject(t)
	if _, err := p.PlanStart("nobody", ""); err == nil {
		t.Fatal("an unknown agent type must be refused")
	}
}

func TestStartRunsOnceAndRecordsTheSession(t *testing.T) {
	p := startProject(t)
	b := &fakeBackend{name: "fake", startRef: "workspace:1", confirmOK: true}

	res, err := p.Start(context.Background(), human, b, "coordinator", "", false)
	if err != nil {
		t.Fatal(err)
	}
	if res.Reused {
		t.Error("the first start must not be reused")
	}
	if res.Ref != "workspace:1" {
		t.Errorf("Ref = %q", res.Ref)
	}

	events, err := p.Log.ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	var found bool
	for _, e := range events {
		if e.ShortType() == TypeSessionSpawned && e.Subject == "" {
			found = true
		}
	}
	if !found {
		t.Error("Start must record a session.spawned event with no task subject")
	}
}

// TestStartRefusesASecond proves d19's rule for a project session: unlike
// [Project.Spawn], a second Start while the first is still live, and the
// backend still finds its workspace by title, is an error, not a silent
// reuse.
func TestStartRefusesASecond(t *testing.T) {
	p := startProject(t)
	b := &fakeBackend{name: "fake", startRef: "workspace:1", confirmOK: true, findFound: true, findRef: "workspace:1"}

	if _, err := p.Start(context.Background(), human, b, "coordinator", "", false); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Start(context.Background(), human, b, "coordinator", "", false); err == nil {
		t.Fatal("a second start while the first is live must be refused")
	}
}

// TestStartForceNewStartsAnotherLiveOne proves --force-new skips the live
// check, for a human restarting a session that hangs.
func TestStartForceNewStartsAnotherLiveOne(t *testing.T) {
	p := startProject(t)
	b := &fakeBackend{name: "fake", startRef: "workspace:1", confirmOK: true}

	if _, err := p.Start(context.Background(), human, b, "coordinator", "", false); err != nil {
		t.Fatal(err)
	}
	b.startRef = "workspace:2"
	res, err := p.Start(context.Background(), human, b, "coordinator", "", true)
	if err != nil {
		t.Fatal(err)
	}
	if res.Ref != "workspace:2" {
		t.Errorf("Ref = %q, want the fresh session --force-new started", res.Ref)
	}
}

// TestStartDoesNotBlockADifferentProjectScopeType proves the live check is
// scoped to one agent type: the architect starts fine while the
// coordinator's own session is still live.
func TestStartDoesNotBlockADifferentProjectScopeType(t *testing.T) {
	p := startProject(t)
	b := &fakeBackend{name: "fake", startRef: "workspace:1", confirmOK: true}
	if _, err := p.Start(context.Background(), human, b, "coordinator", "", false); err != nil {
		t.Fatal(err)
	}
	b.startRef = "workspace:2"
	if _, err := p.Start(context.Background(), human, b, "architect", "", false); err != nil {
		t.Fatalf("a different project-scope type must not be blocked by the coordinator's own live session: %v", err)
	}
}

func TestStartRefusesWhenNotHuman(t *testing.T) {
	p := startProject(t)
	b := &fakeBackend{name: "fake", startRef: "workspace:1", confirmOK: true}
	if _, err := p.Start(context.Background(), coordinator, b, "coordinator", "", false); err == nil {
		t.Fatal("acs start must refuse an agent's own shell")
	}
	if b.startCalled {
		t.Error("a refused start must not touch the backend")
	}
}

func TestStartRefusesATaskScopeType(t *testing.T) {
	p := startProject(t)
	b := &fakeBackend{name: "fake"}
	if _, err := p.Start(context.Background(), human, b, "developer", "", false); err == nil {
		t.Fatal("acs start must refuse a task-scope agent type")
	}
}

// TestStartResumesAGoneWindowWithAKnownSessionID is ACS-135's central
// case: the log still calls the coordinator's session live, but the
// backend's Find no longer finds its workspace by title (ACS-107) — a
// cmux restart, a closed terminal — and a session.started hook event
// already told the log the harness session ID that first session ran as.
// Start resumes that ID, in the same environment and cwd a fresh start
// would use, instead of refusing or starting a wholly new conversation.
func TestStartResumesAGoneWindowWithAKnownSessionID(t *testing.T) {
	p := startProject(t)
	b := &fakeBackend{name: "fake", startRef: "workspace:1", confirmOK: true, findFound: true, findRef: "workspace:1"}
	if _, err := p.Start(context.Background(), human, b, "coordinator", "", false); err != nil {
		t.Fatal(err)
	}
	if err := p.RecordHook(coordinator, "", harness.HookSessionStart, harness.HookData{SessionID: "claude-session-1"}); err != nil {
		t.Fatal(err)
	}

	b.findFound, b.startRef = false, "workspace:2"
	res, err := p.Start(context.Background(), human, b, "coordinator", "", false)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Resumed {
		t.Error("Start must resume when the window is gone and a session ID is on record")
	}
	if res.SessionID != "claude-session-1" {
		t.Errorf("SessionID = %q, want %q", res.SessionID, "claude-session-1")
	}
	if res.Ref != "workspace:2" {
		t.Errorf("Ref = %q, want the fresh workspace %q", res.Ref, "workspace:2")
	}
	if b.startPlan.ResumeSessionID != "claude-session-1" {
		t.Errorf("startPlan.ResumeSessionID = %q, want %q", b.startPlan.ResumeSessionID, "claude-session-1")
	}
	if b.startPlan.Cwd != p.Root || b.startPlan.Env["ACS_AGENT"] != "coordinator" {
		t.Errorf("startPlan = %+v, want the same environment and cwd a fresh start would use", b.startPlan)
	}

	script, err := os.ReadFile(b.startPlan.ScriptFile)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(script), "--resume") || !strings.Contains(string(script), "claude-session-1") {
		t.Errorf("script = %q, want a --resume flag naming the resumed session", script)
	}

	events, err := p.Log.ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	var recorded bool
	for _, e := range events {
		if e.ShortType() != TypeSessionSpawned || e.Subject != "" {
			continue
		}
		var d SessionSpawned
		if err := e.DecodeData(&d); err != nil {
			t.Fatal(err)
		}
		if d.Ref != "workspace:2" {
			continue
		}
		recorded = true
		if !d.Resumed || d.SessionID != "claude-session-1" {
			t.Errorf("SessionSpawned = %+v, want Resumed true and SessionID %q", d, "claude-session-1")
		}
	}
	if !recorded {
		t.Error("Start must record a session.spawned event for the resumed session")
	}
}

// TestStartFreshWithANoteWhenNoSessionIDIsKnown proves the other half of
// the same decision: the window is gone, but the log never recorded a
// session.started hook event for the coordinator's last spawn, so there is
// no harness session ID to resume. Start begins a wholly new session in
// its place, and explains why in Note, rather than resuming nothing or
// refusing over a session the log cannot back up.
func TestStartFreshWithANoteWhenNoSessionIDIsKnown(t *testing.T) {
	p := startProject(t)
	b := &fakeBackend{name: "fake", startRef: "workspace:1", confirmOK: true, findFound: true, findRef: "workspace:1"}
	if _, err := p.Start(context.Background(), human, b, "coordinator", "", false); err != nil {
		t.Fatal(err)
	}

	b.findFound, b.startRef = false, "workspace:2"
	res, err := p.Start(context.Background(), human, b, "coordinator", "", false)
	if err != nil {
		t.Fatal(err)
	}
	if res.Resumed {
		t.Error("Start must not resume with no session ID on record")
	}
	if b.startPlan.ResumeSessionID != "" {
		t.Errorf("startPlan.ResumeSessionID = %q, want none", b.startPlan.ResumeSessionID)
	}
	if res.Note == "" {
		t.Error("Start must explain in Note why it started fresh over a session the log still calls live")
	}
	if res.Ref != "workspace:2" {
		t.Errorf("Ref = %q, want the fresh session %q", res.Ref, "workspace:2")
	}
}

// TestStartOffersForceNewWhenTheHarnessCannotResume proves the last case:
// a live session with no workspace the backend can find, and a session ID
// on record, but the harness itself cannot resume that particular ID
// ([harness.ErrResumeNotSupported]). Start refuses rather than silently
// starting a fresh session in its place, and names --force-new as the way
// past it.
func TestStartOffersForceNewWhenTheHarnessCannotResume(t *testing.T) {
	p := fakeHarnessProject(t)
	b := &fakeBackend{name: "fake", startRef: "workspace:1", confirmOK: true, findFound: true, findRef: "workspace:1"}
	if _, err := p.Start(context.Background(), human, b, "coordinator", "", false); err != nil {
		t.Fatal(err)
	}
	if err := p.RecordHook(coordinator, "", harness.HookSessionStart, harness.HookData{SessionID: fakeHarnessUnresumableSession}); err != nil {
		t.Fatal(err)
	}

	b.findFound = false
	if _, err := p.Start(context.Background(), human, b, "coordinator", "", false); err == nil {
		t.Fatal("Start must refuse when the harness cannot resume the recorded session ID")
	} else if !strings.Contains(err.Error(), "--force-new") {
		t.Errorf("err = %q, want it to offer --force-new", err.Error())
	}
}
