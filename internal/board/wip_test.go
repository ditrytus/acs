package board

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// wipProfile gives developer a limit of two and deployer a limit of one, so
// that tests can prove a work-in-progress limit is enforced on entry, is
// not enforced on a move within the same owner, and is shared by a status
// that two workflows both use.
const wipProfile = `
profile: wip
task_types: {feature: delivery, chore: ops}
agents:
  coordinator: {model: opus}
  developer:   {model: sonnet, limit: 2}
  deployer:    {model: sonnet, limit: 1}
workflows:
  delivery:
    statuses:
      new:               {category: todo,   owner: coordinator}
      in-progress:       {category: active, owner: developer}
      needs-fix:         {category: active, owner: developer}
      review:            {category: active, owner: human}
      rollout:           {category: active, owner: deployer}
      awaiting-decision: {category: frozen, interrupt: decision}
      done:              {category: done,   final: true}
    transitions:
      - {from: new, to: in-progress, restrict: [coordinator, human]}
      - {from: in-progress, to: needs-fix, restrict: [developer, human]}
      - {from: needs-fix, to: in-progress, restrict: [developer, human]}
      - {from: in-progress, to: review, restrict: [developer, human]}
      - {from: review, to: in-progress, restrict: human}
      - {from: review, to: rollout, restrict: human}
      - {from: rollout, to: done, restrict: [deployer, human]}
  ops:
    statuses:
      new:     {category: todo,   owner: coordinator}
      rollout: {category: active, owner: deployer}
      done:    {category: done,   final: true}
    transitions:
      - {from: new, to: rollout, restrict: [coordinator, human]}
      - {from: rollout, to: done, restrict: [deployer, human]}
`

func wipProject(t *testing.T) *Project {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "profile.yaml")
	if err := os.WriteFile(path, []byte(wipProfile), 0o644); err != nil {
		t.Fatal(err)
	}
	// developer.md backs a real prompt composition, needed only once
	// TestWIPLimitAWaitingTaskKeepsItsSlot's own answer runs in-progress's
	// agent.spawn (ACS-140); harmless for every other test here.
	if err := os.MkdirAll(filepath.Join(dir, "agents"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "agents", "developer.md"), []byte("developer prose\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return newProject(t, path)
}

func TestWIPLimitRefusesAnEntryAtTheLimit(t *testing.T) {
	p := wipProject(t)
	a, b, c := mustCreate(t, p, "a"), mustCreate(t, p, "b"), mustCreate(t, p, "c")
	mustMove(t, p, coordinator, a.ID, "in-progress")
	mustMove(t, p, coordinator, b.ID, "in-progress")

	_, err := p.MoveTask(coordinator, Move{ID: c.ID, To: "in-progress"})
	want := fmt.Sprintf("developer is at its limit (2 of 2): %s, %s", a.ID, b.ID)
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("err = %v, want it to contain %q", err, want)
	}
}

func TestWIPLimitFreesASlotWhenATaskLeaves(t *testing.T) {
	p := wipProject(t)
	a, b, c := mustCreate(t, p, "a"), mustCreate(t, p, "b"), mustCreate(t, p, "c")
	mustMove(t, p, coordinator, a.ID, "in-progress")
	mustMove(t, p, coordinator, b.ID, "in-progress")
	if _, err := p.MoveTask(coordinator, Move{ID: c.ID, To: "in-progress"}); err == nil {
		t.Fatal("want the limit to refuse c while developer is full")
	}

	mustMove(t, p, developer, a.ID, "review")
	mustMove(t, p, coordinator, c.ID, "in-progress")
}

func TestWIPLimitAWaitingTaskKeepsItsSlot(t *testing.T) {
	p := wipProject(t)
	p.spawnBackend = &fakeBackend{name: "fake", startRef: "workspace:1"}
	a, b, c := mustCreate(t, p, "a"), mustCreate(t, p, "b"), mustCreate(t, p, "c")
	mustMove(t, p, coordinator, a.ID, "in-progress")
	mustMove(t, p, coordinator, b.ID, "in-progress")
	mustAsk(t, p, developer, a.ID, "how should this work?")

	_, err := p.MoveTask(coordinator, Move{ID: c.ID, To: "in-progress"})
	if err == nil || !strings.Contains(err.Error(), "developer is at its limit (2 of 2)") {
		t.Fatalf("a task waiting on a decision must still hold its slot: err = %v", err)
	}

	if _, err := p.AnswerTask(coordinator, a.ID, "like this"); err != nil {
		t.Fatal(err)
	}
	if _, err := p.MoveTask(coordinator, Move{ID: c.ID, To: "in-progress"}); err == nil {
		t.Fatal("the return from the interrupt must not free a second slot")
	}
}

func TestWIPLimitSharesTheCountAcrossWorkflows(t *testing.T) {
	p := wipProject(t)
	a := mustCreate(t, p, "delivery work")
	mustMove(t, p, coordinator, a.ID, "in-progress")
	mustMove(t, p, developer, a.ID, "review")
	mustMove(t, p, human, a.ID, "rollout")

	b, err := p.CreateTask(human, NewTask{Title: "ops work", Type: "chore"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = p.MoveTask(coordinator, Move{ID: b.ID, To: "rollout"})
	want := fmt.Sprintf("deployer is at its limit (1 of 1): %s", a.ID)
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("err = %v, want it to contain %q", err, want)
	}
}

func TestWIPLimitMoveWithinTheSameOwnerIsNotAnEntry(t *testing.T) {
	p := wipProject(t)
	a, b := mustCreate(t, p, "a"), mustCreate(t, p, "b")
	mustMove(t, p, coordinator, a.ID, "in-progress")
	mustMove(t, p, coordinator, b.ID, "in-progress")

	// developer is now at its limit; a move to another status that
	// developer also owns is not an entry, and must still pass.
	mustMove(t, p, developer, a.ID, "needs-fix")
	mustMove(t, p, developer, a.ID, "in-progress")
}

func TestWIPLimitNeverRefusesAHuman(t *testing.T) {
	p := wipProject(t)
	a, b, c := mustCreate(t, p, "a"), mustCreate(t, p, "b"), mustCreate(t, p, "c")
	mustMove(t, p, coordinator, a.ID, "in-progress")
	mustMove(t, p, coordinator, b.ID, "in-progress")

	moved, err := p.MoveTask(human, Move{ID: c.ID, To: "in-progress"})
	if err != nil {
		t.Fatalf("a human's move must skip the work-in-progress limit, no --force needed: %v", err)
	}
	var d TaskMoved
	moved.Events[len(moved.Events)-1].DecodeData(&d)
	if d.Override {
		t.Error("skipping the limit is not an override: the rule is for agents, not for the human")
	}
	if d.Forced {
		t.Error("the move needed no --force")
	}
}

func TestWIPLimitCountCanExceedTheLimitAfterAHumanMove(t *testing.T) {
	p := wipProject(t)
	a, b, c, d := mustCreate(t, p, "a"), mustCreate(t, p, "b"), mustCreate(t, p, "c"), mustCreate(t, p, "d")
	mustMove(t, p, coordinator, a.ID, "in-progress")
	mustMove(t, p, coordinator, b.ID, "in-progress")
	mustMove(t, p, human, c.ID, "in-progress")

	_, err := p.MoveTask(coordinator, Move{ID: d.ID, To: "in-progress"})
	want := fmt.Sprintf("developer is at its limit (3 of 2): %s, %s, %s", a.ID, b.ID, c.ID)
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("err = %v, want it to contain %q", err, want)
	}
}

func TestWIPLimitOptionsNameNoReasonForAHuman(t *testing.T) {
	p := wipProject(t)
	a, b, c := mustCreate(t, p, "a"), mustCreate(t, p, "b"), mustCreate(t, p, "c")
	mustMove(t, p, coordinator, a.ID, "in-progress")
	mustMove(t, p, coordinator, b.ID, "in-progress")

	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	for _, o := range p.Options(s, s.Tasks[c.ID], human) {
		if o.Transition.To != "in-progress" {
			continue
		}
		for _, blocked := range o.Blocked {
			if strings.Contains(blocked, "developer is at its limit") {
				t.Error("acs show must not tell a human about a limit that never refuses their move")
			}
		}
	}
}

func TestAgentCountsIncludesAWaitingTasksReturnOwner(t *testing.T) {
	p := wipProject(t)
	a, b := mustCreate(t, p, "a"), mustCreate(t, p, "b")
	mustMove(t, p, coordinator, a.ID, "in-progress")
	mustMove(t, p, coordinator, b.ID, "in-progress")
	mustAsk(t, p, developer, a.ID, "how should this work?")

	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	counts := p.AgentCounts(s)
	if counts["developer"] != 2 {
		t.Errorf("developer count = %d, want 2 (a still holds its slot while it waits)", counts["developer"])
	}
	if counts["deployer"] != 0 {
		t.Errorf("deployer count = %d, want 0", counts["deployer"])
	}
}

func TestWIPLimitOptionsNameTheReasonAmongTheBlockedReasons(t *testing.T) {
	p := wipProject(t)
	a, b, c := mustCreate(t, p, "a"), mustCreate(t, p, "b"), mustCreate(t, p, "c")
	mustMove(t, p, coordinator, a.ID, "in-progress")
	mustMove(t, p, coordinator, b.ID, "in-progress")

	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	var found bool
	for _, o := range p.Options(s, s.Tasks[c.ID], coordinator) {
		if o.Transition.To != "in-progress" {
			continue
		}
		for _, blocked := range o.Blocked {
			if strings.Contains(blocked, "developer is at its limit") {
				found = true
			}
		}
	}
	if !found {
		t.Error("acs show must list the work-in-progress limit among the reasons the move is blocked")
	}
}
