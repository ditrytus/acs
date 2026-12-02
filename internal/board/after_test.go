package board

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const afterProfileYAML = `
profile: after
task_types: {feature: delivery, docs: writing}
triggers:
  merged: {probe: merged.sh}
workflows:
  delivery:
    statuses:
      new:     {category: todo,   owner: coordinator}
      review:  {category: active, owner: human}
      done:    {category: done,   final: true}
      dropped: {category: done,   final: true}
    transitions:
      - {from: new, to: review, restrict: [coordinator, human], validate: [{check: 'printf "AFTER=%s REMAINING=%s" "$ACS_AFTER" "$ACS_AFTER_REMAINING"'}]}
      - {from: review, to: done, restrict: [coordinator, human]}
      - {from: new, to: dropped, restrict: human}
  writing:
    statuses:
      new:     {category: todo,   owner: coordinator}
      review:  {category: active, owner: human}
      done:    {category: done,   final: true}
    transitions:
      - {from: new, to: review, restrict: [coordinator, human]}
      - {from: review, to: done, restrict: [coordinator, human], validate: [after: done]}
      - {from: review, to: done, on: merged, validate: [after: done]}
`

func afterProject(t *testing.T, yaml string) *Project {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "merged.sh"), []byte("#!/bin/sh\n[ -f \"$ACS_BOARD/merged-$ACS_TASK\" ]\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "profile.yaml")
	if err := os.WriteFile(path, []byte(yaml), 0o644); err != nil {
		t.Fatal(err)
	}
	p, err := Init(t.TempDir(), Config{Name: "test", Prefix: "T", Profile: path, Checkpoint: CheckpointOff, Fixture: true}, noEnv)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func mustAfter(t *testing.T, p *Project, typ string, after ...string) *Task {
	t.Helper()
	task, err := p.CreateTask(human, NewTask{Title: "t", Type: typ, After: after})
	if err != nil {
		t.Fatal(err)
	}
	return task
}

func TestAfterIsValidatedOnCreateAndEdit(t *testing.T) {
	t.Parallel()
	p := afterProject(t, afterProfileYAML)
	a := mustAfter(t, p, "feature")
	_, err := p.CreateTask(human, NewTask{Title: "x", Type: "docs", After: []string{"T-99"}})
	wantErr(t, err, "after:")
	_, err = p.EditTask(human, Edit{ID: a.ID, SetAfter: true, After: []string{a.ID}})
	wantErr(t, err, "cannot finish after itself")

	b := mustAfter(t, p, "docs", a.ID)
	c, err := p.CreateTask(human, NewTask{Title: "c", Type: "feature", BlockedBy: []string{b.ID}})
	if err != nil {
		t.Fatal(err)
	}
	_, err = p.EditTask(human, Edit{ID: a.ID, SetStackedOn: true, StackedOn: c.ID})
	wantErr(t, err, "a cycle: T-1 -stacked on-> T-3 -blocked by-> T-2 -after-> T-1")
	_, err = p.EditTask(human, Edit{ID: a.ID, AddAfter: []string{c.ID}})
	wantErr(t, err, "a cycle: T-1 -after-> T-3 -blocked by-> T-2 -after-> T-1")
	_, err = p.EditTask(human, Edit{ID: a.ID, AddBlockedBy: []string{b.ID}})
	wantErr(t, err, "a cycle")

	if _, err := p.EditTask(human, Edit{ID: b.ID, RemoveAfter: []string{a.ID}}); err != nil {
		t.Fatal(err)
	}
	s, _ := p.State()
	if got := s.Tasks[b.ID].After; len(got) != 0 {
		t.Errorf("after = %v, want none", got)
	}
}

func TestAfterDoneHoldsTheMoveAcrossWorkflows(t *testing.T) {
	t.Parallel()
	for _, validator := range []string{"after: done", "stacked_on: done"} {
		t.Run(validator, func(t *testing.T) {
			p := afterProject(t, strings.ReplaceAll(afterProfileYAML, "validate: [after: done]", "validate: ["+validator+"]"))
			a := mustAfter(t, p, "feature")
			b := mustAfter(t, p, "docs", a.ID)
			mustMove(t, p, coordinator, a.ID, "review")
			mustMove(t, p, coordinator, b.ID, "review")

			_, err := p.MoveTask(coordinator, Move{ID: b.ID, To: "done"})
			wantErr(t, err, "T-1 is not done")

			mustMove(t, p, coordinator, a.ID, "done")
			notes := 0
			for _, e := range stackTask(t, p, b.ID).Events {
				var d TaskNoted
				if e.ShortType() == TypeTaskNoted && e.DecodeData(&d) == nil && e.Actor == "system" &&
					d.Text == "T-1 reached done; this task's after list: 1 done, 0 remaining" {
					notes++
				}
			}
			if notes != 1 {
				t.Errorf("system notes on b = %d, want 1", notes)
			}
			mustMove(t, p, coordinator, b.ID, "done")
		})
	}
}

func TestAfterDoneHoldsATriggeredMove(t *testing.T) {
	t.Parallel()
	p := afterProject(t, afterProfileYAML)
	a := mustAfter(t, p, "feature")
	b := mustAfter(t, p, "docs", a.ID)
	mustMove(t, p, coordinator, a.ID, "review")
	mustMove(t, p, coordinator, b.ID, "review")
	if err := os.WriteFile(filepath.Join(p.Root, "merged-"+b.ID), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := p.Poll()
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Moved) != 0 || len(res.Errors) != 1 || !strings.Contains(res.Errors[0].Error(), "T-1 is not done") {
		t.Fatalf("poll 1: moved %+v, errors %v", res.Moved, res.Errors)
	}
	mustMove(t, p, coordinator, a.ID, "done")
	res, err = p.Poll()
	if err != nil || len(res.Moved) != 1 {
		t.Fatalf("poll 2: moved %+v, errors %v, err %v", res.Moved, res.Errors, err)
	}
	if got := stackTask(t, p, b.ID).Status; got != "done" {
		t.Errorf("b is in %s, want done", got)
	}
}

func TestADroppedAwaitedTaskCountsAsDone(t *testing.T) {
	t.Parallel()
	p := afterProject(t, afterProfileYAML)
	a := mustAfter(t, p, "feature")
	b := mustAfter(t, p, "docs", a.ID)
	mustMove(t, p, coordinator, b.ID, "review")
	if _, err := p.MoveTask(human, Move{ID: a.ID, To: "dropped"}); err != nil {
		t.Fatal(err)
	}
	mustMove(t, p, coordinator, b.ID, "done")
	found := false
	for _, e := range stackTask(t, p, b.ID).Events {
		var d TaskNoted
		if e.ShortType() == TypeTaskNoted && e.DecodeData(&d) == nil && strings.HasPrefix(d.Text, "T-1 reached dropped") {
			found = true
		}
	}
	if !found {
		t.Error("no note about the dropped task")
	}
}

func TestAfterVariablesReachACheck(t *testing.T) {
	t.Parallel()
	p := afterProject(t, afterProfileYAML)
	a := mustAfter(t, p, "feature")
	mustMove(t, p, coordinator, a.ID, "review")
	mustMove(t, p, coordinator, a.ID, "done")
	b := mustAfter(t, p, "feature")
	c := mustAfter(t, p, "feature", a.ID, b.ID)
	mustMove(t, p, coordinator, c.ID, "review")
	if got, want := checkRanEvent(t, p, c.ID).Output, "AFTER=T-1,T-2 REMAINING=T-2"; got != want {
		t.Errorf("check output = %q, want %q", got, want)
	}
}
