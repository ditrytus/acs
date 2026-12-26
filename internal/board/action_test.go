package board

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ditrytus/acs/internal/eventlog"
)

// actionProfileYAML is a small workflow with a transition that makes the
// task's branch and worktree ("new" to "started"), a later one guarded by a
// check ("started" to "done"), so a test can see that the check runs in the
// workdir that worktree.create made, one that removes them again ("started"
// to "closed"), and a plain transition away from "new" ("new" to
// "elsewhere") that a test uses to move a task without running the actions
// again.
const actionProfileYAML = `
profile: action
task_types: {feature: delivery}
workflows:
  delivery:
    statuses:
      new:       {category: todo,   owner: coordinator}
      started:   {category: active, owner: coordinator}
      elsewhere: {category: todo,   owner: coordinator}
      closed:    {category: done,   final: true}
      done:      {category: done,   final: true}
    transitions:
      - {from: new, to: started, restrict: [coordinator, human], actions: [branch.create, worktree.create]}
      - {from: new, to: elsewhere, restrict: [coordinator, human]}
      - {from: started, to: done, restrict: [coordinator, human], validate: [check: true]}
      - {from: started, to: closed, restrict: [coordinator, human], actions: [worktree.remove]}
`

// actionProject makes a project whose workdir is a git repository with a
// local bare remote: the setting the two actions need to do their real
// work. worktrees is a temporary directory beside it.
func actionProject(t *testing.T) (p *Project, repo string) {
	t.Helper()
	base := t.TempDir()
	remote := filepath.Join(base, "remote.git")
	repo = filepath.Join(base, "repo")
	git(t, base, "init", "-q", "--bare", "-b", "main", remote)
	git(t, base, "init", "-q", "-b", "main", repo)
	git(t, repo, "remote", "add", "origin", remote)
	if err := os.WriteFile(filepath.Join(repo, "f"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, repo, "add", "f")
	git(t, repo, "commit", "-q", "-m", "init")
	git(t, repo, "push", "-q", "origin", "main")

	path := filepath.Join(t.TempDir(), "profile.yaml")
	if err := os.WriteFile(path, []byte(actionProfileYAML), 0o644); err != nil {
		t.Fatal(err)
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		t.Fatal(err)
	}
	p, err = Init(t.TempDir(), Config{
		Name: "test", Prefix: "T", Profile: abs, Checkpoint: CheckpointOff, Fixture: true,
		Workdir: repo, Worktrees: filepath.Join(base, "worktrees"),
	}, noEnv)
	if err != nil {
		t.Fatal(err)
	}
	return p, repo
}

func TestActionsMakeTheBranchAndTheWorktree(t *testing.T) {
	t.Parallel()
	p, repo := actionProject(t)
	task := mustCreate(t, p, "write the parser")

	moved, err := p.MoveTask(coordinator, Move{ID: task.ID, To: "started"})
	if err != nil {
		t.Fatal(err)
	}
	if moved.Branch != "t-"+strings.TrimPrefix(task.ID, "T-")+"-write-the-parser" {
		t.Errorf("Branch = %q", moved.Branch)
	}
	wantWorkdir, err := filepath.EvalSymlinks(filepath.Join(p.WorktreesDir(), task.ID))
	if err != nil {
		t.Fatal(err)
	}
	if moved.Workdir != wantWorkdir {
		t.Errorf("Workdir = %q, want %q", moved.Workdir, wantWorkdir)
	}
	if info, err := os.Stat(filepath.Join(moved.Workdir, "f")); err != nil || info.IsDir() {
		t.Errorf("the worktree does not check out the repository: %v", err)
	}
	branchOut := git(t, repo, "branch", "--list", moved.Branch)
	if !strings.Contains(branchOut, moved.Branch) {
		t.Errorf("branch --list = %q, want it to contain %q", branchOut, moved.Branch)
	}

	// Events are check.ran-shaped: action.ran before the move, with pass and
	// the data the task folds onto itself.
	var sawBranch, sawWorktree, sawMove bool
	for i, e := range moved.events {
		switch e.ShortType() {
		case TypeActionRan:
			var d ActionRan
			if err := e.DecodeData(&d); err != nil {
				t.Fatal(err)
			}
			if !d.Pass {
				t.Errorf("action %s did not pass: %+v", d.Action, d)
			}
			if d.Action == "branch.create" {
				sawBranch = true
			}
			if d.Action == "worktree.create" {
				sawWorktree = true
			}
		case TypeTaskMoved:
			sawMove = true
			if sawMove && i != len(moved.events)-1 {
				t.Error("task.moved must be the last event")
			}
		}
	}
	if !sawBranch || !sawWorktree {
		t.Errorf("missing action.ran events: branch=%v worktree=%v", sawBranch, sawWorktree)
	}

	// A second run of the same actions is idempotent: it passes, and it
	// changes nothing (acceptance criterion 1).
	cands := p.Profile.Workflows["delivery"].ManualFrom("new", "started")
	if len(cands) != 1 {
		t.Fatalf("no new -> started transition: %+v", cands)
	}
	tr := cands[0]
	ran, _, failed, err := p.runActions(coordinator, moved, tr, nil)
	if err != nil || failed != nil {
		t.Fatalf("second run: ran=%+v failed=%+v err=%v", ran, failed, err)
	}
	for _, r := range ran {
		if !r.Pass {
			t.Errorf("action %s did not pass on the second run: %+v", r.Action, r)
		}
	}
	if ran[0].Branch != moved.Branch {
		t.Errorf("branch.create changed the branch: %s -> %s", moved.Branch, ran[0].Branch)
	}
	if ran[1].Workdir != moved.Workdir {
		t.Errorf("worktree.create changed the workdir: %s -> %s", moved.Workdir, ran[1].Workdir)
	}
	if n := strings.Count(git(t, repo, "branch", "--list", branchPattern(task.ID)), "\n") + 1; n != 1 {
		t.Errorf("the second run made another branch: %q", git(t, repo, "branch", "--list", branchPattern(task.ID)))
	}
}

func TestActionFailureRefusesTheMoveAndRecordsTheError(t *testing.T) {
	t.Parallel()
	workdir := t.TempDir()
	git(t, workdir, "init", "-q", "-b", "main") // no origin remote

	path := filepath.Join(t.TempDir(), "profile.yaml")
	if err := os.WriteFile(path, []byte(actionProfileYAML), 0o644); err != nil {
		t.Fatal(err)
	}
	abs, _ := filepath.Abs(path)
	p, err := Init(t.TempDir(), Config{Name: "test", Prefix: "T", Profile: abs, Checkpoint: CheckpointOff, Workdir: workdir, Fixture: true}, noEnv)
	if err != nil {
		t.Fatal(err)
	}
	task := mustCreate(t, p, "work")

	_, err = p.MoveTask(coordinator, Move{ID: task.ID, To: "started"})
	if err == nil || !strings.Contains(err.Error(), `action "branch.create" failed`) {
		t.Fatalf("err = %v, want the branch.create action to fail", err)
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
	for _, e := range tt.events {
		if e.ShortType() == TypeTaskMoved {
			t.Error("no move event must be written when an action fails")
		}
		if e.ShortType() == TypeActionRan {
			found = true
			var d ActionRan
			if err := e.DecodeData(&d); err != nil {
				t.Fatal(err)
			}
			if d.Pass || d.Error == "" {
				t.Errorf("action.ran = %+v, want it to fail with an error", d)
			}
		}
	}
	if !found {
		t.Error("no action.ran event was written")
	}
	if tt.Workdir != "" || tt.Branch != "" {
		t.Errorf("a failed action must not set Workdir or Branch: %+v", tt)
	}
}

// heldActionProject returns a project whose actions wait until release is
// called. started returns when an action runs. An action that is not released
// within [hangLimit] fails the test.
func heldActionProject(t *testing.T) (p *Project, started, release func()) {
	t.Helper()
	p, _ = actionProject(t)
	runs, released := make(chan struct{}), make(chan struct{})
	ran := sync.OnceFunc(func() { close(runs) })
	release = sync.OnceFunc(func() { close(released) })
	p.onAction = func() {
		ran()
		select {
		case <-released:
		case <-time.After(hangLimit):
			t.Error("the action was not released: the test's step waited for the action")
			release()
		}
	}
	started = func() {
		t.Helper()
		select {
		case <-runs:
		case <-time.After(hangLimit):
			t.Fatal("no action ran")
		}
	}
	return p, started, release
}

func TestActionsDoNotHoldTheLogLockWhileTheyRun(t *testing.T) {
	t.Parallel()
	p, started, release := heldActionProject(t)
	task := mustCreate(t, p, "work")

	moveDone := make(chan error, 1)
	go func() {
		_, err := p.MoveTask(coordinator, Move{ID: task.ID, To: "started"})
		moveDone <- err
	}()
	started()

	if err := p.NoteTask(coordinator, task.ID, "still free"); err != nil {
		t.Fatal(err)
	}
	release()
	if err := <-moveDone; err != nil {
		t.Fatal(err)
	}
}

func TestActionsRefuseIfTheStatusChangesWhileTheyRun(t *testing.T) {
	t.Parallel()
	p, started, release := heldActionProject(t)
	task := mustCreate(t, p, "work")

	moveErr := make(chan error, 1)
	go func() {
		_, err := p.MoveTask(coordinator, Move{ID: task.ID, To: "started"})
		moveErr <- err
	}()
	started()
	mustMove(t, p, coordinator, task.ID, "elsewhere")
	release()

	if err := <-moveErr; err == nil || !strings.Contains(err.Error(), "while a check or an action ran") {
		t.Errorf("err = %v, want a refusal because the status changed while the action ran", err)
	}
	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	tt := s.Tasks[task.ID]
	if tt.Status != "elsewhere" {
		t.Errorf("status = %s, want elsewhere", tt.Status)
	}
	for _, e := range tt.events {
		if e.ShortType() != TypeTaskMoved {
			continue
		}
		var d TaskMoved
		if err := e.DecodeData(&d); err != nil {
			t.Fatal(err)
		}
		if d.To == "started" {
			t.Error("no move event to started must be written")
		}
	}
}

func TestWorktreeCreateNeedsABranch(t *testing.T) {
	t.Parallel()
	p, _ := actionProject(t)
	task := &Task{ID: "T-9", Title: "orphan"}

	_, err := p.worktreeCreate(task)
	if err == nil || !strings.Contains(err.Error(), "no branch for T-9") {
		t.Errorf("err = %v, want a refusal naming the missing branch", err)
	}
}

// remoteBranch pushes a branch named name, one commit ahead of main, to the
// origin of repo, and removes the local copy, as a branch of someone else.
func remoteBranch(t *testing.T, repo, name string) {
	t.Helper()
	git(t, repo, "checkout", "-q", "-b", name)
	if err := os.WriteFile(filepath.Join(repo, "theirs"), []byte("y"), 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, repo, "add", "theirs")
	git(t, repo, "commit", "-q", "-m", "theirs")
	git(t, repo, "push", "-q", "origin", name)
	git(t, repo, "checkout", "-q", "main")
	git(t, repo, "branch", "-q", "-D", name)
}

func TestWorktreeCreateChecksOutTheBranchLinkAndRemoveDeletesOnlyTheLocalCopy(t *testing.T) {
	t.Parallel()
	p, repo := actionProject(t)
	remoteBranch(t, repo, "feature/theirs")
	task := &Task{ID: "T-9", Title: "review", Links: map[string]string{"branch": "feature/theirs"}}

	ran, err := p.worktreeCreate(task)
	if err != nil {
		t.Fatal(err)
	}
	if ran.Branch != "feature/theirs" || ran.Workdir == "" {
		t.Fatalf("ran = %+v, want the workdir and the branch of the link", ran)
	}
	if up := git(t, ran.Workdir, "rev-parse", "--abbrev-ref", "feature/theirs@{upstream}"); strings.TrimSpace(up) != "origin/feature/theirs" {
		t.Errorf("upstream = %q, want origin/feature/theirs", up)
	}

	task.Workdir, task.Branch = ran.Workdir, ran.Branch
	if _, _, err := p.worktreeRemove(Actor{}, task); err != nil {
		t.Fatal(err)
	}
	if out := git(t, repo, "branch", "--list", "feature/theirs"); out != "" {
		t.Errorf("local branch = %q, want it deleted", out)
	}
	if out := git(t, repo, "ls-remote", "--heads", "origin", "feature/theirs"); out == "" {
		t.Error("the remote branch is gone")
	}
}

func TestWorktreeRemoveRefusesALinkedBranchWithALocalCommit(t *testing.T) {
	t.Parallel()
	p, repo := actionProject(t)
	remoteBranch(t, repo, "feature/theirs")
	task := &Task{ID: "T-9", Title: "review", Links: map[string]string{"branch": "feature/theirs"}}
	ran, err := p.worktreeCreate(task)
	if err != nil {
		t.Fatal(err)
	}
	task.Workdir, task.Branch = ran.Workdir, ran.Branch
	if err := os.WriteFile(filepath.Join(task.Workdir, "mine"), []byte("z"), 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, task.Workdir, "add", "mine")
	git(t, task.Workdir, "commit", "-q", "-m", "mine")

	_, _, err = p.worktreeRemove(Actor{}, task)
	if err == nil || !strings.Contains(err.Error(), "1 commit(s) that are not on origin") {
		t.Errorf("err = %v, want a refusal naming the local commit", err)
	}
}

func TestWorktreeCreateFollowsAForcePushedBranchLink(t *testing.T) {
	t.Parallel()
	p, repo := actionProject(t)
	remoteBranch(t, repo, "feature/theirs")
	git(t, repo, "fetch", "-q", "origin")

	other := filepath.Join(t.TempDir(), "other")
	git(t, filepath.Dir(other), "clone", "-q", git(t, repo, "remote", "get-url", "origin"), other)
	git(t, other, "checkout", "-q", "feature/theirs")
	git(t, other, "commit", "-q", "--amend", "-m", "rewritten")
	git(t, other, "push", "-q", "-f", "origin", "feature/theirs")
	want := strings.TrimSpace(git(t, other, "rev-parse", "HEAD"))

	task := &Task{ID: "T-9", Title: "review", Links: map[string]string{"branch": "feature/theirs"}}
	ran, err := p.worktreeCreate(task)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(git(t, ran.Workdir, "rev-parse", "HEAD")); got != want {
		t.Errorf("HEAD = %s, want the force-pushed commit %s", got, want)
	}
}

func TestWorktreeCreateRefusesABranchLinkThatIsNotOnOrigin(t *testing.T) {
	t.Parallel()
	p, _ := actionProject(t)
	task := &Task{ID: "T-9", Title: "lost", Links: map[string]string{"branch": "feature/nowhere"}}

	_, err := p.worktreeCreate(task)
	if err == nil || !strings.Contains(err.Error(), "feature/nowhere") {
		t.Errorf("err = %v, want git's message naming the branch", err)
	}
}

func TestWorktreeCreateUsesTheTaskBranchOverTheBranchLink(t *testing.T) {
	t.Parallel()
	p, _ := actionProject(t)
	task := startedTask(t, p)
	other := &Task{ID: task.ID, Title: task.Title, Links: map[string]string{"branch": "feature/theirs"}}

	ran, err := p.worktreeCreate(other)
	if err != nil {
		t.Fatal(err)
	}
	if ran.Workdir != task.Workdir {
		t.Errorf("Workdir = %s, want the task's own worktree %s", ran.Workdir, task.Workdir)
	}
	if ran.Branch != "" || !strings.Contains(ran.Note, "ignored") {
		t.Errorf("ran = %+v, want the task's branch kept and a note naming the ignored link", ran)
	}
}

// startedTask creates a task in p and moves it to "started", which makes its
// branch and its worktree: the setting the worktree.remove tests need.
func startedTask(t *testing.T, p *Project) *Task {
	t.Helper()
	task := mustCreate(t, p, "work")
	moved, err := p.MoveTask(coordinator, Move{ID: task.ID, To: "started"})
	if err != nil {
		t.Fatal(err)
	}
	return moved
}

func TestWorktreeRemoveRemovesACleanPushedWorktreeAndBranch(t *testing.T) {
	t.Parallel()
	p, repo := actionProject(t)
	task := startedTask(t, p)
	git(t, repo, "push", "-u", "-q", "origin", task.Branch)

	ran, extra, err := p.worktreeRemove(Actor{}, task)
	if err != nil {
		t.Fatal(err)
	}
	if extra != nil {
		t.Errorf("extra = %+v, want none", extra)
	}
	if !ran.ClearWorkdir || !ran.ClearBranch {
		t.Errorf("ran = %+v, want both Clear fields set", ran)
	}
	if _, err := os.Stat(task.Workdir); !os.IsNotExist(err) {
		t.Errorf("the worktree directory still exists: %v", err)
	}
	if out := git(t, repo, "branch", "--list", task.Branch); out != "" {
		t.Errorf("branch --list = %q, want the branch deleted", out)
	}

	// A second run, on the now-stale task value, is idempotent: it still
	// passes, even though the worktree and the branch are already gone
	// (acceptance criterion 2).
	ran2, _, err := p.worktreeRemove(Actor{}, task)
	if err != nil {
		t.Fatalf("second run: %v", err)
	}
	if !ran2.ClearWorkdir || !ran2.ClearBranch {
		t.Errorf("second run: ran = %+v, want both Clear fields set", ran2)
	}
}

func TestWorktreeRemoveRefusesADirtyWorktree(t *testing.T) {
	t.Parallel()
	p, repo := actionProject(t)
	task := startedTask(t, p)
	git(t, repo, "push", "-u", "-q", "origin", task.Branch)
	if err := os.WriteFile(filepath.Join(task.Workdir, "untracked"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	if _, _, err := p.worktreeRemove(Actor{}, task); err == nil || !strings.Contains(err.Error(), "uncommitted or untracked") {
		t.Errorf("err = %v, want a refusal naming uncommitted or untracked files", err)
	}
	if _, err := os.Stat(task.Workdir); err != nil {
		t.Errorf("a refused removal must leave the worktree in place: %v", err)
	}
	if out := git(t, repo, "branch", "--list", task.Branch); !strings.Contains(out, task.Branch) {
		t.Errorf("a refused removal must leave the branch in place: %q", out)
	}
}

func TestWorktreeRemoveRemovesAnUnpushedBranchWithNoOwnCommits(t *testing.T) {
	t.Parallel()
	p, repo := actionProject(t)
	task := startedTask(t, p)

	ran, _, err := p.worktreeRemove(Actor{}, task)
	if err != nil {
		t.Fatal(err)
	}
	if !ran.ClearWorkdir || !ran.ClearBranch || !strings.Contains(ran.Note, "on origin/main; origin/"+task.Branch+" is gone") {
		t.Errorf("ran = %+v, want the worktree and branch removed with a note that the tip is on origin/main", ran)
	}
	if out := git(t, repo, "branch", "--list", task.Branch); strings.TrimSpace(out) != "" {
		t.Errorf("branch still there: %q", out)
	}
}

func TestWorktreeRemoveRefusesAnUnpushedBranchWithOwnCommits(t *testing.T) {
	t.Parallel()
	p, _ := actionProject(t)
	task := startedTask(t, p)
	if err := os.WriteFile(filepath.Join(task.Workdir, "g"), []byte("y"), 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, task.Workdir, "add", "g")
	git(t, task.Workdir, "commit", "-q", "-m", "own work")

	_, _, err := p.worktreeRemove(Actor{}, task)
	if err == nil || !strings.Contains(err.Error(), "1 commit(s) that are not on origin") || !strings.Contains(err.Error(), "origin/main") {
		t.Errorf("err = %v, want a refusal naming the commit count and origin/main", err)
	}
}

func TestCheckDirFallsBackWhenWorkdirIsGone(t *testing.T) {
	t.Parallel()
	p, _ := actionProject(t)
	task := startedTask(t, p)
	if err := os.RemoveAll(task.Workdir); err != nil {
		t.Fatal(err)
	}
	dir, err := p.checkDir(task)
	if err != nil {
		t.Fatal(err)
	}
	if dir == task.Workdir {
		t.Errorf("checkDir = %s, want the repository workdir instead of the deleted one", dir)
	}
}

func TestWorktreeRemoveRefusesUnpushedCommits(t *testing.T) {
	t.Parallel()
	p, repo := actionProject(t)
	task := startedTask(t, p)
	git(t, repo, "push", "-u", "-q", "origin", task.Branch)
	if err := os.WriteFile(filepath.Join(task.Workdir, "g"), []byte("y"), 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, task.Workdir, "add", "g")
	git(t, task.Workdir, "commit", "-q", "-m", "more work")

	if _, _, err := p.worktreeRemove(Actor{}, task); err == nil || !strings.Contains(err.Error(), "1 commit(s) that are not on origin") {
		t.Errorf("err = %v, want a refusal naming the unpushed commit", err)
	}
}

func TestWorktreeRemovePassesWithNoWorkdir(t *testing.T) {
	t.Parallel()
	p, _ := actionProject(t)
	ran, extra, err := p.worktreeRemove(Actor{}, &Task{ID: "T-9"})
	if err != nil || extra != nil || ran != (ActionRan{}) {
		t.Errorf("ran=%+v extra=%+v err=%v, want a no-op pass", ran, extra, err)
	}
}

func TestWorktreeRemoveThroughMoveTaskClearsWorkdirAndBranch(t *testing.T) {
	t.Parallel()
	p, repo := actionProject(t)
	task := startedTask(t, p)
	git(t, repo, "push", "-u", "-q", "origin", task.Branch)

	moved, err := p.MoveTask(coordinator, Move{ID: task.ID, To: "closed"})
	if err != nil {
		t.Fatal(err)
	}
	if moved.Workdir != "" || moved.Branch != "" {
		t.Errorf("Workdir = %q, Branch = %q, want both cleared", moved.Workdir, moved.Branch)
	}
}

// closeProfileYAML is a small workflow whose only transition, restricted to
// deployer or human, runs agents.close: the setting the agents.close tests
// need. Its initial status is "rollout", so mustCreate puts a task there
// directly.
const closeProfileYAML = `
profile: close
agents:
  deployer: {model: ""}
task_types: {feature: delivery}
workflows:
  delivery:
    statuses:
      rollout: {category: active, owner: deployer}
      done:    {category: done,   final: true}
    transitions:
      - {from: rollout, to: done, restrict: [deployer, human], actions: [agents.close]}
`

func closeProject(t *testing.T) *Project {
	t.Helper()
	path := filepath.Join(t.TempDir(), "profile.yaml")
	if err := os.WriteFile(path, []byte(closeProfileYAML), 0o644); err != nil {
		t.Fatal(err)
	}
	return newProject(t, path)
}

// recordTestSession appends a session.spawned event directly, standing in
// for a real [Project.Spawn] against a real backend.
func recordTestSession(t *testing.T, p *Project, taskID, agent, name, backend, ref string) {
	t.Helper()
	if err := p.recordSessionSpawned(Actor{Name: agent}, taskID, SpawnPlan{Agent: agent, SessionName: name}, SpawnResult{Backend: backend, Ref: ref}); err != nil {
		t.Fatal(err)
	}
}

func TestAgentsCloseClosesEachSessionExceptTheCallers(t *testing.T) {
	t.Parallel()
	p := closeProject(t)
	task := mustCreate(t, p, "work")
	recordTestSession(t, p, task.ID, "developer", "n-dev", "fake", "ref-dev")
	recordTestSession(t, p, task.ID, "deployer", "n-deploy", "fake", "ref-deploy")

	fb := &fakeBackend{name: "fake", closeResult: CloseClosed}
	p.backendByName = func(name string) (Backend, error) {
		if name != "fake" {
			t.Fatalf("resolveBackend asked for %q, want %q", name, "fake")
		}
		return fb, nil
	}

	moved, err := p.MoveTask(Actor{Name: "deployer", Session: "sess-deploy"}, Move{ID: task.ID, To: "done"})
	if err != nil {
		t.Fatal(err)
	}

	if fb.closeRef != "ref-dev" {
		t.Errorf("Close was called with ref %q, want the developer's session, not the caller's own", fb.closeRef)
	}
	if fb.closeTitle != sessionTitle(task.ID, "developer") {
		t.Errorf("Close was called with title %q, want %q", fb.closeTitle, sessionTitle(task.ID, "developer"))
	}

	var closedEvents []SessionClosed
	for _, e := range moved.events {
		if e.ShortType() != TypeSessionClosed {
			continue
		}
		var d SessionClosed
		if err := e.DecodeData(&d); err != nil {
			t.Fatal(err)
		}
		closedEvents = append(closedEvents, d)
	}
	if len(closedEvents) != 1 || closedEvents[0].Ref != "ref-dev" || closedEvents[0].Result != CloseClosed {
		t.Errorf("session.closed events = %+v, want exactly one, for ref-dev, closed", closedEvents)
	}

	for _, sess := range moved.Sessions {
		switch sess.Ref {
		case "ref-dev":
			if !sess.Closed || sess.Result != CloseClosed {
				t.Errorf("developer session = %+v, want closed", sess)
			}
		case "ref-deploy":
			if sess.Closed {
				t.Errorf("the caller's own session must not be closed: %+v", sess)
			}
		}
	}
}

func TestAgentsCloseRecordsGoneAndCannotClose(t *testing.T) {
	t.Parallel()
	p := closeProject(t)
	task := mustCreate(t, p, "work")
	recordTestSession(t, p, task.ID, "developer", "n1", "fake-gone", "ref-gone")
	recordTestSession(t, p, task.ID, "tester", "n2", "fake-cannot", "ref-cannot")

	backends := map[string]*fakeBackend{
		"fake-gone":   {name: "fake-gone", closeResult: CloseGone},
		"fake-cannot": {name: "fake-cannot", closeResult: CloseCannotClose},
	}
	p.backendByName = func(name string) (Backend, error) {
		b, ok := backends[name]
		if !ok {
			t.Fatalf("resolveBackend asked for unknown backend %q", name)
		}
		return b, nil
	}

	moved, err := p.MoveTask(Actor{Name: "deployer", Session: "sess"}, Move{ID: task.ID, To: "done"})
	if err != nil {
		t.Fatal(err)
	}

	results := map[string]string{}
	for _, e := range moved.events {
		if e.ShortType() != TypeSessionClosed {
			continue
		}
		var d SessionClosed
		if err := e.DecodeData(&d); err != nil {
			t.Fatal(err)
		}
		results[d.Ref] = d.Result
	}
	if results["ref-gone"] != CloseGone {
		t.Errorf("ref-gone result = %q, want %q", results["ref-gone"], CloseGone)
	}
	if results["ref-cannot"] != CloseCannotClose {
		t.Errorf("ref-cannot result = %q, want %q", results["ref-cannot"], CloseCannotClose)
	}

	var sawAction bool
	for _, e := range moved.events {
		if e.ShortType() != TypeActionRan {
			continue
		}
		var d ActionRan
		if err := e.DecodeData(&d); err != nil {
			t.Fatal(err)
		}
		if d.Action == "agents.close" {
			sawAction = true
			if !d.Pass {
				t.Errorf("agents.close did not pass: %+v", d)
			}
		}
	}
	if !sawAction {
		t.Error("no action.ran event for agents.close")
	}
}

func TestAgentsCloseSkipsAlreadyClosedSessions(t *testing.T) {
	t.Parallel()
	p := closeProject(t)
	fb := &fakeBackend{name: "fake", closeResult: CloseClosed}
	p.backendByName = func(string) (Backend, error) { return fb, nil }

	task := &Task{ID: "T-9", Sessions: []Session{{Agent: "developer", Backend: "fake", Ref: "ref-dev"}}}
	a := Actor{Name: "deployer", Session: "sess"}

	if _, extra, err := p.agentsClose(a, task); err != nil || len(extra) != 1 {
		t.Fatalf("first run: extra=%+v err=%v", extra, err)
	}
	if !fb.closeCalled {
		t.Fatal("Close was not called on the first run")
	}

	// Simulate the fold of the session.closed event the first run produced.
	task.Sessions[0].Closed, task.Sessions[0].Result = true, CloseClosed
	fb.closeCalled = false

	if _, extra, err := p.agentsClose(a, task); err != nil || len(extra) != 0 {
		t.Fatalf("second run: extra=%+v err=%v", extra, err)
	}
	if fb.closeCalled {
		t.Error("agents.close re-verified an already-closed session")
	}
}

func TestAgentsCloseRefusesOnABackendFailure(t *testing.T) {
	t.Parallel()
	p := closeProject(t)
	task := mustCreate(t, p, "work")
	recordTestSession(t, p, task.ID, "developer", "n1", "fake", "ref-dev")

	closeErr := errors.New("cmux: boom")
	fb := &fakeBackend{name: "fake", closeErr: closeErr}
	p.backendByName = func(string) (Backend, error) { return fb, nil }

	_, err := p.MoveTask(Actor{Name: "deployer", Session: "sess"}, Move{ID: task.ID, To: "done"})
	if err == nil || !strings.Contains(err.Error(), "boom") {
		t.Errorf("err = %v, want the backend's failure to refuse the move", err)
	}

	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	if s.Tasks[task.ID].Status != "rollout" {
		t.Errorf("status = %s, want rollout (unchanged)", s.Tasks[task.ID].Status)
	}
}

func TestSlugify(t *testing.T) {
	t.Parallel()
	cases := []struct{ title, want string }{
		{"Write the parser", "write-the-parser"},
		{"Fix bug #123: NPE in the parser!!!", "fix-bug-123-npe-in-the-parser"},
		{"Actions: the framework, branch.create and worktree.create, and the task workdir", "actions-the-framework-branch"},
	}
	for _, c := range cases {
		got := slugify(c.title)
		if got != c.want {
			t.Errorf("slugify(%q) = %q, want %q", c.title, got, c.want)
		}
		if len(got) > 30 {
			t.Errorf("slugify(%q) = %q, longer than 30 characters", c.title, got)
		}
		if strings.HasPrefix(got, "-") || strings.HasSuffix(got, "-") {
			t.Errorf("slugify(%q) = %q, has a leading or trailing hyphen", c.title, got)
		}
	}
}

func TestCheckOnALaterTransitionRunsInTheTasksWorkdir(t *testing.T) {
	t.Parallel()
	p, _ := actionProject(t)
	task := mustCreate(t, p, "work")
	moved, err := p.MoveTask(coordinator, Move{ID: task.ID, To: "started"})
	if err != nil {
		t.Fatal(err)
	}

	if _, err := p.MoveTask(coordinator, Move{ID: task.ID, To: "done"}); err != nil {
		t.Fatal(err)
	}
	if got := checkRanDir(t, p, task.ID); got != moved.Workdir {
		t.Errorf("check ran in %s, want the task's workdir %s", got, moved.Workdir)
	}
}

func TestDescribeShowsAnActionRun(t *testing.T) {
	t.Parallel()
	e, _ := eventlog.New(TypeActionRan, "T-1", ActionRan{Action: "branch.create", Pass: true, Duration: "1.2s", Branch: "t-1-work"})
	e.Actor = "coordinator"
	if d := Describe(e); !strings.Contains(d, "ran action on **T-1**: `branch.create` passed (1.2s)") {
		t.Errorf("Describe = %q", d)
	}

	e2, _ := eventlog.New(TypeActionRan, "T-1", ActionRan{Action: "branch.create", Pass: false, Duration: "0s", Error: "boom"})
	e2.Actor = "coordinator"
	if d := Describe(e2); !strings.Contains(d, "failed (0s): boom") {
		t.Errorf("Describe = %q", d)
	}
}

func TestOptionsShowActionsAsInfoNotBlocked(t *testing.T) {
	t.Parallel()
	p, _ := actionProject(t)
	task := mustCreate(t, p, "work")
	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	var opt *Option
	for _, o := range p.Options(s, s.Tasks[task.ID], coordinator) {
		if o.Transition.To == "started" {
			o := o
			opt = &o
		}
	}
	if opt == nil {
		t.Fatal("no option to started")
	}
	if len(opt.Blocked) > 0 {
		t.Errorf("built actions must not block the option in advance: %v", opt.Blocked)
	}
	if len(opt.Info) != 1 || !strings.Contains(opt.Info[0], "actions: branch.create, worktree.create run at the time of the move") {
		t.Errorf("info = %v", opt.Info)
	}
}

func commitFile(t *testing.T, dir, name string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(name), 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, dir, "add", name)
	git(t, dir, "commit", "-q", "-m", name)
}

func TestWorktreeRemovePassesATipThatOriginHeldBeforeItRewroteTheBranch(t *testing.T) {
	t.Parallel()
	p, repo := actionProject(t)
	task := startedTask(t, p)
	commitFile(t, task.Workdir, "a")
	commitFile(t, task.Workdir, "b")
	git(t, task.Workdir, "push", "-q", "origin", task.Branch)
	tip := strings.TrimSpace(git(t, task.Workdir, "rev-parse", "HEAD"))

	git(t, repo, "checkout", "-q", "--orphan", "rewritten")
	git(t, repo, "rm", "-rfq", ".")
	commitFile(t, repo, "other")
	git(t, repo, "push", "-q", "-f", "origin", "rewritten:"+task.Branch)
	git(t, repo, "fetch", "-q", "origin")

	ran, _, err := p.worktreeRemove(Actor{}, task)
	if err != nil {
		t.Fatal(err)
	}
	want := "branch " + task.Branch + " removed (tip " + tip[:10] + " was on origin/" + task.Branch + " at @{1})"
	if ran.Note != want {
		t.Errorf("note = %q, want %q", ran.Note, want)
	}
}

func TestWorktreeRemovePassesATipOnOriginsDefaultBranch(t *testing.T) {
	t.Parallel()
	p, repo := actionProject(t)
	task := startedTask(t, p)
	commitFile(t, task.Workdir, "a")
	git(t, task.Workdir, "push", "-q", "origin", task.Branch)
	git(t, repo, "fetch", "-q", "origin")
	git(t, repo, "push", "-q", "origin", task.Branch+":main")
	git(t, repo, "fetch", "-q", "origin")
	git(t, repo, "update-ref", "refs/remotes/origin/"+task.Branch, "refs/remotes/origin/main~1")

	ran, _, err := p.worktreeRemove(Actor{}, task)
	if err != nil {
		t.Fatal(err)
	}
	if want := "branch " + task.Branch + " removed (tip on origin/main)"; ran.Note != want {
		t.Errorf("note = %q, want %q", ran.Note, want)
	}
}

func TestWorktreeRemoveRefusesATipOriginNeverSaw(t *testing.T) {
	t.Parallel()
	p, repo := actionProject(t)
	task := startedTask(t, p)
	commitFile(t, task.Workdir, "a")
	git(t, task.Workdir, "push", "-q", "origin", task.Branch)
	commitFile(t, task.Workdir, "b")
	git(t, repo, "fetch", "-q", "origin")

	if _, _, err := p.worktreeRemove(Actor{}, task); err == nil || !strings.Contains(err.Error(), "1 commit(s) that are not on origin") {
		t.Errorf("err = %v, want a refusal naming the unpushed commit", err)
	}
}

func TestAForcedMoveRecordsItsActionBeforeTheMove(t *testing.T) {
	t.Parallel()
	p, _ := actionProject(t)
	task := mustCreate(t, p, "write the parser")

	moved, err := p.MoveTask(human, Move{ID: task.ID, To: "started", Force: true})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, e := range moved.events {
		switch e.ShortType() {
		case TypeActionRan:
			var d ActionRan
			if err := e.DecodeData(&d); err != nil {
				t.Fatal(err)
			}
			got = append(got, d.Action)
		case TypeTaskMoved:
			got = append(got, "moved")
		}
	}
	if want := []string{"branch.create", "worktree.create", "moved"}; !slices.Equal(got, want) {
		t.Errorf("events = %v, want %v", got, want)
	}
}
