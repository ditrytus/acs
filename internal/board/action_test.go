package board

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ditrytus/acs/internal/eventlog"
)

// actionProfileYAML is a small workflow with a transition that makes the
// task's branch and worktree ("new" to "started"), a later one guarded by a
// check ("started" to "done"), so a test can see that the check runs in the
// workdir that worktree.create made, and a plain transition away from "new"
// ("new" to "elsewhere") that a test uses to move a task without running
// the actions again.
const actionProfileYAML = `
profile: action
task_types: {feature: delivery}
workflows:
  delivery:
    statuses:
      new:       {category: todo,   owner: coordinator}
      started:   {category: active, owner: coordinator}
      elsewhere: {category: todo,   owner: coordinator}
      done:      {category: done,   final: true}
    transitions:
      - {from: new, to: started, restrict: [coordinator, human], actions: [branch.create, worktree.create]}
      - {from: new, to: elsewhere, restrict: [coordinator, human]}
      - {from: started, to: done, restrict: [coordinator, human], validate: [check: true]}
`

// actionProject makes a project whose workdir is a git repository with a
// local bare remote: the setting the two actions need to do their real
// work. worktrees is a temporary directory beside it.
func actionProject(t *testing.T) (p *Project, repo string) {
	t.Helper()
	gitEnv(t)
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
		Name: "test", Prefix: "T", Profile: abs, Checkpoint: CheckpointOff,
		Workdir: repo, Worktrees: filepath.Join(base, "worktrees"),
	}, noEnv)
	if err != nil {
		t.Fatal(err)
	}
	return p, repo
}

func TestActionsMakeTheBranchAndTheWorktree(t *testing.T) {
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
	for i, e := range moved.Events {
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
			if sawMove && i != len(moved.Events)-1 {
				t.Error("task.moved must be the last event")
			}
		}
	}
	if !sawBranch || !sawWorktree {
		t.Errorf("missing action.ran events: branch=%v worktree=%v", sawBranch, sawWorktree)
	}

	// A second run of the same actions is idempotent: it passes, and it
	// changes nothing (acceptance criterion 1).
	tr, ok := p.Profile.Workflows["delivery"].Find("new", "started")
	if !ok {
		t.Fatal("no new -> started transition")
	}
	ran, failed, err := p.runActions(moved, tr)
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
	gitEnv(t)
	workdir := t.TempDir()
	git(t, workdir, "init", "-q", "-b", "main") // no origin remote

	path := filepath.Join(t.TempDir(), "profile.yaml")
	if err := os.WriteFile(path, []byte(actionProfileYAML), 0o644); err != nil {
		t.Fatal(err)
	}
	abs, _ := filepath.Abs(path)
	p, err := Init(t.TempDir(), Config{Name: "test", Prefix: "T", Profile: abs, Checkpoint: CheckpointOff, Workdir: workdir}, noEnv)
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
	for _, e := range tt.Events {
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

func TestActionsDoNotHoldTheLogLockWhileTheyRun(t *testing.T) {
	p, _ := actionProject(t)
	p.actionDelay = 300 * time.Millisecond
	task := mustCreate(t, p, "work")

	moveDone := make(chan error, 1)
	go func() {
		_, err := p.MoveTask(coordinator, Move{ID: task.ID, To: "started"})
		moveDone <- err
	}()
	time.Sleep(50 * time.Millisecond)

	noteDone := make(chan error, 1)
	go func() { noteDone <- p.NoteTask(coordinator, task.ID, "still free") }()
	select {
	case err := <-noteDone:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(1 * time.Second):
		t.Fatal("NoteTask blocked while an action ran; the log lock must be free")
	}
	if err := <-moveDone; err != nil {
		t.Fatal(err)
	}
}

func TestActionsRefuseIfTheStatusChangesWhileTheyRun(t *testing.T) {
	p, _ := actionProject(t)
	p.actionDelay = 300 * time.Millisecond
	task := mustCreate(t, p, "work")

	moveErr := make(chan error, 1)
	go func() {
		_, err := p.MoveTask(coordinator, Move{ID: task.ID, To: "started"})
		moveErr <- err
	}()
	time.Sleep(50 * time.Millisecond)
	mustMove(t, p, coordinator, task.ID, "elsewhere")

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
	for _, e := range tt.Events {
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
	p, _ := actionProject(t)
	task := &Task{ID: "T-9", Title: "orphan"}

	_, err := p.worktreeCreate(task)
	if err == nil || !strings.Contains(err.Error(), "no branch for T-9") {
		t.Errorf("err = %v, want a refusal naming the missing branch", err)
	}
}

func TestSlugify(t *testing.T) {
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
