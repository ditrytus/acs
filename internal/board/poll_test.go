package board

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ditrytus/acs/internal/profile"
)

// pollProfileYAML is a small workflow with two `on:` transitions from
// "review", in the order that makes "merged" win over "reviewed" when both
// probes are true: "merged" (to "done", gated by a blockers validator so a
// test can refuse it) and "reviewed" (to "back", a plain active status a
// test can move away to, to simulate a race with a probe).
const pollProfileYAML = `
profile: poll
task_types: {feature: delivery}
triggers:
  merged: {probe: merged.sh}
  reviewed: {probe: reviewed.sh}
workflows:
  delivery:
    statuses:
      review: {category: active, owner: human}
      back:   {category: active, owner: coordinator}
      done:   {category: done, final: true}
    transitions:
      - {from: review, to: done, on: merged, validate: [blockers: done]}
      - {from: review, to: back, on: reviewed}
      - {from: back, to: review, restrict: coordinator}
`

// pollScript writes an executable shell script at dir/name with body as its
// command, and returns the script's file name (relative, for the profile).
func pollScript(t *testing.T, dir, name, body string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return name
}

// pollProject makes a project whose profile declares the "merged" and
// "reviewed" triggers of [pollProfileYAML], with the given probe bodies.
func pollProject(t *testing.T, mergedBody, reviewedBody string) *Project {
	t.Helper()
	dir := t.TempDir()
	pollScript(t, dir, "merged.sh", mergedBody)
	pollScript(t, dir, "reviewed.sh", reviewedBody)
	path := filepath.Join(dir, "profile.yaml")
	if err := os.WriteFile(path, []byte(pollProfileYAML), 0o644); err != nil {
		t.Fatal(err)
	}
	return newProject(t, path)
}

func TestPollMovesOnAnExit0Probe(t *testing.T) {
	t.Parallel()
	p := pollProject(t, "echo abc123; exit 0", "exit 1")
	task := mustCreate(t, p, "work")

	res, err := p.Poll()
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Moved) != 1 || res.Moved[0] != (PollMove{ID: task.ID, From: "review", To: "done", On: "merged", Evidence: "abc123"}) {
		t.Fatalf("Moved = %+v", res.Moved)
	}
	if len(res.Errors) != 0 {
		t.Errorf("Errors = %v", res.Errors)
	}
	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	tt := s.Tasks[task.ID]
	if tt.Status != "done" {
		t.Fatalf("status = %s, want done", tt.Status)
	}
	last := tt.Events[len(tt.Events)-1]
	if last.Actor != "system" {
		t.Errorf("actor = %q, want system", last.Actor)
	}
	var d TaskMoved
	if err := last.DecodeData(&d); err != nil {
		t.Fatal(err)
	}
	if d.On != "merged" || d.Evidence != "abc123" {
		t.Errorf("TaskMoved = %+v", d)
	}
}

func TestPollExit1LeavesTheTaskAlone(t *testing.T) {
	t.Parallel()
	p := pollProject(t, "exit 1", "exit 1")
	task := mustCreate(t, p, "work")

	res, err := p.Poll()
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Moved) != 0 || len(res.Errors) != 0 {
		t.Fatalf("res = %+v", res)
	}
	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	if s.Tasks[task.ID].Status != "review" {
		t.Errorf("status = %s, want review (unchanged)", s.Tasks[task.ID].Status)
	}
}

// TestPollClosedUnmergedDoesNothing is [TestPollExit1LeavesTheTaskAlone]
// under the name the acceptance criteria give this case: a PR that is
// closed and not merged is a probe that finds nothing true, so its
// transition does not fire.
func TestPollClosedUnmergedDoesNothing(t *testing.T) {
	TestPollExit1LeavesTheTaskAlone(t)
}

func TestPollExitCodeOtherThan0Or1IsAnErrorAndChangesNothing(t *testing.T) {
	t.Parallel()
	p := pollProject(t, "echo boom >&2; exit 2", "exit 1")
	task := mustCreate(t, p, "work")

	res, err := p.Poll()
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Moved) != 0 {
		t.Fatalf("Moved = %+v, want none", res.Moved)
	}
	if len(res.Errors) != 1 || !strings.Contains(res.Errors[0].Error(), "exit code 2") || !strings.Contains(res.Errors[0].Error(), "boom") {
		t.Fatalf("Errors = %v", res.Errors)
	}
	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	if s.Tasks[task.ID].Status != "review" {
		t.Error("a probe error must not move the task")
	}
}

func TestPollTimeLimitIsAnErrorAndChangesNothing(t *testing.T) {
	t.Parallel()
	// Both probes outlast the test's own patience, so the result does not
	// depend on how fast any probe runs. Without a time limit, "merged"
	// ends its sleep with exit 0, which moves the task.
	p := pollProject(t, "sleep 120", "sleep 120")
	p.probeTimeout = 100 * time.Millisecond
	task := mustCreate(t, p, "work")

	start := time.Now()
	res, err := p.Poll()
	if err != nil {
		t.Fatal(err)
	}
	if elapsed := time.Since(start); elapsed > hangLimit {
		t.Errorf("Poll took %v, want it to stop each probe at the time limit", elapsed)
	}
	if len(res.Moved) != 0 {
		t.Fatalf("Moved = %+v, want none", res.Moved)
	}
	if len(res.Errors) != 2 || !strings.Contains(res.Errors[0].Error(), "timed out") || !strings.Contains(res.Errors[1].Error(), "timed out") {
		t.Fatalf("Errors = %v, want one time limit for each probe", res.Errors)
	}
	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	if s.Tasks[task.ID].Status != "review" {
		t.Error("a probe time limit must not move the task")
	}
}

// orderedPollProfileYAML is the map form of [pollProfileYAML], with the
// names reversed against their declaration order and an explicit order:
// on each: "reviewed" is declared first but has the higher order number, so
// [Project.Poll] must still prefer "merged" when both probes are true.
const orderedPollProfileYAML = `
profile: poll
task_types: {feature: delivery}
triggers:
  merged: {probe: merged.sh}
  reviewed: {probe: reviewed.sh}
workflows:
  delivery:
    statuses:
      review: {category: active, owner: human}
      back:   {category: active, owner: coordinator}
      done:   {category: done, final: true}
    transitions:
      reviewed: {from: review, to: back, on: reviewed, order: 2}
      merged:   {from: review, to: done, on: merged, order: 1, validate: [blockers: done]}
      back-to-review: {from: back, to: review, restrict: coordinator}
`

func TestPollOrderFieldDecidesBetweenTwoTrueProbes(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	pollScript(t, dir, "merged.sh", "echo m; exit 0")
	pollScript(t, dir, "reviewed.sh", "echo r; exit 0")
	path := filepath.Join(dir, "profile.yaml")
	if err := os.WriteFile(path, []byte(orderedPollProfileYAML), 0o644); err != nil {
		t.Fatal(err)
	}
	p := newProject(t, path)
	task := mustCreate(t, p, "work")

	res, err := p.Poll()
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Moved) != 1 || res.Moved[0].To != "done" || res.Moved[0].On != "merged" {
		t.Fatalf("Moved = %+v, want the order: 1 transition (merged) to win over order: 2 (reviewed)", res.Moved)
	}
	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	if s.Tasks[task.ID].Status != "done" {
		t.Errorf("status = %s, want done", s.Tasks[task.ID].Status)
	}
}

func TestPollFirstTransitionInProfileOrderWins(t *testing.T) {
	t.Parallel()
	p := pollProject(t, "echo m; exit 0", "echo r; exit 0")
	task := mustCreate(t, p, "work")

	res, err := p.Poll()
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Moved) != 1 || res.Moved[0].To != "done" || res.Moved[0].On != "merged" {
		t.Fatalf("Moved = %+v, want the merged transition (listed first) to win", res.Moved)
	}
	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	if s.Tasks[task.ID].Status != "done" {
		t.Errorf("status = %s, want done", s.Tasks[task.ID].Status)
	}
}

// mergedOnlyFor is a "merged" probe body that reports true only for the
// task named id, so a test can aim a poll pass at one task in "review"
// without also completing another that shares the status.
func mergedOnlyFor(id string) string {
	return fmt.Sprintf(`[ "$ACS_TASK" = %q ] && { echo c; exit 0; }; exit 1`, id)
}

func TestPollRefusedValidatorWritesNothingAndTheNextPassTries(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	pollScript(t, dir, "merged.sh", "exit 1")
	pollScript(t, dir, "reviewed.sh", "exit 1")
	path := filepath.Join(dir, "profile.yaml")
	if err := os.WriteFile(path, []byte(pollProfileYAML), 0o644); err != nil {
		t.Fatal(err)
	}
	p := newProject(t, path)

	blocker := mustCreate(t, p, "blocker")
	task := mustCreate(t, p, "work", blocker.ID)

	// The probe reports "merged" for the work task only, so the blocker (also
	// in review) stays put and the work task's blockers validator refuses it.
	pollScript(t, dir, "merged.sh", mergedOnlyFor(task.ID))
	res, err := p.Poll()
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Moved) != 0 {
		t.Fatalf("Moved = %+v, want none: the blocker is not done", res.Moved)
	}
	if len(res.Errors) != 1 || !strings.Contains(res.Errors[0].Error(), "blocker") {
		t.Fatalf("Errors = %v, want it to name the open blocker", res.Errors)
	}
	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	if s.Tasks[task.ID].Status != "review" {
		t.Fatal("a refused validator must leave the task where it was")
	}

	// The blocker's own probe finds it merged: a pass moves it, since it has
	// no blocker of its own.
	pollScript(t, dir, "merged.sh", mergedOnlyFor(blocker.ID))
	if _, err := p.Poll(); err != nil {
		t.Fatal(err)
	}
	if s, err = p.State(); err != nil || s.Tasks[blocker.ID].Status != "done" {
		t.Fatalf("blocker = %+v, %v, want it moved to done", s.Tasks[blocker.ID], err)
	}

	// Once the blocker is done, the next pass moves the task.
	pollScript(t, dir, "merged.sh", mergedOnlyFor(task.ID))
	res, err = p.Poll()
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Moved) != 1 || res.Moved[0].ID != task.ID {
		t.Fatalf("Moved = %+v, want the task to move once its blocker is done", res.Moved)
	}
}

func TestPollTwoPassesMakeOneMove(t *testing.T) {
	t.Parallel()
	p := pollProject(t, "echo c; exit 0", "exit 1")
	task := mustCreate(t, p, "work")

	if _, err := p.Poll(); err != nil {
		t.Fatal(err)
	}
	res, err := p.Poll()
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Moved) != 0 || len(res.Errors) != 0 {
		t.Fatalf("a second pass right after a move must find nothing to do: %+v", res)
	}
	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	if s.Tasks[task.ID].Status != "done" {
		t.Fatal("the first pass must have moved the task")
	}
}

// waitForFile returns after the file at path exists.
func waitForFile(t *testing.T, path string) {
	t.Helper()
	deadline := time.Now().Add(hangLimit)
	for {
		if _, err := os.Stat(path); err == nil {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("%s did not appear", path)
		}
		time.Sleep(time.Millisecond)
	}
}

// TestPollRefusesWhenTheStatusChangesWhileTheProbeRuns moves the task away
// from "review" and back again while the test holds the probe open, so the task is back
// in the very status the probe was asked about, but with a different
// SinceSeq. A move that trusted the probe's answer without checking this
// would apply stale evidence to an unrelated visit to "review".
func TestPollRefusesWhenTheStatusChangesWhileTheProbeRuns(t *testing.T) {
	t.Parallel()
	// The probe makes "started", then runs until the test makes "release".
	// A probe runs in the project root.
	p := pollProject(t, "touch started; while [ ! -e release ]; do sleep 0.01; done; echo late; exit 0", "exit 1")
	task := mustCreate(t, p, "work")
	release := filepath.Join(p.Root, "release")

	var res PollResult
	var pollErr error
	pollEnded := make(chan struct{})
	// Releases the probe on every path out of the test, and waits for the
	// poll, so that neither outlives the project.
	t.Cleanup(func() {
		_ = os.WriteFile(release, nil, 0o644)
		<-pollEnded
	})
	go func() {
		defer close(pollEnded)
		res, pollErr = p.Poll()
	}()
	waitForFile(t, filepath.Join(p.Root, "started"))
	// Simulate the "reviewed" trigger firing and the task coming back, the
	// same two moves a poll pass would make, while the "merged" probe above
	// still runs on its own, earlier pass.
	sys := Actor{Name: profile.ActorSystem}
	if _, err := p.MoveTask(sys, Move{ID: task.ID, To: "back", Transition: "review-to-back-on-reviewed"}); err != nil {
		t.Fatal(err)
	}
	mustMove(t, p, coordinator, task.ID, "review")
	if err := os.WriteFile(release, nil, 0o644); err != nil {
		t.Fatal(err)
	}

	<-pollEnded
	if pollErr != nil {
		t.Fatal(pollErr)
	}
	if len(res.Moved) != 0 {
		t.Fatalf("Moved = %+v, want none: the task left and returned to review while the probe ran", res.Moved)
	}
	pass, _ := mustLastPoll(t, p)
	if want := (PollDropped{ID: task.ID, From: "review", To: "done", On: "merged"}); len(pass.Dropped) != 1 || pass.Dropped[0] != want {
		t.Errorf("Dropped = %+v, want %+v", pass.Dropped, want)
	}
	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	tt := s.Tasks[task.ID]
	if tt.Status != "review" {
		t.Fatalf("status = %s, want review (back from the round trip)", tt.Status)
	}
	for _, e := range tt.Events {
		if e.ShortType() != TypeTaskMoved {
			continue
		}
		var d TaskMoved
		if err := e.DecodeData(&d); err != nil {
			t.Fatal(err)
		}
		if d.To == "done" {
			t.Error("no move to done must be written when the status changed while the probe ran")
		}
	}
}

func TestPollEnvironmentNamesTheTaskStatusAndLinks(t *testing.T) {
	t.Parallel()
	probe := `printf 'TASK=%s STATUS=%s SINCE=%s LINK=%s BOARD=%s\n' "$ACS_TASK" "$ACS_STATUS" "$ACS_STATUS_SINCE" "$ACS_LINK_PR" "$ACS_BOARD"
exit 0`
	p := pollProject(t, probe, "exit 1")
	task := mustCreate(t, p, "work")
	if err := p.LinkTask(human, task.ID, "pr", "https://example.com/pr/9"); err != nil {
		t.Fatal(err)
	}
	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	since := s.Tasks[task.ID].Since.UTC().Format(time.RFC3339)

	res, err := p.Poll()
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Moved) != 1 {
		t.Fatalf("Moved = %+v", res.Moved)
	}
	want := fmt.Sprintf("TASK=%s STATUS=review SINCE=%s LINK=https://example.com/pr/9 BOARD=%s", task.ID, since, p.Root)
	if res.Moved[0].Evidence != want {
		t.Errorf("evidence = %q, want %q", res.Moved[0].Evidence, want)
	}
}

// TestPollEnvironmentHasLabels proves acceptance criterion 2: a probe's
// command sees one ACS_LABEL_<NAME> per label of the task, next to
// ACS_LINK_<KIND>.
func TestPollEnvironmentHasLabels(t *testing.T) {
	t.Parallel()
	probe := `printf 'INITIATIVE=%s\n' "$ACS_LABEL_INITIATIVE"
exit 0`
	p := pollProject(t, probe, "exit 1")
	if _, err := p.CreateTask(human, NewTask{Title: "work", Type: "feature", Labels: map[string]string{"initiative": "acs-96"}}); err != nil {
		t.Fatal(err)
	}

	res, err := p.Poll()
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Moved) != 1 {
		t.Fatalf("Moved = %+v", res.Moved)
	}
	want := "INITIATIVE=acs-96"
	if res.Moved[0].Evidence != want {
		t.Errorf("evidence = %q, want %q", res.Moved[0].Evidence, want)
	}
}

// TestPollWithNoLinkLeavesTheEnvironmentVariableEmpty proves that a probe
// does not see a stray ACS_LINK_PR that the caller's own environment
// happens to carry — for example, from a different task, when acs runs
// inside a session that acs itself started — for a task that has no pr
// link of its own.
func TestPollWithNoLinkLeavesTheEnvironmentVariableEmpty(t *testing.T) {
	// Not parallel: it sets an environment variable of the process.
	t.Setenv("ACS_LINK_PR", "https://example.com/pr/leaked-from-caller")
	probe := `if [ -n "${ACS_LINK_PR:-}" ]; then echo "unexpected: $ACS_LINK_PR"; exit 0; fi
exit 1`
	p := pollProject(t, probe, "exit 1")
	mustCreate(t, p, "work")

	res, err := p.Poll()
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Moved) != 0 {
		t.Fatalf("Moved = %+v, want none: ACS_LINK_PR must be unset with no link", res.Moved)
	}
}

// TestPollUsesTheTasksOwnLinkNotOneLeakedFromTheCaller proves that a probe
// sees the task's own pr link, not a different value that the caller's own
// environment happens to carry.
func TestPollUsesTheTasksOwnLinkNotOneLeakedFromTheCaller(t *testing.T) {
	// Not parallel: it sets an environment variable of the process.
	t.Setenv("ACS_LINK_PR", "https://example.com/pr/leaked-from-caller")
	probe := `printf 'LINK=%s\n' "$ACS_LINK_PR"
exit 0`
	p := pollProject(t, probe, "exit 1")
	task := mustCreate(t, p, "work")
	if err := p.LinkTask(human, task.ID, "pr", "https://example.com/pr/9"); err != nil {
		t.Fatal(err)
	}

	res, err := p.Poll()
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Moved) != 1 {
		t.Fatalf("Moved = %+v", res.Moved)
	}
	want := "LINK=https://example.com/pr/9"
	if res.Moved[0].Evidence != want {
		t.Errorf("evidence = %q, want %q", res.Moved[0].Evidence, want)
	}
}

func TestHumanCannotNameATriggeredTransition(t *testing.T) {
	t.Parallel()
	p := pollProject(t, "exit 1", "exit 1")
	task := mustCreate(t, p, "work")

	_, err := p.MoveTask(human, Move{ID: task.ID, To: "back", Transition: "review-to-back-on-reviewed"})
	if err == nil || !strings.Contains(err.Error(), "fires by trigger") {
		t.Fatalf("err = %v, want the refusal of a triggered transition", err)
	}
}

// TestPollProbeSeesTheSystemAsActor proves that a probe sees the actor that
// the event of its result records, not an ACS_ACTOR of the caller.
func TestPollProbeSeesTheSystemAsActor(t *testing.T) {
	// Not parallel: it sets an environment variable of the process.
	t.Setenv("ACS_ACTOR", "developer")
	p := pollProject(t, `echo "ACTOR=$ACS_ACTOR"`, "exit 1")
	mustCreate(t, p, "work")

	res, err := p.Poll()
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Moved) != 1 || res.Moved[0].Evidence != "ACTOR=system" {
		t.Fatalf("Moved = %+v, want one move with the evidence ACTOR=system", res.Moved)
	}
}

func TestCallerEnvironRemovesTheCallersActor(t *testing.T) {
	// Not parallel: it sets an environment variable of the process.
	t.Setenv("ACS_ACTOR", "developer")

	if env := callerEnviron(); slices.Contains(env, "ACS_ACTOR=developer") {
		t.Error("callerEnviron() keeps the ACS_ACTOR of the caller")
	}
}
