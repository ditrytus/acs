package board

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ditrytus/acs/internal/eventlog"
	"github.com/ditrytus/acs/internal/profile"
)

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
	p, err := Init(t.TempDir(), Config{Name: "test", Prefix: "T", Profile: abs, Checkpoint: CheckpointOff})
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func personal(t *testing.T) *Project {
	return newProject(t, "../../examples/personal/profile.yaml")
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

func TestInitWritesConfigIgnoreAndFirstEvent(t *testing.T) {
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
	if _, err := Init(p.Root, Config{}); err != nil {
		t.Fatalf("a second Init must keep the project: %v", err)
	}
	if events, _ := p.Log.ReadAll(); len(events) != 1 {
		t.Errorf("a second Init added events: %d", len(events))
	}
}

func TestCreateGivesSequentialIDsInInitialStatus(t *testing.T) {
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
	p := personal(t)
	task := mustCreate(t, p, "work")

	_, err := p.MoveTask(developer, Move{ID: task.ID, To: "in-progress"})
	if err == nil || !strings.Contains(err.Error(), "only coordinator or human") {
		t.Fatalf("developer start: err = %v", err)
	}
	mustMove(t, p, coordinator, task.ID, "in-progress")
	mustMove(t, p, developer, task.ID, "review")

	// A human can do a declared transition that restrict does not name, and
	// the event records the override.
	mustMove(t, p, human, task.ID, "in-progress")
	moved, err := p.MoveTask(human, Move{ID: task.ID, To: "review"})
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

func TestUndeclaredTransitionListsTheOptions(t *testing.T) {
	p := personal(t)
	task := mustCreate(t, p, "work")
	_, err := p.MoveTask(human, Move{ID: task.ID, To: "done"})
	if err == nil || !strings.Contains(err.Error(), "possible: in-progress, dropped") {
		t.Errorf("err = %v", err)
	}
}

func TestBlockersValidator(t *testing.T) {
	p := personal(t)
	blocker := mustCreate(t, p, "first")
	task := mustCreate(t, p, "second", blocker.ID)

	_, err := p.MoveTask(coordinator, Move{ID: task.ID, To: "in-progress"})
	if err == nil || !strings.Contains(err.Error(), "blocker T-1 is not done") {
		t.Fatalf("err = %v", err)
	}
	mustMove(t, p, coordinator, blocker.ID, "in-progress")
	mustMove(t, p, developer, blocker.ID, "review")
	mustMove(t, p, human, blocker.ID, "done")
	mustMove(t, p, coordinator, task.ID, "in-progress")
}

func TestForce(t *testing.T) {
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
	p := newProject(t, "../profile/testdata/full.yaml")
	task := mustCreate(t, p, "work")
	_, err := p.MoveTask(coordinator, Move{ID: task.ID, To: "in-planning"})
	if !errors.Is(err, ErrNotImplemented) {
		t.Fatalf("err = %v, want ErrNotImplemented", err)
	}
	for _, want := range []string{`validator "approval"`, "actions branch.create, worktree.create"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("err = %v, want it to name %q", err, want)
		}
	}
	// A human override skips restrict, but not the validators.
	if _, err := p.MoveTask(human, Move{ID: task.ID, To: "in-planning"}); !errors.Is(err, ErrNotImplemented) {
		t.Fatalf("a human without force: err = %v", err)
	}
	if _, err := p.MoveTask(human, Move{ID: task.ID, To: "in-planning", Force: true}); err != nil {
		t.Fatal(err)
	}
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
}

func TestOptions(t *testing.T) {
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

func TestDetectActor(t *testing.T) {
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

func TestRenderIsDeterministicAndGroupsByCategory(t *testing.T) {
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
		"## Needs you\n\n- **T-1** pipe \\| in title — `review` since 2026-09-18 12:00Z",
		"## Active (1)",
		"## To do (1)",
		"| T-2 | waits | new | coordinator | 2026-09-18 12:00Z | T-1 |  |",
		"| T-1 | pipe \\| in title | review | human | 2026-09-18 12:00Z |  | ready for a look |",
		"moved **T-1** in-progress → review",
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

func TestFoldRejectsAnInconsistentMove(t *testing.T) {
	created, _ := eventlog.New(TypeTaskCreated, "T-1", TaskCreated{ID: "T-1", Title: "x", Workflow: "delivery", Status: "new"})
	moved, _ := eventlog.New(TypeTaskMoved, "T-1", TaskMoved{From: "review", To: "done"})
	if _, err := Fold([]eventlog.Event{created, moved}); err == nil {
		t.Error("a move from the wrong status must be an error")
	}
}

// gitEnv isolates git from the user's configuration.
func gitEnv(t *testing.T) {
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	for _, k := range []string{"GIT_AUTHOR_NAME", "GIT_COMMITTER_NAME"} {
		t.Setenv(k, "acs test")
	}
	for _, k := range []string{"GIT_AUTHOR_EMAIL", "GIT_COMMITTER_EMAIL"} {
		t.Setenv(k, "acs@test")
	}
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
	p, err := Init(root, Config{Name: "proj", Prefix: "P", Profile: abs})
	if err != nil {
		t.Fatal(err)
	}
	git(t, repo, "add", "proj")
	git(t, repo, "commit", "-q", "-m", "init")
	git(t, repo, "push", "-q", "origin", "main")
	return p, remote
}

func TestCheckpointChainsAndPushes(t *testing.T) {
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
