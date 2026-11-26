package board

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const stackProfileYAML = `
profile: stack
agents:
  developer: {model: sonnet}
task_types: {feature: delivery, chore: other}
triggers:
  merged: {probe: merged.sh}
workflows:
  delivery:
    statuses:
      new:     {category: todo,   owner: coordinator}
      working: {category: active, owner: coordinator}
      review:  {category: active, owner: human}
      done:    {category: done,   final: true}
      dropped: {category: done,   final: true}
    transitions:
      - {from: new, to: working, restrict: [coordinator, human], validate: [stacked_on: branched], actions: [branch.create]}
      - {from: working, to: review, restrict: [coordinator, human], validate: [{check: 'printf "ON=%s BRANCH=%s STATUS=%s BY=%s" "$ACS_STACKED_ON" "$ACS_STACKED_ON_BRANCH" "$ACS_STACKED_ON_STATUS" "$ACS_STACKED_BY"'}]}
      - {from: review, to: done, restrict: [coordinator, human], validate: [stacked_on: done]}
      - {from: review, to: done, on: merged, validate: [stacked_on: done]}
      - {from: new, to: dropped, restrict: human}
      - {from: review, to: dropped, restrict: human}
  other:
    statuses:
      new:  {category: todo, owner: coordinator}
      done: {category: done, final: true}
    transitions:
      - {from: new, to: done, restrict: human}
`

// stackProject makes a project with two git repositories, the default one
// and "other", and a profile that holds a stack with the two stacked_on
// validators.
func stackProject(t *testing.T) (p *Project, repo string) {
	t.Helper()
	gitEnv(t)
	base := t.TempDir()
	repo = repoGitCheckout(t, base, "default")
	otherRepo := repoGitCheckout(t, base, "other")
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "merged.sh"), []byte("#!/bin/sh\n[ -f \"$ACS_BOARD/merged-$ACS_TASK\" ]\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "agents"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "agents", "developer.md"), []byte("developer prose\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "profile.yaml")
	if err := os.WriteFile(path, []byte(stackProfileYAML), 0o644); err != nil {
		t.Fatal(err)
	}
	p, err := Init(t.TempDir(), Config{
		Name: "test", Prefix: "T", Profile: path, Checkpoint: CheckpointOff, Fixture: true,
		Workdir: repo, Worktrees: filepath.Join(base, "worktrees"),
		Repos: map[string]RepoConfig{"other": {Workdir: otherRepo, Worktrees: filepath.Join(base, "other-worktrees")}},
	}, noEnv)
	if err != nil {
		t.Fatal(err)
	}
	return p, repo
}

func mustStack(t *testing.T, p *Project, title, base string) *Task {
	t.Helper()
	task, err := p.CreateTask(human, NewTask{Title: title, Type: "feature", StackedOn: base})
	if err != nil {
		t.Fatal(err)
	}
	return task
}

func stackTask(t *testing.T, p *Project, id string) *Task {
	t.Helper()
	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	return s.Tasks[id]
}

func wantErr(t *testing.T, err error, want string) {
	t.Helper()
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("err = %v, want it to contain %q", err, want)
	}
}

func TestStackedOnIsValidatedOnCreateAndEdit(t *testing.T) {
	p, _ := stackProject(t)
	a := mustCreate(t, p, "a")
	b := mustStack(t, p, "b", a.ID)
	if got := stackTask(t, p, b.ID).StackedOn; got != a.ID {
		t.Fatalf("StackedOn = %q, want %q", got, a.ID)
	}

	_, err := p.CreateTask(human, NewTask{Title: "x", Type: "feature", StackedOn: "T-99"})
	wantErr(t, err, "T-99 does not exist")
	_, err = p.CreateTask(human, NewTask{Title: "x", Type: "chore", StackedOn: a.ID})
	wantErr(t, err, "stays in one workflow")
	_, err = p.CreateTask(human, NewTask{Title: "x", Type: "feature", StackedOn: a.ID, Labels: map[string]string{"repo": "other"}})
	wantErr(t, err, "stays in one repository")

	_, err = p.EditTask(human, Edit{ID: a.ID, SetStackedOn: true, StackedOn: a.ID})
	wantErr(t, err, "cannot be stacked on itself")
	_, err = p.EditTask(human, Edit{ID: a.ID, SetStackedOn: true, StackedOn: b.ID})
	wantErr(t, err, "a cycle: T-1 -> T-2 -> T-1")
	_, err = p.EditTask(human, Edit{ID: b.ID, SetStackedOn: true, StackedOn: "T-99"})
	wantErr(t, err, "T-99 does not exist")

	c := mustCreate(t, p, "c")
	_, err = p.EditTask(human, Edit{ID: c.ID, SetStackedOn: true, StackedOn: a.ID, Label: map[string]string{"repo": "other"}})
	wantErr(t, err, "stays in one repository")

	mustMove(t, p, human, c.ID, "dropped")
	d := mustCreate(t, p, "d")
	_, err = p.EditTask(human, Edit{ID: d.ID, SetStackedOn: true, StackedOn: c.ID})
	wantErr(t, err, "is already dropped")
	_, err = p.CreateTask(human, NewTask{Title: "x", Type: "feature", StackedOn: c.ID})
	wantErr(t, err, "is already dropped")

	if _, err := p.EditTask(human, Edit{ID: d.ID, SetStackedOn: true, StackedOn: a.ID}); err != nil {
		t.Fatal(err)
	}
	if _, err := p.EditTask(human, Edit{ID: d.ID, SetStackedOn: true}); err != nil {
		t.Fatal(err)
	}
	if got := stackTask(t, p, d.ID).StackedOn; got != "" {
		t.Errorf("StackedOn after unstack = %q", got)
	}
	var edits []TaskEditText
	for _, e := range stackTask(t, p, d.ID).Events {
		var ed TaskEdited
		if e.ShortType() == TypeTaskEdited && e.DecodeData(&ed) == nil && ed.StackedOn != nil {
			edits = append(edits, *ed.StackedOn)
		}
	}
	if len(edits) != 2 || edits[0] != (TaskEditText{From: "", To: a.ID}) || edits[1] != (TaskEditText{From: a.ID, To: ""}) {
		t.Errorf("task.edited stacked_on = %+v", edits)
	}
}

func TestStackedOnBranchedHoldsTheStartAndBranchStartsFromTheBase(t *testing.T) {
	p, repo := stackProject(t)
	a := mustCreate(t, p, "a")
	b := mustStack(t, p, "b", a.ID)

	_, err := p.MoveTask(coordinator, Move{ID: b.ID, To: "working"})
	wantErr(t, err, "base T-1 has no branch yet")

	mustMove(t, p, coordinator, a.ID, "working")
	aBranch := stackTask(t, p, a.ID).Branch
	if aBranch == "" {
		t.Fatal("a has no branch")
	}
	git(t, repo, "checkout", "-q", aBranch)
	if err := os.WriteFile(filepath.Join(repo, "a.txt"), []byte("a"), 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, repo, "add", "a.txt")
	git(t, repo, "commit", "-q", "-m", "a work")
	git(t, repo, "checkout", "-q", "main")
	aTip := git(t, repo, "rev-parse", aBranch)

	mustMove(t, p, coordinator, b.ID, "working")
	bt := stackTask(t, p, b.ID)
	if got := git(t, repo, "rev-parse", bt.Branch); got != aTip {
		t.Errorf("b's branch is at %s, want the tip of a's branch %s", got, aTip)
	}
	var note string
	for _, e := range bt.Events {
		var d ActionRan
		if e.ShortType() == TypeActionRan && e.DecodeData(&d) == nil && d.Action == "branch.create" {
			note = d.Note
		}
	}
	if note != "from "+aBranch {
		t.Errorf("action.ran note = %q, want %q", note, "from "+aBranch)
	}

	// With the base on origin, the branch starts from origin's tip.
	git(t, repo, "push", "-q", "origin", aBranch)
	git(t, repo, "checkout", "-q", aBranch)
	if err := os.WriteFile(filepath.Join(repo, "a2.txt"), []byte("a2"), 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, repo, "add", "a2.txt")
	git(t, repo, "commit", "-q", "-m", "a more")
	git(t, repo, "push", "-q", "origin", aBranch)
	originTip := git(t, repo, "rev-parse", aBranch)
	git(t, repo, "checkout", "-q", "main")
	git(t, repo, "reset", "-q", "--hard", "main")
	git(t, repo, "branch", "-f", aBranch, aTip)
	c := mustStack(t, p, "c", a.ID)
	mustMove(t, p, coordinator, c.ID, "working")
	if got := git(t, repo, "rev-parse", stackTask(t, p, c.ID).Branch); got != originTip {
		t.Errorf("c's branch is at %s, want origin's tip of a's branch %s", got, originTip)
	}
}

func TestStackedOnDoneHoldsTheMoveIntoDoneAndTheBaseEndsWithANote(t *testing.T) {
	p, _ := stackProject(t)
	a := mustCreate(t, p, "a")
	b := mustStack(t, p, "b", a.ID)
	mustMove(t, p, coordinator, a.ID, "working")
	mustMove(t, p, coordinator, b.ID, "working")
	mustMove(t, p, coordinator, b.ID, "review")
	mustMove(t, p, coordinator, a.ID, "review")

	_, err := p.MoveTask(coordinator, Move{ID: b.ID, To: "done"})
	wantErr(t, err, "base T-1 is not done")

	mustMove(t, p, coordinator, a.ID, "done")
	notes := 0
	for _, e := range stackTask(t, p, b.ID).Events {
		var d TaskNoted
		if e.ShortType() == TypeTaskNoted && e.DecodeData(&d) == nil && d.Text == "base T-1 reached done" && e.Actor == "system" {
			notes++
		}
	}
	if notes != 1 {
		t.Errorf("system notes on b = %d, want 1", notes)
	}
	mustMove(t, p, coordinator, b.ID, "done")
}

func TestStackedOnDoneHoldsATriggeredMove(t *testing.T) {
	p, _ := stackProject(t)
	a := mustCreate(t, p, "a")
	b := mustStack(t, p, "b", a.ID)
	for _, id := range []string{a.ID, b.ID} {
		mustMove(t, p, coordinator, id, "working")
		mustMove(t, p, coordinator, id, "review")
	}
	touch := func(id string) {
		if err := os.WriteFile(filepath.Join(p.Root, "merged-"+id), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}

	touch(b.ID)
	res, err := p.Poll()
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Moved) != 0 || len(res.Errors) != 1 || !strings.Contains(res.Errors[0].Error(), "base T-1 is not done") {
		t.Fatalf("poll 1: moved %+v, errors %v", res.Moved, res.Errors)
	}
	if got := stackTask(t, p, b.ID).Status; got != "review" {
		t.Fatalf("b is in %s, want review", got)
	}

	touch(a.ID)
	res, err = p.Poll()
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Errors) != 0 || len(res.Moved) != 2 {
		t.Fatalf("poll 2: moved %+v, errors %v", res.Moved, res.Errors)
	}
	if got := stackTask(t, p, b.ID).Status; got != "done" {
		t.Errorf("b is in %s, want done", got)
	}
}

func TestStackVariablesReachACheck(t *testing.T) {
	p, _ := stackProject(t)
	a := mustCreate(t, p, "a")
	b := mustStack(t, p, "b", a.ID)
	mustMove(t, p, coordinator, a.ID, "working")
	aBranch := stackTask(t, p, a.ID).Branch
	mustMove(t, p, coordinator, b.ID, "working")

	mustMove(t, p, coordinator, b.ID, "review")
	want := "ON=T-1 BRANCH=" + aBranch + " STATUS=working BY="
	if got := checkRanEvent(t, p, b.ID).Output; got != want {
		t.Errorf("b's check output = %q, want %q", got, want)
	}
	mustMove(t, p, coordinator, a.ID, "review")
	if got := checkRanEvent(t, p, a.ID).Output; got != "ON= BRANCH= STATUS= BY=T-2" {
		t.Errorf("a's check output = %q", got)
	}
}

func branchCreateNote(t *testing.T, p *Project, id string) string {
	t.Helper()
	for _, e := range stackTask(t, p, id).Events {
		var d ActionRan
		if e.ShortType() == TypeActionRan && e.DecodeData(&d) == nil && d.Action == "branch.create" {
			return d.Note
		}
	}
	return ""
}

func TestBranchCreateWalksTheStackPastBasesWhoseBranchIsGone(t *testing.T) {
	p, repo := stackProject(t)
	a := mustCreate(t, p, "a")
	b := mustStack(t, p, "b", a.ID)
	c := mustStack(t, p, "c", b.ID)
	mustMove(t, p, coordinator, a.ID, "working")
	aBranch := stackTask(t, p, a.ID).Branch
	git(t, repo, "checkout", "-q", aBranch)
	if err := os.WriteFile(filepath.Join(repo, "a.txt"), []byte("a"), 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, repo, "add", "a.txt")
	git(t, repo, "commit", "-q", "-m", "a work")
	git(t, repo, "checkout", "-q", "main")
	mustMove(t, p, coordinator, b.ID, "working")
	bBranch := stackTask(t, p, b.ID).Branch
	git(t, repo, "branch", "-D", bBranch)

	mustMove(t, p, coordinator, c.ID, "working")
	if got, want := git(t, repo, "rev-parse", stackTask(t, p, c.ID).Branch), git(t, repo, "rev-parse", aBranch); got != want {
		t.Errorf("c's branch is at %s, want the tip of %s: %s", got, aBranch, want)
	}
	if got, want := branchCreateNote(t, p, c.ID), "from "+aBranch+": the branch of "+b.ID+" is gone"; got != want {
		t.Errorf("note = %q, want %q", got, want)
	}
	if got := stackTask(t, p, c.ID).BranchFrom; got != aBranch {
		t.Errorf("c's BranchFrom = %q, want %q", got, aBranch)
	}
	if got := stackTask(t, p, a.ID).BranchFrom; got != "" {
		t.Errorf("a is not stacked, BranchFrom = %q, want none", got)
	}
}

func TestStackedOnBranchIsTheBranchTheTaskStartedFrom(t *testing.T) {
	p, repo := stackProject(t)
	a := mustCreate(t, p, "a")
	b := mustStack(t, p, "b", a.ID)
	c := mustStack(t, p, "c", b.ID)
	mustMove(t, p, coordinator, a.ID, "working")
	aBranch := stackTask(t, p, a.ID).Branch
	mustMove(t, p, coordinator, b.ID, "working")
	git(t, repo, "branch", "-D", stackTask(t, p, b.ID).Branch)
	mustMove(t, p, coordinator, c.ID, "working")

	env := strings.Join(p.stackEnv(stackTask(t, p, c.ID)), "\n")
	if want := "ACS_STACKED_ON_BRANCH=" + aBranch; !strings.Contains(env, want) {
		t.Errorf("env = %q, want %q", env, want)
	}

	bTask := stackTask(t, p, b.ID)
	cOld := *stackTask(t, p, c.ID)
	cOld.BranchFrom = ""
	env = strings.Join(p.stackEnv(&cOld), "\n")
	if want := "ACS_STACKED_ON_BRANCH=" + bTask.Branch; !strings.Contains(env, want) {
		t.Errorf("env without a recorded start = %q, want %q", env, want)
	}
}

func TestStackedOnBranchIsTheBaseBranchWhenTheBaseIsDone(t *testing.T) {
	p, repo := stackProject(t)
	a := mustCreate(t, p, "a")
	b := mustStack(t, p, "b", a.ID)
	c := mustStack(t, p, "c", b.ID)
	mustMove(t, p, coordinator, a.ID, "working")
	mustMove(t, p, coordinator, b.ID, "working")
	bBranch := stackTask(t, p, b.ID).Branch
	git(t, repo, "branch", "-D", bBranch)
	mustMove(t, p, coordinator, c.ID, "working")
	cTask := stackTask(t, p, c.ID)
	if cTask.BranchFrom == bBranch || cTask.BranchFrom == "" {
		t.Fatalf("c started from %q, want a branch other than %q", cTask.BranchFrom, bBranch)
	}

	for _, id := range []string{a.ID, b.ID} {
		mustMove(t, p, coordinator, id, "review")
		mustMove(t, p, coordinator, id, "done")
	}
	want := "ACS_STACKED_ON_BRANCH=" + bBranch
	if env := strings.Join(p.stackEnv(stackTask(t, p, c.ID)), "\n"); !strings.Contains(env, want) {
		t.Errorf("env = %q, want %q", env, want)
	}
	plan, err := p.planTaskSession(stackTask(t, p, c.ID), "developer", t.TempDir(), "")
	if err != nil {
		t.Fatal(err)
	}
	if got := plan.Env["ACS_STACKED_ON_BRANCH"]; got != bBranch {
		t.Errorf("session's ACS_STACKED_ON_BRANCH = %q, want %q", got, bBranch)
	}
}

func TestWorktreeRemoveClearsBranchFrom(t *testing.T) {
	task := &Task{Branch: "b", BranchFrom: "a"}
	applyActionResult(task, ActionRan{ClearBranch: true})
	if task.Branch != "" || task.BranchFrom != "" {
		t.Errorf("branch = %q from %q, want both cleared", task.Branch, task.BranchFrom)
	}
}

func TestBranchCreateFallsBackToTheDefaultBranchWhenNoBaseBranchExists(t *testing.T) {
	p, repo := stackProject(t)
	a := mustCreate(t, p, "a")
	b := mustStack(t, p, "b", a.ID)
	mustMove(t, p, coordinator, a.ID, "working")
	git(t, repo, "branch", "-D", stackTask(t, p, a.ID).Branch)

	mustMove(t, p, coordinator, b.ID, "working")
	if got, want := git(t, repo, "rev-parse", stackTask(t, p, b.ID).Branch), git(t, repo, "rev-parse", "origin/main"); got != want {
		t.Errorf("b's branch is at %s, want origin/main %s", got, want)
	}
	if got, want := branchCreateNote(t, p, b.ID), "from main: the branch of "+a.ID+" is gone"; got != want {
		t.Errorf("note = %q, want %q", got, want)
	}
	if got := stackTask(t, p, b.ID).BranchFrom; got != "main" {
		t.Errorf("b's BranchFrom = %q, want main", got)
	}
}

func TestStackedOnBranchedPassesForADoneBaseWithNoBranch(t *testing.T) {
	p, _ := stackProject(t)
	task := &Task{ID: "T-2", StackedOn: "T-1"}
	for _, tc := range []struct {
		status  string
		wantErr bool
	}{{"done", false}, {"working", true}} {
		s := &State{Tasks: map[string]*Task{
			"T-1": {ID: "T-1", Workflow: "delivery", Status: tc.status},
			"T-2": task,
		}}
		err := p.checkStackedOn(s, task, "branched")
		if (err != nil) != tc.wantErr {
			t.Errorf("base in %s: err = %v, want error %v", tc.status, err, tc.wantErr)
		}
	}
}

func TestBranchCreateKeepsTheRemoteRefOfATaskThatIsNotDone(t *testing.T) {
	p, repo := stackProject(t)
	open := mustCreate(t, p, "open")
	closed := mustCreate(t, p, "closed")
	mustMove(t, p, coordinator, open.ID, "working")
	mustMove(t, p, coordinator, closed.ID, "working")
	openBranch := stackTask(t, p, open.ID).Branch
	closedBranch := stackTask(t, p, closed.ID).Branch
	git(t, repo, "push", "-q", "origin", openBranch, closedBranch)
	mustMove(t, p, coordinator, open.ID, "review")
	mustMove(t, p, coordinator, closed.ID, "review")
	mustMove(t, p, coordinator, closed.ID, "done")
	remote := git(t, repo, "remote", "get-url", "origin")
	git(t, repo, "--git-dir", remote, "branch", "-q", "-D", openBranch)
	git(t, repo, "--git-dir", remote, "branch", "-q", "-D", closedBranch)

	next := mustCreate(t, p, "next")
	mustMove(t, p, coordinator, next.ID, "working")

	if out := git(t, repo, "branch", "-r", "--list", "origin/"+openBranch); strings.TrimSpace(out) == "" {
		t.Errorf("the ref of a task in review was pruned")
	}
	if out := git(t, repo, "branch", "-r", "--list", "origin/"+closedBranch); strings.TrimSpace(out) != "" {
		t.Errorf("the ref of a task in done was kept: %q", out)
	}
	want := "kept origin/" + openBranch + " (" + open.ID + " is in review)"
	if got := branchCreateNote(t, p, next.ID); got != want {
		t.Errorf("note = %q, want %q", got, want)
	}
}

func TestBranchCreateStartsAStackedTaskFromTheLocalBranchWhenTheKeptRefIsStale(t *testing.T) {
	p, repo := stackProject(t)
	base := mustCreate(t, p, "base")
	mustMove(t, p, coordinator, base.ID, "working")
	baseBranch := stackTask(t, p, base.ID).Branch
	git(t, repo, "checkout", "-q", baseBranch)
	if err := os.WriteFile(filepath.Join(repo, "b.txt"), []byte("b"), 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, repo, "add", "b.txt")
	git(t, repo, "commit", "-q", "-m", "base work")
	git(t, repo, "push", "-q", "origin", baseBranch)
	git(t, repo, "checkout", "-q", "main")
	mustMove(t, p, coordinator, base.ID, "review")
	git(t, repo, "--git-dir", git(t, repo, "remote", "get-url", "origin"), "branch", "-q", "-D", baseBranch)
	git(t, repo, "update-ref", "refs/remotes/origin/"+baseBranch, "main")

	top := mustStack(t, p, "top", base.ID)
	mustMove(t, p, coordinator, top.ID, "working")

	if got, want := git(t, repo, "rev-parse", stackTask(t, p, top.ID).Branch), git(t, repo, "rev-parse", baseBranch); got != want {
		t.Errorf("top's branch is at %s, want the local tip of %s: %s", got, baseBranch, want)
	}
}
