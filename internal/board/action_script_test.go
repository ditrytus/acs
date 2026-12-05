package board

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// scriptActionProfileYAML is a small workflow with one declared action,
// notify, that a transition names next to no built-in action ("new" to
// "done"), and a plain transition away from "new" ("new" to "other") that a
// test does not use.
const scriptActionProfileYAML = `
profile: script-action
task_types: {feature: delivery}
actions:
  notify: {run: notify.sh}
workflows:
  delivery:
    statuses:
      new:   {category: todo, owner: coordinator}
      other: {category: todo, owner: coordinator}
      done:  {category: done, final: true}
    transitions:
      - {from: new, to: done, restrict: [coordinator, human], actions: [notify]}
      - {from: new, to: other, restrict: [coordinator, human]}
`

// scriptActionProject makes a project whose profile declares one action,
// notify, backed by a script with the given content.
func scriptActionProject(t *testing.T, script string) *Project {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "notify.sh"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "profile.yaml")
	if err := os.WriteFile(path, []byte(scriptActionProfileYAML), 0o644); err != nil {
		t.Fatal(err)
	}
	return newProject(t, path)
}

func TestDeclaredActionPassMovesAndRecordsActionRan(t *testing.T) {
	t.Parallel()
	p := scriptActionProject(t, "#!/bin/sh\nexit 0\n")
	task := mustCreate(t, p, "work")

	moved, err := p.MoveTask(coordinator, Move{ID: task.ID, To: "done"})
	if err != nil {
		t.Fatal(err)
	}
	if moved.Status != "done" {
		t.Errorf("status = %s, want done", moved.Status)
	}

	var found bool
	for _, e := range moved.Events {
		if e.ShortType() != TypeActionRan {
			continue
		}
		var d ActionRan
		if err := e.DecodeData(&d); err != nil {
			t.Fatal(err)
		}
		if d.Action != "notify" {
			continue
		}
		found = true
		if !d.Pass {
			t.Errorf("action.ran = %+v, want it to pass", d)
		}
	}
	if !found {
		t.Error("no action.ran event for the declared action")
	}
}

func TestDeclaredActionFailRefusesMoveAndRecordsOutputTail(t *testing.T) {
	t.Parallel()
	p := scriptActionProject(t, "#!/bin/sh\necho boom\nexit 1\n")
	task := mustCreate(t, p, "work")

	_, err := p.MoveTask(coordinator, Move{ID: task.ID, To: "done"})
	if err == nil || !strings.Contains(err.Error(), `action "notify" failed`) || !strings.Contains(err.Error(), "exit code 1") || !strings.Contains(err.Error(), "boom") {
		t.Fatalf("err = %v, want it to name the action, the exit code and the output", err)
	}

	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	tt := s.Tasks[task.ID]
	if tt.Status != "new" {
		t.Errorf("status = %s, want new (unchanged)", tt.Status)
	}
	var found bool
	for _, e := range tt.Events {
		if e.ShortType() == TypeTaskMoved {
			t.Error("no move event must be written when a declared action fails")
		}
		if e.ShortType() != TypeActionRan {
			continue
		}
		found = true
		var d ActionRan
		if err := e.DecodeData(&d); err != nil {
			t.Fatal(err)
		}
		if d.Pass || !strings.Contains(d.Error, "exit code 1") || !strings.Contains(d.Error, "boom") {
			t.Errorf("action.ran = %+v, want the exit code and the output tail on Error", d)
		}
	}
	if !found {
		t.Error("no action.ran event was written")
	}
}

// TestDeclaredActionEnvironmentHasACSToAndItsOwnLink proves acceptance
// criterion 3's first half: a declared action's script sees ACS_TO, the
// transition's target status, and the task's own ACS_LINK_<KIND>.
func TestDeclaredActionEnvironmentHasACSToAndItsOwnLink(t *testing.T) {
	t.Parallel()
	script := "#!/bin/sh\nprintf 'TO=%s PR=%s TASK=%s\\n' \"$ACS_TO\" \"$ACS_LINK_PR\" \"$ACS_TASK\" >&2\nexit 1\n"
	p := scriptActionProject(t, script)
	task := mustCreate(t, p, "work")
	if err := p.LinkTask(human, task.ID, "pr", "https://example.com/pr/9"); err != nil {
		t.Fatal(err)
	}

	_, err := p.MoveTask(coordinator, Move{ID: task.ID, To: "done"})
	want := fmt.Sprintf("TO=done PR=https://example.com/pr/9 TASK=%s", task.ID)
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("err = %v, want it to contain %q", err, want)
	}
}

// TestDeclaredActionEnvironmentHasNoStrayLink proves acceptance criterion
// 3's second half: a declared action's script never sees a stray
// ACS_LINK_PR that the caller's own environment happens to carry, for a
// task with no pr link of its own.
func TestDeclaredActionEnvironmentHasNoStrayLink(t *testing.T) {
	// Not parallel: it sets an environment variable of the process.
	t.Setenv("ACS_LINK_PR", "https://example.com/pr/leaked-from-caller")
	script := "#!/bin/sh\nprintf 'PR=%s\\n' \"$ACS_LINK_PR\" >&2\nexit 1\n"
	p := scriptActionProject(t, script)
	task := mustCreate(t, p, "work")

	_, err := p.MoveTask(coordinator, Move{ID: task.ID, To: "done"})
	if err == nil || !strings.Contains(err.Error(), "PR=") || strings.Contains(err.Error(), "leaked-from-caller") {
		t.Errorf("err = %v, want PR= empty, with no stray value from the caller's own environment", err)
	}
}

func TestOptionsShowDeclaredActionAsInfoNotBlocked(t *testing.T) {
	t.Parallel()
	p := scriptActionProject(t, "#!/bin/sh\nexit 0\n")
	task := mustCreate(t, p, "work")
	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	var opt *Option
	for _, o := range p.Options(s, s.Tasks[task.ID], coordinator) {
		if o.Transition.To == "done" {
			o := o
			opt = &o
		}
	}
	if opt == nil {
		t.Fatal("no option to done")
	}
	if len(opt.Blocked) > 0 {
		t.Errorf("a declared action must not block the option in advance: %v", opt.Blocked)
	}
	if len(opt.Info) != 1 || !strings.Contains(opt.Info[0], "actions: notify run at the time of the move") {
		t.Errorf("info = %v", opt.Info)
	}
}

func TestDeclaredActionSeesTheActorOfTheMove(t *testing.T) {
	t.Parallel()
	p := scriptActionProject(t, "#!/bin/sh\nprintf %s \"${ACS_ACTOR-}\" > \"$ACS_BOARD/actor.txt\"\n")
	task := mustCreate(t, p, "work")

	mustMove(t, p, coordinator, task.ID, "done")

	got, err := os.ReadFile(filepath.Join(p.Root, "actor.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "coordinator" {
		t.Errorf("ACS_ACTOR = %q, want coordinator", got)
	}
}
