package board

import (
	"context"
	"strings"
	"testing"

	_ "github.com/ditrytus/acs/internal/harness/claudecode" // registers the harness these tests spawn
)

func startProject(t *testing.T) *Project {
	return newProject(t, "testdata/start/profile.yaml")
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
// [Project.Spawn], a second Start while the first is still live is an
// error, not a silent reuse.
func TestStartRefusesASecond(t *testing.T) {
	p := startProject(t)
	b := &fakeBackend{name: "fake", startRef: "workspace:1", confirmOK: true}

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
