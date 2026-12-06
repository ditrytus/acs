package board

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ditrytus/acs/internal/profile"
)

// sharedPairProfileYAML gives review -> accepted two transitions: "accept",
// a manual one restricted to a human with a blockers validator, and
// "accept-on-merge", which fires on the "merged" trigger and has no
// validator of its own. This is the shape ACS-71 reports: a poll must use
// the transition whose probe fired, never the other one that happens to
// share its from and to.
const sharedPairProfileYAML = `
profile: shared-pair
task_types: {feature: delivery}
triggers:
  merged: {probe: merged.sh}
workflows:
  delivery:
    initial: new
    statuses:
      new:      {category: todo, owner: coordinator}
      review:   {category: active, owner: human}
      accepted: {category: done, final: true}
    transitions:
      start:           {from: new, to: review, restrict: [coordinator, human]}
      accept:          {from: review, to: accepted, restrict: human, validate: [blockers: done]}
      accept-on-merge: {from: review, to: accepted, on: merged}
`

// sharedPairProject makes a project from [sharedPairProfileYAML], with the
// "merged" probe body given.
func sharedPairProject(t *testing.T, mergedBody string) *Project {
	t.Helper()
	dir := t.TempDir()
	pollScript(t, dir, "merged.sh", mergedBody)
	path := filepath.Join(dir, "profile.yaml")
	if err := os.WriteFile(path, []byte(sharedPairProfileYAML), 0o644); err != nil {
		t.Fatal(err)
	}
	return newProject(t, path)
}

// TestPollUsesTheTriggeredTransitionWhenAManualOneSharesThePair is
// acceptance criterion 1 of ACS-71: the poll moves the task through the
// triggered transition and runs no validator of the manual one. "accept"'s
// blockers validator would refuse this move, since "blocker" is not done;
// "accept-on-merge" has no validator, so the move succeeds. The old code
// picked "accept" for any move between the two statuses, whichever caused
// it, and this move would have been refused.
func TestPollUsesTheTriggeredTransitionWhenAManualOneSharesThePair(t *testing.T) {
	t.Parallel()
	p := sharedPairProject(t, "echo abc123; exit 0")
	blocker := mustCreate(t, p, "blocker")
	task := mustCreate(t, p, "work", blocker.ID)
	mustMove(t, p, coordinator, task.ID, "review")

	res, err := p.Poll()
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Moved) != 1 || res.Moved[0].ID != task.ID || res.Moved[0].To != "accepted" {
		t.Fatalf("Moved = %+v, want the task moved to accepted through the triggered transition", res.Moved)
	}
	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	tt := s.Tasks[task.ID]
	if tt.Status != "accepted" {
		t.Fatalf("status = %s, want accepted", tt.Status)
	}
	last := tt.events[len(tt.events)-1]
	if last.Actor != "system" {
		t.Errorf("actor = %q, want system", last.Actor)
	}
	var d TaskMoved
	if err := last.DecodeData(&d); err != nil {
		t.Fatal(err)
	}
	if d.Transition != "accept-on-merge" {
		t.Errorf("Transition = %q, want %q", d.Transition, "accept-on-merge")
	}
}

// TestManualMoveUsesTheManualTransitionWhenATriggeredOneSharesThePair is
// the other half of acceptance criterion 1: a human's manual move uses
// "accept", not "accept-on-merge" — its blockers validator refuses the
// move, since "blocker" is not done. The system cannot use "accept"
// either: it is not in its restrict list, and a manual move (no Transition
// name) never gets the system's triggered-transition bypass.
func TestManualMoveUsesTheManualTransitionWhenATriggeredOneSharesThePair(t *testing.T) {
	t.Parallel()
	p := sharedPairProject(t, "exit 1") // the probe never fires in this test
	blocker := mustCreate(t, p, "blocker")
	task := mustCreate(t, p, "work", blocker.ID)
	mustMove(t, p, coordinator, task.ID, "review")

	if _, err := p.MoveTask(human, Move{ID: task.ID, To: "accepted"}); err == nil || !strings.Contains(err.Error(), "blocker") {
		t.Fatalf("human's move: err = %v, want the blockers validator of \"accept\" to refuse it", err)
	}

	sys := Actor{Name: profile.ActorSystem}
	if _, err := p.MoveTask(sys, Move{ID: task.ID, To: "accepted"}); err == nil || !strings.Contains(err.Error(), "only human can do accept") {
		t.Fatalf("system's manual move: err = %v, want it refused \"accept\"", err)
	}
}

// TestManualMoveRefusedWhenOnlyATriggeredTransitionExists is acceptance
// criterion 2: a status pair with only a triggered transition between them
// refuses a manual move, naming the transition and its trigger. It uses
// the shipped example profile, where review -> done only fires on:
// pr-merged.
func TestManualMoveRefusedWhenOnlyATriggeredTransitionExists(t *testing.T) {
	t.Parallel()
	p := personal(t)
	task := mustCreate(t, p, "work")
	mustMove(t, p, coordinator, task.ID, "in-progress")
	mustMove(t, p, developer, task.ID, "review")

	_, err := p.MoveTask(human, Move{ID: task.ID, To: "done"})
	if err == nil {
		t.Fatal("want a refusal: review -> done only fires on a trigger")
	}
	if !strings.Contains(err.Error(), "accept-on-merge") || !strings.Contains(err.Error(), "pr-merged") {
		t.Errorf("err = %v, want it to name the transition and its trigger", err)
	}
}

// TestOptionsShowsATriggeredTransitionAsByTriggerNotAsAMove is acceptance
// criterion 3: acs show lists a triggered transition once, blocked for
// every actor — even one its restrict list names — with a reason that
// names the trigger, never as a move the actor could make.
func TestOptionsShowsATriggeredTransitionAsByTriggerNotAsAMove(t *testing.T) {
	t.Parallel()
	p := personal(t)
	task := mustCreate(t, p, "work")
	mustMove(t, p, coordinator, task.ID, "in-progress")
	mustMove(t, p, developer, task.ID, "review")
	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	tt := s.Tasks[task.ID]

	for _, actor := range []Actor{human, coordinator} {
		var found bool
		for _, o := range p.Options(s, tt, actor) {
			if o.Transition.Name != "accept-on-merge" {
				continue
			}
			found = true
			if len(o.Blocked) == 0 {
				t.Errorf("%s: accept-on-merge must not look like a move %s can make", actor.Name, actor.Name)
				continue
			}
			if !strings.Contains(o.Blocked[0], "by trigger pr-merged") {
				t.Errorf("%s: Blocked = %v, want it to name the trigger", actor.Name, o.Blocked)
			}
		}
		if !found {
			t.Errorf("%s: accept-on-merge must still be listed", actor.Name)
		}
	}
}

// [Project.selectTransition]'s "several" branch — more than one candidate,
// the first by name whose restrict admits the actor — has no test of its
// own here: today's profile validation refuses two manual transitions
// between the same from and to ([Profile.Validate], "both empty counts as
// one value" for on:, same as two triggered ones on the same trigger). The
// branch stays general because the rule's prose does, and a for loop over
// one candidate is no more code than a direct check of it.
