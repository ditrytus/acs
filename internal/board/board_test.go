package board

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ditrytus/acs/internal/eventlog"
	"github.com/ditrytus/acs/internal/harness"
	"github.com/ditrytus/acs/internal/profile"
)

// noEnv is an empty environment: the actor is a human outside Claude Code.
func noEnv(string) string { return "" }

var (
	human       = Actor{Name: profile.ActorHuman}
	coordinator = Actor{Name: profile.ActorCoordinator, Session: "s-coord"}
	developer   = Actor{Name: "developer", Session: "s-dev"}
)

// newProject makes a project in a temporary directory with the profile at
// profilePath, without checkpoints.
func newProject(t *testing.T, profilePath string) *Project {
	t.Helper()
	abs, err := filepath.Abs(profilePath)
	if err != nil {
		t.Fatal(err)
	}
	p, err := Init(t.TempDir(), Config{Name: "test", Prefix: "T", Profile: abs, Checkpoint: CheckpointOff, Fixture: true}, noEnv)
	if err != nil {
		t.Fatal(err)
	}
	p.resumeConfirmTimeout = 20 * time.Millisecond
	p.ancestorsFunc = func() ([]harness.Process, error) { return nil, nil }
	return p
}

func personal(t *testing.T) *Project {
	return newProject(t, "../../examples/personal/profile.yaml")
}

// writeStubTriggers writes the two probe files that
// ../../examples/personal/profile.yaml's triggers name, in dir/triggers, so
// that a copy of the profile's YAML into a different directory still
// validates. Their content does not matter: nothing in these tests runs them.
func writeStubTriggers(t *testing.T, dir string) {
	t.Helper()
	triggers := filepath.Join(dir, "triggers")
	if err := os.MkdirAll(triggers, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"github-pr-merged.sh", "github-review-submitted.sh"} {
		if err := os.WriteFile(filepath.Join(triggers, name), []byte("#!/bin/sh\nexit 1\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
}

// writeStubActions writes the script that
// ../../examples/personal/profile.yaml's declared action names, in
// dir/actions, so that a copy of the profile's YAML into a different
// directory still validates. Its content does not matter: nothing in these
// tests runs it.
func writeStubActions(t *testing.T, dir string) {
	t.Helper()
	actions := filepath.Join(dir, "actions")
	if err := os.MkdirAll(actions, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(actions, "tracker-push.sh"), []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
}

// approvalProfile isolates an `approval: human` validator from the other
// features that `testdata/full.yaml` also puts on the same transition, so a
// test can check its own behavior alone.
const approvalProfile = `
profile: approval
task_types: {feature: delivery}
workflows:
  delivery:
    statuses:
      new:     {category: todo,   owner: coordinator}
      blocked: {category: frozen, owner: human}
      done:    {category: done,   final: true}
    transitions:
      - {from: new, to: blocked, restrict: [coordinator, human]}
      - {from: blocked, to: new, restrict: [coordinator, human]}
      - {from: new, to: done, restrict: [coordinator, human], validate: [approval: human]}
`

func approvalProject(t *testing.T) *Project {
	t.Helper()
	path := filepath.Join(t.TempDir(), "profile.yaml")
	if err := os.WriteFile(path, []byte(approvalProfile), 0o644); err != nil {
		t.Fatal(err)
	}
	return newProject(t, path)
}

func mustCreate(t *testing.T, p *Project, title string, blockedBy ...string) *Task {
	t.Helper()
	task, err := p.CreateTask(human, NewTask{Title: title, Type: "feature", BlockedBy: blockedBy})
	if err != nil {
		t.Fatal(err)
	}
	return task
}

func mustMove(t *testing.T, p *Project, a Actor, id, to string) {
	t.Helper()
	if _, err := p.MoveTask(a, Move{ID: id, To: to}); err != nil {
		t.Fatal(err)
	}
}

func mustAsk(t *testing.T, p *Project, a Actor, id, text string) {
	t.Helper()
	if _, err := p.AskTask(a, Ask{ID: id, Text: text}); err != nil {
		t.Fatal(err)
	}
}

// mustWait records a session.waiting event for id from a, standing in for a
// harness's Notification hook that it already classified as needing a human.
func mustWait(t *testing.T, p *Project, a Actor, id, message string) {
	t.Helper()
	if err := p.RecordHook(a, id, harness.HookWaiting, harness.HookData{SessionID: a.Session, WaitMessage: message}); err != nil {
		t.Fatal(err)
	}
}

func TestInitWritesConfigIgnoreAndFirstEvent(t *testing.T) {
	t.Parallel()
	p := personal(t)
	ignore, err := os.ReadFile(filepath.Join(p.Root, ".gitignore"))
	if err != nil {
		t.Fatal(err)
	}
	if string(ignore) != "/BOARD.log\n/BOARD.md\n" {
		t.Errorf(".gitignore = %q", ignore)
	}
	events, err := p.Log.ReadAll()
	if err != nil || len(events) != 1 || events[0].ShortType() != TypeProjectCreated {
		t.Fatalf("events = %v, %v", events, err)
	}
	if events[0].Source != "/acs/test" {
		t.Errorf("source = %q", events[0].Source)
	}
	if _, err := Init(p.Root, Config{}, noEnv); err != nil {
		t.Fatalf("a second Init must keep the project: %v", err)
	}
	if events, _ := p.Log.ReadAll(); len(events) != 1 {
		t.Errorf("a second Init added events: %d", len(events))
	}
}

func TestCreateGivesSequentialIDsInInitialStatus(t *testing.T) {
	t.Parallel()
	p := personal(t)
	a := mustCreate(t, p, "first")
	b := mustCreate(t, p, "second")
	if a.ID != "T-1" || b.ID != "T-2" {
		t.Errorf("IDs = %s, %s", a.ID, b.ID)
	}
	if a.Status != "new" || a.Workflow != "delivery" {
		t.Errorf("task = %+v", a)
	}
	if _, err := p.CreateTask(human, NewTask{Title: "x", Type: "feature", BlockedBy: []string{"T-9"}}); err == nil {
		t.Error("a blocker that does not exist must be an error")
	}
	if _, err := p.CreateTask(human, NewTask{Title: "x", Type: "epic"}); err == nil {
		t.Error("an unknown task type must be an error")
	}
}

func TestRestrict(t *testing.T) {
	t.Parallel()
	p := personal(t)
	task := mustCreate(t, p, "work")

	_, err := p.MoveTask(developer, Move{ID: task.ID, To: "in-progress"})
	if err == nil || !strings.Contains(err.Error(), "only coordinator or human") {
		t.Fatalf("developer start: err = %v", err)
	}
	mustMove(t, p, coordinator, task.ID, "in-progress")

	// A human can do a declared transition that restrict does not name, and
	// the event records the override.
	moved, err := p.MoveTask(human, Move{ID: task.ID, To: "blocked"})
	if err != nil {
		t.Fatal(err)
	}
	last := moved.Events[len(moved.Events)-1]
	var d TaskMoved
	if err := last.DecodeData(&d); err != nil || !d.Override {
		t.Errorf("the override is not recorded: %+v, %v", d, err)
	}
	if last.Actor != "human" {
		t.Errorf("actor = %q", last.Actor)
	}
}

// TestMoveTaskRecordsTheTransitionName checks the task.moved event's own
// data, not just [Describe]'s rendering of it, so a regression in the
// summary text alone would not hide a missing Transition field.
func TestMoveTaskRecordsTheTransitionName(t *testing.T) {
	t.Parallel()
	p := personal(t)
	task := mustCreate(t, p, "work")
	moved, err := p.MoveTask(coordinator, Move{ID: task.ID, To: "in-progress"})
	if err != nil {
		t.Fatal(err)
	}
	last := moved.Events[len(moved.Events)-1]
	var d TaskMoved
	if err := last.DecodeData(&d); err != nil {
		t.Fatal(err)
	}
	if d.Transition != "start" {
		t.Errorf("Transition = %q, want %q", d.Transition, "start")
	}
}

func TestUndeclaredTransitionListsTheOptions(t *testing.T) {
	t.Parallel()
	p := personal(t)
	task := mustCreate(t, p, "work")
	_, err := p.MoveTask(human, Move{ID: task.ID, To: "done"})
	if err == nil || !strings.Contains(err.Error(), "possible: in-progress, dropped") {
		t.Errorf("err = %v", err)
	}
}

func TestBlockersValidator(t *testing.T) {
	t.Parallel()
	p := personal(t)
	blocker := mustCreate(t, p, "first")
	task := mustCreate(t, p, "second", blocker.ID)

	_, err := p.MoveTask(coordinator, Move{ID: task.ID, To: "in-progress"})
	if err == nil || !strings.Contains(err.Error(), "blocker T-1 is not done") {
		t.Fatalf("err = %v", err)
	}
	mustMove(t, p, coordinator, blocker.ID, "in-progress")
	mustMove(t, p, human, blocker.ID, "dropped") // abandon: done category, with no need for review
	mustMove(t, p, coordinator, task.ID, "in-progress")
}

func TestForce(t *testing.T) {
	t.Parallel()
	p := personal(t)
	blocker := mustCreate(t, p, "first")
	task := mustCreate(t, p, "second", blocker.ID)
	if _, err := p.MoveTask(coordinator, Move{ID: task.ID, To: "in-progress", Force: true}); err == nil {
		t.Error("only a human can force")
	}
	moved, err := p.MoveTask(human, Move{ID: task.ID, To: "in-progress", Force: true})
	if err != nil {
		t.Fatal(err)
	}
	var d TaskMoved
	moved.Events[len(moved.Events)-1].DecodeData(&d)
	if !d.Forced {
		t.Error("the event does not record the force")
	}
}

func TestFeaturesNotYetBuiltAreRefused(t *testing.T) {
	t.Parallel()
	p := newProject(t, "../profile/testdata/full.yaml")
	task := mustCreate(t, p, "work")
	// The approval validator is implemented, and branch.create and
	// worktree.create are built (ACS-20): give the approval, so that the
	// refusal below is only about branch.create actually running, and
	// failing, because this project names no workdir, so it runs in the
	// project root here, which is not a git repository.
	if err := p.ApproveTask(human, task.ID, ""); err != nil {
		t.Fatal(err)
	}
	_, err := p.MoveTask(coordinator, Move{ID: task.ID, To: "in-planning"})
	if err == nil || !strings.Contains(err.Error(), `action "branch.create" failed`) {
		t.Fatalf("err = %v, want the branch.create action to fail", err)
	}
	// A human override skips restrict, but the action still runs and fails.
	if _, err := p.MoveTask(human, Move{ID: task.ID, To: "in-planning"}); err == nil {
		t.Fatal("a human without force: the action must still run and fail")
	}
	_, err = p.MoveTask(human, Move{ID: task.ID, To: "in-planning", Force: true})
	if err == nil || !strings.Contains(err.Error(), `action "branch.create" failed`) {
		t.Fatalf("err = %v, want force to run the branch.create action and fail", err)
	}
	forceStatus(t, p, task.ID, "in-planning")
	if _, err := p.MoveTask(human, Move{ID: task.ID, To: "in-development", Force: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := p.MoveTask(human, Move{ID: task.ID, To: "in-review", Force: true}); err != nil {
		t.Fatal(err)
	}
	_, err = p.MoveTask(Actor{Name: "reviewer"}, Move{ID: task.ID, To: "in-testing"})
	if err == nil || !strings.Contains(err.Error(), "leases are not implemented yet") {
		t.Errorf("err = %v, want a lease refusal", err)
	}
	// pr.create, on the next transition, is known but not built: it refuses
	// before it runs, the same way as a lease.
	if _, err := p.MoveTask(human, Move{ID: task.ID, To: "in-testing", Force: true}); err != nil {
		t.Fatal(err)
	}
	_, err = p.MoveTask(Actor{Name: "tester"}, Move{ID: task.ID, To: "human-review"})
	if !errors.Is(err, ErrNotImplemented) || !strings.Contains(err.Error(), `action "pr.create"`) {
		t.Errorf("err = %v, want ErrNotImplemented naming pr.create", err)
	}
	if _, err := p.MoveTask(human, Move{ID: task.ID, To: "human-review", Force: true}); err != nil {
		t.Errorf("a forced move must pass an action that is not built: %v", err)
	}
}

func TestApprovalValidator(t *testing.T) {
	t.Parallel()
	p := approvalProject(t)
	task := mustCreate(t, p, "work")

	_, err := p.MoveTask(coordinator, Move{ID: task.ID, To: "done"})
	if err == nil || !strings.Contains(err.Error(), "no human approval since the task entered new") {
		t.Fatalf("err = %v", err)
	}

	// An approval from an actor other than the one that the validator names
	// does not count.
	if err := p.ApproveTask(developer, task.ID, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := p.MoveTask(coordinator, Move{ID: task.ID, To: "done"}); err == nil {
		t.Error("a developer's approval must not satisfy an approval: human validator")
	}

	if err := p.ApproveTask(human, task.ID, "looks good"); err != nil {
		t.Fatal(err)
	}
	moved, err := p.MoveTask(coordinator, Move{ID: task.ID, To: "done"})
	if err != nil {
		t.Fatal(err)
	}
	if moved.Status != "done" {
		t.Errorf("status = %s", moved.Status)
	}
}

func TestApprovalMustBeGivenSinceTheCurrentStatusStarted(t *testing.T) {
	t.Parallel()
	p := approvalProject(t)
	task := mustCreate(t, p, "work")
	if err := p.ApproveTask(human, task.ID, ""); err != nil {
		t.Fatal(err)
	}
	mustMove(t, p, coordinator, task.ID, "blocked")
	mustMove(t, p, coordinator, task.ID, "new")

	// The approval predates the task's return to "new", so it does not count.
	if _, err := p.MoveTask(coordinator, Move{ID: task.ID, To: "done"}); err == nil {
		t.Error("a stale approval from before the current status started must not count")
	}
	if err := p.ApproveTask(human, task.ID, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := p.MoveTask(coordinator, Move{ID: task.ID, To: "done"}); err != nil {
		t.Fatal(err)
	}
}

func TestNoteFromADifferentActorMakesAnApprovalStale(t *testing.T) {
	t.Parallel()
	p := approvalProject(t)
	task := mustCreate(t, p, "work")
	architect := Actor{Name: "architect"}

	if err := p.ApproveTask(human, task.ID, ""); err != nil {
		t.Fatal(err)
	}
	if err := p.NoteTask(architect, task.ID, "spec: changed the goal"); err != nil {
		t.Fatal(err)
	}

	_, err := p.MoveTask(coordinator, Move{ID: task.ID, To: "done"})
	if err == nil {
		t.Fatal("a later note from a different actor must make the approval stale")
	}
	for _, want := range []string{"the approval from human", "is stale", "architect noted on " + task.ID, "approve again"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("err = %v, want it to contain %q", err, want)
		}
	}

	// A new approval clears the staleness.
	if err := p.ApproveTask(human, task.ID, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := p.MoveTask(coordinator, Move{ID: task.ID, To: "done"}); err != nil {
		t.Fatal(err)
	}
}

func TestNoteFromTheApproverDoesNotMakeItsApprovalStale(t *testing.T) {
	t.Parallel()
	p := approvalProject(t)
	task := mustCreate(t, p, "work")

	if err := p.ApproveTask(human, task.ID, ""); err != nil {
		t.Fatal(err)
	}
	if err := p.NoteTask(human, task.ID, "still working on it"); err != nil {
		t.Fatal(err)
	}
	if _, err := p.MoveTask(coordinator, Move{ID: task.ID, To: "done"}); err != nil {
		t.Fatal(err)
	}
}

func TestNoteOnADifferentTaskDoesNotMakeAnApprovalStale(t *testing.T) {
	t.Parallel()
	p := approvalProject(t)
	task := mustCreate(t, p, "work")
	other := mustCreate(t, p, "other work")
	architect := Actor{Name: "architect"}

	if err := p.ApproveTask(human, task.ID, ""); err != nil {
		t.Fatal(err)
	}
	if err := p.NoteTask(architect, other.ID, "unrelated"); err != nil {
		t.Fatal(err)
	}
	if _, err := p.MoveTask(coordinator, Move{ID: task.ID, To: "done"}); err != nil {
		t.Fatal(err)
	}
}

func TestOptionsNameAStaleApprovalAmongTheBlockedReasons(t *testing.T) {
	t.Parallel()
	p := approvalProject(t)
	task := mustCreate(t, p, "work")
	architect := Actor{Name: "architect"}

	if err := p.ApproveTask(human, task.ID, ""); err != nil {
		t.Fatal(err)
	}
	if err := p.NoteTask(architect, task.ID, "spec: changed the goal"); err != nil {
		t.Fatal(err)
	}
	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}

	var found bool
	for _, o := range p.Options(s, s.Tasks[task.ID], coordinator) {
		if o.Transition.To != "done" {
			continue
		}
		for _, b := range o.Blocked {
			if strings.Contains(b, "is stale") {
				found = true
			}
		}
	}
	if !found {
		t.Error("acs show must list the stale approval among the reasons the move to done is blocked")
	}
}

func TestApproveTaskRefusesAnUnknownTask(t *testing.T) {
	t.Parallel()
	p := approvalProject(t)
	if err := p.ApproveTask(human, "T-9", ""); err == nil {
		t.Error("approving a task that does not exist must be an error")
	}
}

func TestDescribeShowsAnApproval(t *testing.T) {
	t.Parallel()
	e, _ := eventlog.New(TypeApprovalGiven, "T-1", ApprovalGiven{Note: "looks good"})
	e.Actor = "human"
	if d := Describe(e); !strings.Contains(d, "approved **T-1**: looks good") {
		t.Errorf("Describe = %q", d)
	}
}

func TestOptions(t *testing.T) {
	t.Parallel()
	p := personal(t)
	task := mustCreate(t, p, "work")
	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	opts := p.Options(s, s.Tasks[task.ID], developer)
	if len(opts) != 2 {
		t.Fatalf("options = %+v", opts)
	}
	for _, o := range opts {
		if len(o.Blocked) == 0 {
			t.Errorf("the developer must not be able to move %s to %s", task.ID, o.Transition.To)
		}
	}
	for _, o := range p.Options(s, s.Tasks[task.ID], coordinator) {
		if o.Transition.To == "in-progress" && len(o.Blocked) > 0 {
			t.Errorf("the coordinator must be able to start the task: %v", o.Blocked)
		}
	}
}

func TestAskDecisionAndAnswerReturnToHistory(t *testing.T) {
	t.Parallel()
	p := personal(t)
	b := &fakeBackend{name: "fake", startRef: "workspace:1"}
	p.spawnBackend = b
	task := mustCreate(t, p, "work")
	mustMove(t, p, coordinator, task.ID, "in-progress")

	if _, err := p.AskTask(coordinator, Ask{ID: task.ID, Text: "which approach?"}); err == nil {
		t.Fatal("only the owner of in-progress, the developer, must be able to ask")
	}
	asked, err := p.AskTask(developer, Ask{ID: task.ID, Text: "which approach?"})
	if err != nil {
		t.Fatal(err)
	}
	if asked.Status != "awaiting-decision" || asked.ReturnTo != "in-progress" || asked.LastNote != "which approach?" {
		t.Fatalf("asked task = %+v", asked)
	}

	if _, err := p.AnswerTask(developer, Answer{ID: task.ID, Text: "approach B"}); err == nil {
		t.Fatal("only the coordinator, or a human, must be able to answer")
	}
	answered, err := p.AnswerTask(coordinator, Answer{ID: task.ID, Text: "approach B"})
	if err != nil {
		t.Fatal(err)
	}
	if answered.Status != "in-progress" || answered.ReturnTo != "" || answered.LastNote != "approach B" {
		t.Fatalf("answered task = %+v", answered)
	}

	// ACS-140: the answer runs in-progress's own agent.spawn, exactly as a
	// transition into it would, before the final task.answered.
	events := answered.Events
	if len(events) < 2 || events[len(events)-1].ShortType() != TypeTaskAnswered {
		t.Fatalf("last event = %+v, want task.answered", events[len(events)-1])
	}
	var d ActionRan
	if err := events[len(events)-2].DecodeData(&d); err != nil || d.Action != "agent.spawn" || !d.Pass || d.Spawned != "started" {
		t.Errorf("second-to-last event = %+v (%+v), want a passing, started agent.spawn", events[len(events)-2], d)
	}
}

func TestAskAndAnswerErrorsNameTheTargetStatus(t *testing.T) {
	t.Parallel()
	p := personal(t)
	task := mustCreate(t, p, "work")
	mustMove(t, p, coordinator, task.ID, "in-progress")

	if _, err := p.AskTask(coordinator, Ask{ID: task.ID, Text: "why?"}); err == nil ||
		!strings.Contains(err.Error(), "move a task to awaiting-decision") {
		t.Errorf("ask err = %v, want it to name awaiting-decision", err)
	}

	mustAsk(t, p, developer, task.ID, "why?")
	if _, err := p.AnswerTask(developer, Answer{ID: task.ID, Text: "because"}); err == nil ||
		!strings.Contains(err.Error(), "move a task to in-progress") {
		t.Errorf("answer err = %v, want it to name in-progress", err)
	}
}

func TestAskAndAnswerRecordOverrideForAHuman(t *testing.T) {
	t.Parallel()
	p := personal(t)
	p.spawnBackend = &fakeBackend{name: "fake", startRef: "workspace:1"}
	task := mustCreate(t, p, "work")
	mustMove(t, p, coordinator, task.ID, "in-progress")

	asked, err := p.AskTask(human, Ask{ID: task.ID, Text: "why?"})
	if err != nil {
		t.Fatal(err)
	}
	var askedData TaskAsked
	if err := asked.Events[len(asked.Events)-1].DecodeData(&askedData); err != nil || !askedData.Override {
		t.Errorf("ask override not recorded: %+v, %v", askedData, err)
	}

	answered, err := p.AnswerTask(human, Answer{ID: task.ID, Text: "because"})
	if err != nil {
		t.Fatal(err)
	}
	var answeredData TaskAnswered
	if err := answered.Events[len(answered.Events)-1].DecodeData(&answeredData); err != nil || !answeredData.Override {
		t.Errorf("answer override not recorded: %+v, %v", answeredData, err)
	}
}

func TestAskOnlyFromAnActiveStatus(t *testing.T) {
	t.Parallel()
	p := personal(t)
	task := mustCreate(t, p, "work")
	if _, err := p.AskTask(coordinator, Ask{ID: task.ID, Text: "why?"}); err == nil || !strings.Contains(err.Error(), "not active") {
		t.Errorf("err = %v, want a refusal because new is not active", err)
	}
}

func TestAskDecisionRequiresAQuestion(t *testing.T) {
	t.Parallel()
	p := personal(t)
	task := mustCreate(t, p, "work")
	mustMove(t, p, coordinator, task.ID, "in-progress")
	if _, err := p.AskTask(developer, Ask{ID: task.ID}); err == nil || !strings.Contains(err.Error(), "needs a question") {
		t.Errorf("err = %v, want a refusal for an empty question", err)
	}
}

func TestAnswerRefusesATaskThatIsNotWaiting(t *testing.T) {
	t.Parallel()
	p := personal(t)
	task := mustCreate(t, p, "work")
	mustMove(t, p, coordinator, task.ID, "in-progress")
	if _, err := p.AnswerTask(coordinator, Answer{ID: task.ID, Text: "..."}); err == nil || !strings.Contains(err.Error(), "not waiting for an answer") {
		t.Errorf("err = %v", err)
	}
}

func TestAskBlockedByTaskAutoReturnsWhenTheBlockerIsDone(t *testing.T) {
	t.Parallel()
	p := personal(t)
	b := &fakeBackend{name: "fake", startRef: "workspace:1"}
	p.spawnBackend = b
	blocker := mustCreate(t, p, "blocker")
	task := mustCreate(t, p, "work")
	mustMove(t, p, coordinator, task.ID, "in-progress")

	asked, err := p.AskTask(developer, Ask{ID: task.ID, BlockedBy: blocker.ID})
	if err != nil {
		t.Fatal(err)
	}
	if asked.Status != "awaiting-task" || asked.WaitingOn != blocker.ID {
		t.Fatalf("asked task = %+v", asked)
	}

	mustMove(t, p, coordinator, blocker.ID, "in-progress")
	if _, err := p.MoveTask(human, Move{ID: blocker.ID, To: "dropped"}); err != nil {
		t.Fatal(err)
	}

	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	returned := s.Tasks[task.ID]
	if returned.Status != "in-progress" || returned.WaitingOn != "" || returned.ReturnTo != "" {
		t.Fatalf("returned task = %+v", returned)
	}
	last := returned.Events[len(returned.Events)-1]
	var d TaskAnswered
	if err := last.DecodeData(&d); err != nil || !d.Auto {
		t.Errorf("the automatic return is not recorded: %+v, %v", d, err)
	}
	if last.Actor != profile.ActorSystem {
		t.Errorf("actor = %q, want %q", last.Actor, profile.ActorSystem)
	}

	// ACS-140: the automatic return runs in-progress's own agent.spawn,
	// exactly as a transition into it would, right before task.answered.
	if !b.startCalled {
		t.Error("the automatic return did not run agent.spawn")
	}
	var action ActionRan
	prev := returned.Events[len(returned.Events)-2]
	if err := prev.DecodeData(&action); err != nil || action.Action != "agent.spawn" || !action.Pass || action.Spawned != "started" {
		t.Errorf("second-to-last event = %+v (%+v), want a passing, started agent.spawn", prev, action)
	}
	if prev.Actor != profile.ActorSystem {
		t.Errorf("agent.spawn actor = %q, want %q", prev.Actor, profile.ActorSystem)
	}
}

func TestAskBlockedByRefusesSelfMissingAndDoneTasks(t *testing.T) {
	t.Parallel()
	p := personal(t)
	task := mustCreate(t, p, "work")
	mustMove(t, p, coordinator, task.ID, "in-progress")

	if _, err := p.AskTask(developer, Ask{ID: task.ID, BlockedBy: task.ID}); err == nil || !strings.Contains(err.Error(), "cannot block on itself") {
		t.Errorf("self-block: err = %v", err)
	}
	if _, err := p.AskTask(developer, Ask{ID: task.ID, BlockedBy: "T-99"}); err == nil {
		t.Error("blocked by: a missing task must be an error")
	}

	done := mustCreate(t, p, "already done")
	mustMove(t, p, coordinator, done.ID, "in-progress")
	mustMove(t, p, human, done.ID, "dropped")
	if _, err := p.AskTask(developer, Ask{ID: task.ID, BlockedBy: done.ID}); err == nil || !strings.Contains(err.Error(), "already done") {
		t.Errorf("blocked by a done task: err = %v", err)
	}
}

func TestOptionsIncludeAskAndAnswer(t *testing.T) {
	t.Parallel()
	p := personal(t)
	task := mustCreate(t, p, "work")
	mustMove(t, p, coordinator, task.ID, "in-progress")
	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	var verbs []string
	for _, o := range p.Options(s, s.Tasks[task.ID], developer) {
		verbs = append(verbs, o.Verb)
	}
	if !slices.Contains(verbs, "ask") || !slices.Contains(verbs, "ask --blocked-by") {
		t.Fatalf("verbs = %v, want ask and ask --blocked-by", verbs)
	}

	asked, err := p.AskTask(developer, Ask{ID: task.ID, Text: "why?"})
	if err != nil {
		t.Fatal(err)
	}
	s2, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	var answerOpt *Option
	for _, o := range p.Options(s2, s2.Tasks[asked.ID], coordinator) {
		if o.Verb == "answer" {
			answerOpt = &o
		}
	}
	if answerOpt == nil {
		t.Fatal("options after ask must include answer")
	}
	if len(answerOpt.Blocked) > 0 {
		t.Errorf("the coordinator must be able to answer: %v", answerOpt.Blocked)
	}
}

func TestAssumeThenAckRemovesTheOpenAssumption(t *testing.T) {
	t.Parallel()
	p := personal(t)
	task := mustCreate(t, p, "work")

	if err := p.AssumeTask(developer, task.ID, "the timeout is fixed at 10 minutes, because the task names none"); err != nil {
		t.Fatal(err)
	}
	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	got := s.Tasks[task.ID]
	if len(got.OpenAssumptions()) != 1 {
		t.Fatalf("open assumptions = %+v, want one", got.OpenAssumptions())
	}
	oa := got.OpenAssumptions()[0]
	if oa.Actor != "developer" || oa.Text != "the timeout is fixed at 10 minutes, because the task names none" {
		t.Fatalf("assumption = %+v", oa)
	}
	if out := p.RenderState(s); !strings.Contains(out, fmt.Sprintf("assumed by developer — `acs ack %s %d`", task.ID, oa.Seq)) {
		t.Errorf("the board must list the open assumption:\n%s", out)
	}

	if err := p.AckTask(human, task.ID, []int{oa.Seq}); err != nil {
		t.Fatal(err)
	}
	s, err = p.State()
	if err != nil {
		t.Fatal(err)
	}
	got = s.Tasks[task.ID]
	if len(got.OpenAssumptions()) != 0 {
		t.Fatalf("open assumptions after ack = %+v, want none", got.OpenAssumptions())
	}
	if out := p.RenderState(s); strings.Contains(out, "### Assumptions") {
		t.Errorf("an acknowledged assumption must not stay on the board:\n%s", out)
	}
}

func TestAckWithNoSequenceTakesEveryOpenAssumption(t *testing.T) {
	t.Parallel()
	p := personal(t)
	task := mustCreate(t, p, "work")
	if err := p.AssumeTask(developer, task.ID, "assuming A"); err != nil {
		t.Fatal(err)
	}
	if err := p.AssumeTask(developer, task.ID, "assuming B"); err != nil {
		t.Fatal(err)
	}
	if err := p.AckTask(human, task.ID, nil); err != nil {
		t.Fatal(err)
	}
	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	if open := s.Tasks[task.ID].OpenAssumptions(); len(open) != 0 {
		t.Errorf("open assumptions = %+v, want none after ack with no sequence", open)
	}
}

func TestAckRefusesAnAgent(t *testing.T) {
	t.Parallel()
	p := personal(t)
	task := mustCreate(t, p, "work")
	if err := p.AssumeTask(developer, task.ID, "assuming A"); err != nil {
		t.Fatal(err)
	}
	if err := p.AckTask(coordinator, task.ID, nil); err == nil {
		t.Error("only a human can acknowledge an assumption")
	}
	if err := p.AckTask(developer, task.ID, nil); err == nil {
		t.Error("only a human can acknowledge an assumption")
	}
}

func TestAckRefusesAnUnknownSequence(t *testing.T) {
	t.Parallel()
	p := personal(t)
	task := mustCreate(t, p, "work")
	if err := p.AssumeTask(developer, task.ID, "assuming A"); err != nil {
		t.Fatal(err)
	}
	if err := p.AckTask(human, task.ID, []int{999}); err == nil {
		t.Error("acknowledging a sequence that is not an open assumption must be an error")
	}
	if err := p.AckTask(human, task.ID, nil); err != nil {
		t.Fatal(err)
	}
	if err := p.AckTask(human, task.ID, nil); err == nil {
		t.Error("acknowledging a task with no open assumption must be an error")
	}
}

// TestAssumeIsNotAContentEventForStaleApprovals shows that an assumption,
// unlike a note, does not cancel an approval given earlier in the same
// status: it is a record for the human to review later, not a change to
// what the task says.
func TestAssumeIsNotAContentEventForStaleApprovals(t *testing.T) {
	t.Parallel()
	p := approvalProject(t)
	task := mustCreate(t, p, "work")
	architect := Actor{Name: "architect"}

	if err := p.ApproveTask(human, task.ID, ""); err != nil {
		t.Fatal(err)
	}
	if err := p.AssumeTask(architect, task.ID, "assuming X, because Y"); err != nil {
		t.Fatal(err)
	}
	if _, err := p.MoveTask(coordinator, Move{ID: task.ID, To: "done"}); err != nil {
		t.Fatalf("an assumption must not make the approval stale: %v", err)
	}
}

func TestAssumeAndAckRefuseAnUnknownTask(t *testing.T) {
	t.Parallel()
	p := personal(t)
	if err := p.AssumeTask(developer, "T-9", "assuming X"); err == nil {
		t.Error("assuming on a task that does not exist must be an error")
	}
	if err := p.AckTask(human, "T-9", nil); err == nil {
		t.Error("acking a task that does not exist must be an error")
	}
}

func TestOpenAssumptionsOfADoneTaskStayOnTheBoard(t *testing.T) {
	t.Parallel()
	p := personal(t)
	task := mustCreate(t, p, "work")
	mustMove(t, p, coordinator, task.ID, "in-progress")
	if _, err := p.MoveTask(human, Move{ID: task.ID, To: "dropped"}); err != nil {
		t.Fatal(err)
	}
	if err := p.AssumeTask(developer, task.ID, "rollout: the binary needs no profile change"); err != nil {
		t.Fatal(err)
	}
	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	if out := p.RenderState(s); !strings.Contains(out, "### Assumptions") || !strings.Contains(out, "rollout: the binary needs no profile change") {
		t.Errorf("an open assumption of a done task must stay on the board until acked:\n%s", out)
	}
}

func TestDescribeShowsAnAssumptionAndAnAck(t *testing.T) {
	t.Parallel()
	e, _ := eventlog.New(TypeTaskAssumed, "T-1", TaskAssumed{Text: "assuming X, because Y"})
	e.Actor = "developer"
	if d := Describe(e); !strings.Contains(d, "assumed on **T-1**: assuming X, because Y") {
		t.Errorf("Describe = %q", d)
	}

	ack, _ := eventlog.New(TypeTaskAssumptionAcked, "T-1", TaskAssumptionAcked{Sequences: []int{3, 4}})
	ack.Actor = "human"
	if d := Describe(ack); !strings.Contains(d, "acked the assumptions on **T-1**: #3, #4") {
		t.Errorf("Describe = %q", d)
	}
}

func TestDetectActor(t *testing.T) {
	t.Parallel()
	p := personal(t)
	env := func(kv map[string]string) func(string) string {
		return func(k string) string { return kv[k] }
	}
	cases := []struct {
		name    string
		env     map[string]string
		want    string
		wantErr string
	}{
		{"human outside Claude Code", map[string]string{}, "human", ""},
		{"agent without a type", map[string]string{"CLAUDECODE": "1"}, "", "ACS_AGENT is not set"},
		{"agent with a type", map[string]string{"CLAUDECODE": "1", "ACS_AGENT": "developer"}, "developer", ""},
		{"unknown type", map[string]string{"ACS_AGENT": "tester"}, "", "not known"},
		{"system is reserved", map[string]string{"ACS_AGENT": "system"}, "", "only the engine"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			a, err := DetectActor(p.Profile, env(c.env))
			if c.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), c.wantErr) {
					t.Errorf("err = %v, want %q", err, c.wantErr)
				}
				return
			}
			if err != nil || a.Name != c.want {
				t.Errorf("actor = %v, %v; want %s", a, err, c.want)
			}
		})
	}
}

// TestDetectActorOrRecord covers [DetectActorOrRecord]'s own fallback: a
// harness session with no ACS_AGENT acts as a [SessionRecord]'s own agent
// when one exists for its session ID, and defers to [DetectActor] entirely
// otherwise — with no ACS_AGENT and no record, with ACS_AGENT set, and with
// no harness session at all.
func TestDetectActorOrRecord(t *testing.T) {
	t.Parallel()
	p := personal(t)
	if err := p.writeSessionRecord(Actor{Name: "developer", Session: "s-hand"}, ""); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name        string
		env         map[string]string
		wantName    string
		wantFromRec bool
		wantErr     string
	}{
		{"a record for the harness session", map[string]string{"CLAUDECODE": "1", "CLAUDE_CODE_SESSION_ID": "s-hand"}, "developer", true, ""},
		{"no record for this session", map[string]string{"CLAUDECODE": "1", "CLAUDE_CODE_SESSION_ID": "s-other"}, "", false, "ACS_AGENT is not set"},
		{"ACS_AGENT set wins over any record", map[string]string{"CLAUDECODE": "1", "CLAUDE_CODE_SESSION_ID": "s-hand", "ACS_AGENT": "coordinator"}, "coordinator", false, ""},
		{"no harness session at all", map[string]string{}, "human", false, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			a, fromRecord, err := DetectActorOrRecord(p, hookEnv(c.env))
			if c.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), c.wantErr) {
					t.Errorf("err = %v, want %q", err, c.wantErr)
				}
				return
			}
			if err != nil || a.Name != c.wantName || fromRecord != c.wantFromRec {
				t.Errorf("actor = %v, fromRecord %v, err %v; want %s, %v", a, fromRecord, err, c.wantName, c.wantFromRec)
			}
		})
	}
}

func TestRenderIsDeterministicAndGroupsByCategory(t *testing.T) {
	t.Parallel()
	p := personal(t)
	fixed := time.Date(2026, 9, 18, 12, 0, 0, 0, time.UTC)
	p.Log.Now = func() time.Time { return fixed }
	a := mustCreate(t, p, "pipe | in title")
	mustCreate(t, p, "waits", a.ID)
	mustMove(t, p, coordinator, a.ID, "in-progress")
	mustMove(t, p, developer, a.ID, "review")
	if err := p.NoteTask(developer, a.ID, "ready for a look"); err != nil {
		t.Fatal(err)
	}
	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	out := p.RenderState(s)
	if out != p.RenderState(s) {
		t.Error("two renders of one state differ")
	}
	for _, want := range []string{
		"# ACS board: test",
		// Both transitions from review fire on a trigger; a poll of that
		// trigger moves the task, not a command here, so the block names none.
		"## Needs you\n\nCommands run in `" + p.Root + "`, or with `ACS_BOARD=" + p.Root + "`.\n\n" +
			"### T-1 pipe \\| in title\n`review` since 2026-09-18 12:00Z\n\n> ready for a look\n\n",
		"## Active (1)",
		"## To do (1)",
		"| T-2 | none | waits | new |  | coordinator | 2026-09-18 12:00Z | T-1 |  |",
		"| T-1 | pipe \\| in title | review |  | human | 2026-09-18 12:00Z |  | ready for a look |",
		"moved **T-1** in-progress → review (hand-over)",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("the board has no %q:\n%s", want, out)
		}
	}
	if err := p.Render(); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(p.BoardPath()); string(data) != out {
		t.Error("BOARD.md differs from RenderState")
	}
}

func TestRenderMarksATaskWaitingForInputInTheActiveTable(t *testing.T) {
	t.Parallel()
	p := personal(t)
	fixed := time.Date(2026, 9, 18, 12, 0, 0, 0, time.UTC)
	p.Log.Now = func() time.Time { return fixed }
	task := mustCreate(t, p, "work")
	mustMove(t, p, coordinator, task.ID, "in-progress")
	mustWait(t, p, developer, task.ID, "Claude needs your permission to use Bash")

	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	out := p.RenderState(s)
	if !strings.Contains(out, "waits for input in its window, since 2026-09-18 12:00Z") {
		t.Errorf("the board has no waiting mark for %s:\n%s", task.ID, out)
	}
}

func TestRenderDoesNotMarkADoneTaskWaitingForInput(t *testing.T) {
	t.Parallel()
	p := personal(t)
	task := mustCreate(t, p, "work")
	mustMove(t, p, coordinator, task.ID, "in-progress")
	mustWait(t, p, developer, task.ID, "Claude needs your permission to use Bash")
	mustMove(t, p, human, task.ID, "dropped")

	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	out := p.RenderState(s)
	if strings.Contains(out, "waits for input in its window") {
		t.Errorf("a done task must not show a waiting mark:\n%s", out)
	}
}

func TestFoldRejectsAnInconsistentMove(t *testing.T) {
	t.Parallel()
	created, _ := eventlog.New(TypeTaskCreated, "T-1", TaskCreated{ID: "T-1", Title: "x", Workflow: "delivery", Status: "new"})
	moved, _ := eventlog.New(TypeTaskMoved, "T-1", TaskMoved{From: "review", To: "done"})
	if _, err := Fold([]eventlog.Event{created, moved}); err == nil {
		t.Error("a move from the wrong status must be an error")
	}
}

// TestFoldReadsATaskMovedEventFromBeforeTransitionsHadNames folds a
// task.moved event with the exact JSON shape an acs before this feature
// wrote: no "transition" field at all, not even an empty one. A BOARD.log
// from an earlier version must continue to fold.
func TestFoldReadsATaskMovedEventFromBeforeTransitionsHadNames(t *testing.T) {
	t.Parallel()
	created, _ := eventlog.New(TypeTaskCreated, "T-1", TaskCreated{ID: "T-1", Title: "x", Workflow: "delivery", Status: "new"})
	moved := eventlog.Event{Type: eventlog.TypePrefix + TypeTaskMoved, Subject: "T-1",
		Data: json.RawMessage(`{"from":"new","to":"in-progress"}`)}
	s, err := Fold([]eventlog.Event{created, moved})
	if err != nil {
		t.Fatal(err)
	}
	if got := s.Tasks["T-1"].Status; got != "in-progress" {
		t.Errorf("Status = %q, want in-progress", got)
	}
	if summary := Describe(moved); strings.Contains(summary, "()") {
		t.Errorf("Describe = %q, must not print an empty (transition)", summary)
	}
}

// gitEnv is a no-op kept at each call site: TestMain isolates git from the
// user's configuration for the whole process, so a test that calls it can
// run in parallel.
func gitEnv(t *testing.T) {
	t.Helper()
}

func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// gitProject makes a git repository with a bare remote, and a project in a
// subdirectory of the repository.
func gitProject(t *testing.T) (p *Project, remote string) {
	t.Helper()
	gitEnv(t)
	base := t.TempDir()
	remote = filepath.Join(base, "remote.git")
	repo := filepath.Join(base, "repo")
	git(t, base, "init", "-q", "--bare", "-b", "main", remote)
	git(t, base, "init", "-q", "-b", "main", repo)
	git(t, repo, "remote", "add", "origin", remote)
	root := filepath.Join(repo, "proj")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	abs, _ := filepath.Abs("../../examples/personal/profile.yaml")
	p, err := Init(root, Config{Name: "proj", Prefix: "P", Profile: abs, Fixture: true}, noEnv)
	if err != nil {
		t.Fatal(err)
	}
	git(t, repo, "add", "proj")
	git(t, repo, "commit", "-q", "-m", "init")
	git(t, repo, "push", "-q", "origin", "main")
	return p, remote
}

func TestCheckpointChainsAndPushes(t *testing.T) {
	t.Parallel()
	p, remote := gitProject(t)
	ctx := context.Background()

	first, err := p.Checkpoint(ctx, true)
	if err != nil || !first.Pushed || first.Events != 1 {
		t.Fatalf("first checkpoint = %+v, %v", first, err)
	}
	again, err := p.Checkpoint(ctx, false)
	if err != nil || !again.Unchanged || again.Commit != first.Commit {
		t.Fatalf("an unchanged log must not make a commit: %+v, %v", again, err)
	}
	mustCreate(t, p, "work")
	second, err := p.Checkpoint(ctx, true)
	if err != nil || second.Unchanged {
		t.Fatalf("second checkpoint = %+v, %v", second, err)
	}
	if parent := git(t, p.Root, "rev-parse", second.Commit+"^"); parent != first.Commit {
		t.Errorf("the parent of the second checkpoint is %s, want %s", parent, first.Commit)
	}
	if got := git(t, remote, "rev-parse", p.CheckpointRef()); got != second.Commit {
		t.Errorf("the remote ref is %s, want %s", got, second.Commit)
	}
	if status := git(t, p.Root, "status", "--porcelain"); status != "" {
		t.Errorf("the working tree is not clean:\n%s", status)
	}
	if log := git(t, p.Root, "log", "--oneline", "main"); strings.Contains(log, "checkpoint") {
		t.Errorf("a checkpoint reached the branch:\n%s", log)
	}
}

func TestRestoreOnADifferentClone(t *testing.T) {
	t.Parallel()
	p, remote := gitProject(t)
	ctx := context.Background()
	mustCreate(t, p, "work")
	if _, err := p.Checkpoint(ctx, true); err != nil {
		t.Fatal(err)
	}

	clone := filepath.Join(t.TempDir(), "clone")
	git(t, filepath.Dir(clone), "clone", "-q", remote, clone)
	q, err := Load(filepath.Join(clone, "proj"))
	if err != nil {
		t.Fatal(err)
	}
	res, err := q.Restore(ctx)
	if err != nil || res.LocalAhead || res.Events != 2 {
		t.Fatalf("restore = %+v, %v", res, err)
	}
	s, err := q.State()
	if err != nil || len(s.Order) != 1 {
		t.Fatalf("restored state = %+v, %v", s, err)
	}

	// The restored project goes on, and a new restore sees that it is ahead.
	if _, err := q.CreateTask(human, NewTask{Title: "more", Type: "feature"}); err != nil {
		t.Fatal(err)
	}
	res, err = q.Restore(ctx)
	if err != nil || !res.LocalAhead {
		t.Errorf("restore on an ahead log = %+v, %v", res, err)
	}

	// Two histories that differ in a shared event must not merge.
	if _, err := p.CreateTask(human, NewTask{Title: "other", Type: "feature"}); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Checkpoint(ctx, true); err != nil {
		t.Fatal(err)
	}
	if _, err := q.Restore(ctx); err == nil {
		t.Error("restore of a different history must be an error")
	}
}

func TestInitRecordsTheActor(t *testing.T) {
	t.Parallel()
	abs, _ := filepath.Abs("../../examples/personal/profile.yaml")
	cfg := Config{Name: "test", Prefix: "T", Profile: abs, Checkpoint: CheckpointOff, Fixture: true}
	agent := func(k string) string {
		return map[string]string{"CLAUDECODE": "1", "ACS_AGENT": "coordinator", "CLAUDE_CODE_SESSION_ID": "s-1"}[k]
	}
	p, err := Init(t.TempDir(), cfg, agent)
	if err != nil {
		t.Fatal(err)
	}
	events, _ := p.Log.ReadAll()
	if events[0].Actor != "coordinator" || events[0].ActorSession != "s-1" {
		t.Errorf("project.created actor = %q, session %q", events[0].Actor, events[0].ActorSession)
	}
	unnamed := func(k string) string { return map[string]string{"CLAUDECODE": "1"}[k] }
	dir := t.TempDir()
	if _, err := Init(dir, cfg, unnamed); err == nil {
		t.Error("an agent without ACS_AGENT must not start a project")
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 0 {
		t.Errorf("a refused Init left files: %v", entries)
	}
}

func TestCheckpointRefusesAShorterOrDifferentLog(t *testing.T) {
	t.Parallel()
	p, _ := gitProject(t)
	ctx := context.Background()
	mustCreate(t, p, "one")
	mustCreate(t, p, "two")
	if _, err := p.Checkpoint(ctx, false); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(p.Log.Path())
	lines := strings.SplitAfter(string(data), "\n")
	if err := os.WriteFile(p.Log.Path(), []byte(strings.Join(lines[:2], "")), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Checkpoint(ctx, false); !errors.Is(err, ErrNotExtension) {
		t.Errorf("a shorter log: err = %v, want ErrNotExtension", err)
	}
}

func TestSecondRootWithoutALogCannotReplaceTheBoard(t *testing.T) {
	t.Parallel()
	p, _ := gitProject(t)
	ctx := context.Background()
	mustCreate(t, p, "work")
	if _, err := p.Checkpoint(ctx, true); err != nil {
		t.Fatal(err)
	}
	// A git worktree has its own copy of acs.yaml, but no BOARD.log.
	wt := filepath.Join(t.TempDir(), "wt")
	git(t, filepath.Dir(p.Root), "worktree", "add", "-q", "--detach", wt)
	q, err := Load(filepath.Join(wt, "proj"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := q.CreateTask(coordinator, NewTask{Title: "stray", Type: "feature"}); !errors.Is(err, eventlog.ErrNoLog) {
		t.Errorf("create in a root without a log: err = %v, want ErrNoLog", err)
	}
	if q.Log.Exists() {
		t.Error("create made a log in the worktree")
	}
	if _, err := q.Checkpoint(ctx, false); err == nil {
		t.Error("a checkpoint from a root without a log must fail")
	}
}

func TestRestoreKeepsCheckpointsThatWereNotPushed(t *testing.T) {
	t.Parallel()
	p, _ := gitProject(t)
	ctx := context.Background()
	mustCreate(t, p, "pushed")
	if _, err := p.Checkpoint(ctx, true); err != nil {
		t.Fatal(err)
	}
	mustCreate(t, p, "local only")
	local, err := p.Checkpoint(ctx, false)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(p.Log.Path()); err != nil {
		t.Fatal(err)
	}
	res, err := p.Restore(ctx)
	if err != nil || !res.FromLocal || res.Events != 3 {
		t.Fatalf("restore = %+v, %v; want the 3 events of the local ref", res, err)
	}
	if got := git(t, p.Root, "rev-parse", p.CheckpointRef()); got != local.Commit {
		t.Errorf("restore moved the local ref to %s, want %s", got, local.Commit)
	}
}

func TestRestoreRefusesRefsWithDifferentHistories(t *testing.T) {
	t.Parallel()
	p, remote := gitProject(t)
	ctx := context.Background()
	if _, err := p.Checkpoint(ctx, true); err != nil {
		t.Fatal(err)
	}
	clone := filepath.Join(t.TempDir(), "clone")
	git(t, filepath.Dir(clone), "clone", "-q", remote, clone)
	q, _ := Load(filepath.Join(clone, "proj"))
	if _, err := q.Restore(ctx); err != nil {
		t.Fatal(err)
	}
	mustCreate(t, q, "on the clone")
	if _, err := q.Checkpoint(ctx, true); err != nil {
		t.Fatal(err)
	}
	mustCreate(t, p, "on the first machine")
	if _, err := p.Checkpoint(ctx, false); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Restore(ctx); err == nil || !strings.Contains(err.Error(), "different histories") {
		t.Errorf("err = %v, want a refusal of different histories", err)
	}
}

func TestAProfileEditThatRemovesAWorkflowIsAnErrorNotAPanic(t *testing.T) {
	t.Parallel()
	src, err := os.ReadFile("../../examples/personal/profile.yaml")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "profile.yaml")
	os.WriteFile(path, src, 0o644)
	writeStubTriggers(t, dir)
	writeStubActions(t, dir)
	p := newProject(t, path)
	mustCreate(t, p, "work")
	edited := strings.Replace(string(src), "  delivery:\n    statuses:", "  flow:\n    statuses:", 1)
	edited = strings.ReplaceAll(edited, ": delivery", ": flow")
	os.WriteFile(path, []byte(edited), 0o644)
	q, err := Load(p.Root)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := q.State(); err == nil || !strings.Contains(err.Error(), `task T-1 uses workflow "delivery"`) {
		t.Errorf("err = %v", err)
	}
	if err := q.Render(); err == nil {
		t.Error("render must fail, not panic")
	}
}

func TestNextIDSkipsCustomIDs(t *testing.T) {
	t.Parallel()
	p := personal(t)
	mustCreate(t, p, "first")
	if _, err := p.CreateTask(human, NewTask{ID: "T-3", Title: "custom", Type: "feature"}); err != nil {
		t.Fatal(err)
	}
	next, err := p.CreateTask(human, NewTask{Title: "after", Type: "feature"})
	if err != nil || next.ID != "T-4" {
		t.Errorf("next = %v, %v; want T-4", next, err)
	}
}

func TestFindRootPrefersTheDirectoryToTheEnvironment(t *testing.T) {
	t.Parallel()
	a, b := personal(t), personal(t)
	env := func(k string) string { return map[string]string{"ACS_BOARD": a.Root}[k] }
	if got, _ := FindRoot(b.Root, env); got != b.Root {
		t.Errorf("FindRoot(-C b) = %s, want %s", got, b.Root)
	}
	if got, _ := FindRoot("", env); got != a.Root {
		t.Errorf("FindRoot without -C = %s, want %s", got, a.Root)
	}
}

func TestNamesMustBeGitRefComponents(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"my.lock", "a..b", "x.", ".x", "A", "a/b"} {
		if err := (Config{Name: name, Prefix: "P", Profile: "p.yaml"}).Validate(); err == nil {
			t.Errorf("name %q must be refused", name)
		}
	}
	for _, name := range []string{"acs", "a.b", "my-proj_2"} {
		if err := (Config{Name: name, Prefix: "P", Profile: "p.yaml"}).Validate(); err != nil {
			t.Errorf("name %q: %v", name, err)
		}
	}
}

func TestDescribeShowsTheSessionOfAHumanInClaudeCode(t *testing.T) {
	t.Parallel()
	e, _ := eventlog.New(TypeTaskNoted, "T-1", TaskNoted{Text: "x"})
	e.Actor, e.ActorSession = "human", "ee96f4bc-51f3"
	if d := Describe(e); !strings.Contains(d, "human (session ee96f4bc)") {
		t.Errorf("Describe = %q", d)
	}
}

func TestRejectAssumptionClosesItAndKeepsTheNote(t *testing.T) {
	t.Parallel()
	p := personal(t)
	task := mustCreate(t, p, "work")
	if err := p.AssumeTask(developer, task.ID, "assuming A"); err != nil {
		t.Fatal(err)
	}
	seq := mustState(t, p).Tasks[task.ID].OpenAssumptions()[0].Seq
	if err := p.RejectAssumption(human, task.ID, seq, "no: use B"); err != nil {
		t.Fatal(err)
	}
	got := mustState(t, p).Tasks[task.ID]
	if len(got.OpenAssumptions()) != 0 {
		t.Errorf("open assumptions = %+v, want none", got.OpenAssumptions())
	}
	if a := got.Assumption(seq); !a.Rejected || a.Acked || a.Note != "no: use B" {
		t.Errorf("assumption = %+v, want rejected with its note", a)
	}
	if err := p.AckTask(human, task.ID, []int{seq}); err == nil {
		t.Error("a rejected assumption is closed: ack must refuse it")
	}
	if err := p.RejectAssumption(human, task.ID, seq, "again"); err == nil {
		t.Error("rejecting a closed assumption must be an error")
	}
}

func TestRejectAssumptionRefusals(t *testing.T) {
	t.Parallel()
	p := personal(t)
	task := mustCreate(t, p, "work")
	if err := p.AssumeTask(developer, task.ID, "assuming A"); err != nil {
		t.Fatal(err)
	}
	seq := mustState(t, p).Tasks[task.ID].OpenAssumptions()[0].Seq
	if err := p.RejectAssumption(human, task.ID, seq, "  "); err == nil {
		t.Error("an empty note must be refused")
	}
	if err := p.RejectAssumption(coordinator, task.ID, seq, "no"); err == nil {
		t.Error("only a human can reject")
	}
	if err := p.RejectAssumption(human, task.ID, 999, "no"); err == nil {
		t.Error("an unknown sequence must be refused")
	}
	if err := p.RejectAssumption(human, "T-9", seq, "no"); err == nil {
		t.Error("an unknown task must be refused")
	}
	if n := len(mustState(t, p).Tasks[task.ID].OpenAssumptions()); n != 1 {
		t.Errorf("open assumptions = %d after refusals, want 1", n)
	}
}

func TestRejectAssumptionOnADoneTask(t *testing.T) {
	t.Parallel()
	p := personal(t)
	task := mustCreate(t, p, "work")
	mustMove(t, p, coordinator, task.ID, "in-progress")
	if err := p.AssumeTask(developer, task.ID, "assuming A"); err != nil {
		t.Fatal(err)
	}
	if _, err := p.MoveTask(human, Move{ID: task.ID, To: "dropped"}); err != nil {
		t.Fatal(err)
	}
	seq := mustState(t, p).Tasks[task.ID].OpenAssumptions()[0].Seq
	if err := p.RejectAssumption(human, task.ID, seq, "wrong"); err != nil {
		t.Fatalf("a done task takes a rejection: %v", err)
	}
	e, _ := eventlog.New(TypeTaskAssumptionRejected, task.ID, TaskAssumptionRejected{Sequence: seq, Note: "wrong"})
	if d := Describe(e); !strings.Contains(d, "rejected assumption #") {
		t.Errorf("Describe = %q", d)
	}
}

func TestMoveOnAnInterruptSaysHowTheTaskLeaves(t *testing.T) {
	t.Parallel()
	p := personal(t)
	p.spawnBackend = &fakeBackend{name: "fake", startRef: "workspace:1"}
	blocker := mustCreate(t, p, "blocker")
	task := mustCreate(t, p, "work")
	mustMove(t, p, coordinator, task.ID, "in-progress")

	if _, err := p.AskTask(developer, Ask{ID: task.ID, BlockedBy: blocker.ID}); err != nil {
		t.Fatal(err)
	}
	_, err := p.MoveTask(human, Move{ID: task.ID, To: "in-review"})
	if err == nil {
		t.Fatal("a move out of awaiting-task must be refused")
	}
	for _, want := range []string{"waiting on " + blocker.ID + " to finish", "awaiting-task", "returns on its own"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("refusal %q lacks %q", err, want)
		}
	}
	if strings.Contains(err.Error(), "possible:") {
		t.Errorf("refusal %q lists possible transitions", err)
	}
}
