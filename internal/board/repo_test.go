package board

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// repoGitCheckout makes a fresh git repository at base/name, with its own
// local bare remote and one commit on main, for a repos: entry under test.
func repoGitCheckout(t *testing.T, base, name string) string {
	t.Helper()
	remote := filepath.Join(base, name+"-remote.git")
	repo := filepath.Join(base, name)
	git(t, base, "init", "-q", "--bare", "-b", "main", remote)
	git(t, base, "init", "-q", "-b", "main", repo)
	git(t, repo, "remote", "add", "origin", remote)
	if err := os.WriteFile(filepath.Join(repo, "f"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, repo, "add", "f")
	git(t, repo, "commit", "-q", "-m", "init")
	git(t, repo, "push", "-q", "origin", "main")
	return repo
}

// repoProject makes a project with two git repositories: the project's own
// default (Workdir/Worktrees) and a second one, "other", under acs.yaml's
// repos:. It reuses [actionProfileYAML]'s workflow, so a test here can move
// a task through the same branch.create/worktree.create/check/
// worktree.remove transitions [actionProject]'s tests do, but choose which
// repository they act in by label.
func repoProject(t *testing.T) (p *Project, defaultRepo, otherRepo, otherWorktrees string) {
	t.Helper()
	gitEnv(t)
	base := t.TempDir()
	defaultRepo = repoGitCheckout(t, base, "default")
	otherRepo = repoGitCheckout(t, base, "other")
	otherWorktrees = filepath.Join(base, "other-worktrees")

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
		Workdir: defaultRepo, Worktrees: filepath.Join(base, "default-worktrees"),
		Repos: map[string]RepoConfig{
			"other": {Workdir: otherRepo, Worktrees: otherWorktrees},
		},
	}, noEnv)
	if err != nil {
		t.Fatal(err)
	}
	return p, defaultRepo, otherRepo, otherWorktrees
}

// TestRepoLabelSelectsTheTasksRepository proves acceptance criterion 1: a
// task labeled for the second repository of a two-repo project makes its
// branch and its worktree there, and a check on it runs in that worktree,
// never touching the project's own default repository.
func TestRepoLabelSelectsTheTasksRepository(t *testing.T) {
	t.Parallel()
	p, defaultRepo, otherRepo, otherWorktrees := repoProject(t)
	task, err := p.CreateTask(human, NewTask{Title: "work", Type: "feature", Labels: map[string]string{"repo": "other"}})
	if err != nil {
		t.Fatal(err)
	}

	moved, err := p.MoveTask(coordinator, Move{ID: task.ID, To: "started"})
	if err != nil {
		t.Fatal(err)
	}
	wantWorkdir, err := filepath.EvalSymlinks(filepath.Join(otherWorktrees, task.ID))
	if err != nil {
		t.Fatal(err)
	}
	if moved.Workdir != wantWorkdir {
		t.Errorf("Workdir = %q, want %q (the other repository's own worktrees dir)", moved.Workdir, wantWorkdir)
	}
	if out := git(t, otherRepo, "branch", "--list", moved.Branch); !strings.Contains(out, moved.Branch) {
		t.Errorf("the branch was not made in the other repository: branch --list = %q", out)
	}
	if out := git(t, defaultRepo, "branch", "--list", moved.Branch); out != "" {
		t.Errorf("the branch must not be made in the project's own default repository: branch --list = %q", out)
	}

	_, err = p.MoveTask(coordinator, Move{ID: task.ID, To: "done"})
	if err != nil {
		t.Fatal(err)
	}
	if got := checkRanDir(t, p, task.ID); got != wantWorkdir {
		t.Errorf("the check ran in %q, want the task's own worktree %q", got, wantWorkdir)
	}
}

// TestNoRepoLabelFallsBackToTheProjectsOwnWorkdir proves the first half of
// acceptance criterion 2: a task with no "repo" label, in a project that
// does declare repos:, still works in the project's own default Workdir,
// exactly as it would with no repos: section at all.
func TestNoRepoLabelFallsBackToTheProjectsOwnWorkdir(t *testing.T) {
	t.Parallel()
	p, defaultRepo, otherRepo, _ := repoProject(t)
	task := mustCreate(t, p, "work")

	moved, err := p.MoveTask(coordinator, Move{ID: task.ID, To: "started"})
	if err != nil {
		t.Fatal(err)
	}
	wantWorkdir, err := filepath.EvalSymlinks(filepath.Join(p.WorktreesDir(), task.ID))
	if err != nil {
		t.Fatal(err)
	}
	if moved.Workdir != wantWorkdir {
		t.Errorf("Workdir = %q, want %q (the project's own default worktrees dir)", moved.Workdir, wantWorkdir)
	}
	if out := git(t, defaultRepo, "branch", "--list", moved.Branch); !strings.Contains(out, moved.Branch) {
		t.Errorf("the branch was not made in the project's own default repository: branch --list = %q", out)
	}
	if out := git(t, otherRepo, "branch", "--list", moved.Branch); out != "" {
		t.Errorf("the branch must not be made in the other repository: branch --list = %q", out)
	}
}

// TestUnknownRepoLabelRefusesTheMove proves the second half of acceptance
// criterion 2: a "repo" label that names no entry of acs.yaml's repos:
// refuses the move, with a message that names the label's own value and
// the repository names the project does know.
func TestUnknownRepoLabelRefusesTheMove(t *testing.T) {
	t.Parallel()
	p, _, _, _ := repoProject(t)
	task, err := p.CreateTask(human, NewTask{Title: "work", Type: "feature", Labels: map[string]string{"repo": "nonexistent"}})
	if err != nil {
		t.Fatal(err)
	}

	_, err = p.MoveTask(coordinator, Move{ID: task.ID, To: "started"})
	if err == nil || !strings.Contains(err.Error(), "nonexistent") || !strings.Contains(err.Error(), "other") {
		t.Fatalf("err = %v, want a refusal naming the label \"nonexistent\" and the known repository \"other\"", err)
	}
}

// TestWorktreeRemoveIgnoresARepoLabelChangedSinceTheWorktreeWasMade proves
// acceptance criterion 3: once worktree.create has made a task's worktree
// in the repository its "repo" label named at the time, a later change to
// that label — even to a name acs.yaml does not know — does not stop
// worktree.remove from finding and removing the very worktree it recorded.
func TestWorktreeRemoveIgnoresARepoLabelChangedSinceTheWorktreeWasMade(t *testing.T) {
	t.Parallel()
	p, _, otherRepo, _ := repoProject(t)
	task, err := p.CreateTask(human, NewTask{Title: "work", Type: "feature", Labels: map[string]string{"repo": "other"}})
	if err != nil {
		t.Fatal(err)
	}

	moved, err := p.MoveTask(coordinator, Move{ID: task.ID, To: "started"})
	if err != nil {
		t.Fatal(err)
	}
	workdir, branch := moved.Workdir, moved.Branch
	git(t, otherRepo, "push", "-u", "-q", "origin", branch)

	if _, err := p.EditTask(human, Edit{ID: task.ID, Label: map[string]string{"repo": "gone"}}); err != nil {
		t.Fatal(err)
	}

	moved, err = p.MoveTask(coordinator, Move{ID: task.ID, To: "closed"})
	if err != nil {
		t.Fatal(err)
	}
	if moved.Workdir != "" || moved.Branch != "" {
		t.Errorf("Workdir/Branch = %q/%q, want both cleared", moved.Workdir, moved.Branch)
	}
	if _, err := os.Stat(workdir); !os.IsNotExist(err) {
		t.Errorf("the worktree %s must be removed from disk", workdir)
	}
	if out := git(t, otherRepo, "branch", "--list", branch); out != "" {
		t.Errorf("branch --list = %q, want the branch deleted", out)
	}
}

// worktreeOwnerLayouts are git layouts whose worktree must be removed
// through the git directory itself, whatever the owner's parent directory is.
var worktreeOwnerLayouts = []struct {
	name string
	// make returns the directory that owns the worktree, given a remote.
	make func(t *testing.T, base, remote string) string
}{
	{"bare", func(t *testing.T, base, remote string) string {
		bare := filepath.Join(base, "mirror.git")
		git(t, base, "clone", "-q", "--bare", remote, bare)
		return bare
	}},
	{"git directory apart from its working tree, as yadm has it", func(t *testing.T, base, remote string) string {
		home := filepath.Join(base, "home")
		repo := filepath.Join(base, "share", "yadm", "repo.git")
		if err := os.MkdirAll(home, 0o755); err != nil {
			t.Fatal(err)
		}
		git(t, base, "clone", "-q", "--bare", remote, repo)
		git(t, repo, "config", "core.bare", "false")
		git(t, repo, "config", "core.worktree", home)
		return repo
	}},
	{"git directory inside the working tree of another repository", func(t *testing.T, base, remote string) string {
		outer := filepath.Join(base, "outer")
		git(t, base, "init", "-q", "-b", "main", outer)
		repo := filepath.Join(outer, "yadm", "repo.git")
		git(t, base, "clone", "-q", "--bare", remote, repo)
		git(t, repo, "config", "core.bare", "false")
		git(t, repo, "config", "core.worktree", filepath.Join(base, "home"))
		return repo
	}},
}

// TestWorktreeRemoveDirIsTheGitDirectoryWhenTheParentIsNotItsWorkingTree
// proves that a worktree of a repository with no working tree next to its
// git directory is removed through that repository, found from the
// worktree itself. The project has a repository that could answer by
// mistake, so a result that came from the fallback fails the test.
func TestWorktreeRemoveDirIsTheGitDirectoryWhenTheParentIsNotItsWorkingTree(t *testing.T) {
	t.Parallel()
	for _, layout := range worktreeOwnerLayouts {
		t.Run(layout.name, func(t *testing.T) {
			gitEnv(t)
			base := t.TempDir()
			remote := filepath.Join(base, "remote.git")
			seed := filepath.Join(base, "seed")
			git(t, base, "init", "-q", "--bare", "-b", "main", remote)
			git(t, base, "init", "-q", "-b", "main", seed)
			if err := os.WriteFile(filepath.Join(seed, "f"), []byte("x"), 0o644); err != nil {
				t.Fatal(err)
			}
			git(t, seed, "add", "f")
			git(t, seed, "commit", "-q", "-m", "init")
			git(t, seed, "push", "-q", remote, "main")

			owner := layout.make(t, base, remote)
			git(t, owner, "config", "remote.origin.fetch", "+refs/heads/*:refs/remotes/origin/*")
			git(t, owner, "fetch", "-q", "origin")
			worktree := filepath.Join(base, "wt")
			git(t, owner, "worktree", "add", "-q", "-b", "work", worktree)

			p, _, _, _ := repoProject(t)
			got, err := p.worktreeRemoveDir(&Task{Workdir: worktree})
			if err != nil {
				t.Fatal(err)
			}
			want, err := resolvedAbs(owner)
			if err != nil {
				t.Fatal(err)
			}
			if got != want {
				t.Fatalf("worktreeRemoveDir = %q, want the git directory %q", got, want)
			}

			ran, _, err := p.worktreeRemove(Actor{}, &Task{Workdir: worktree, Branch: "work"})
			if err != nil {
				t.Fatal(err)
			}
			if !ran.ClearWorkdir || !ran.ClearBranch {
				t.Errorf("ran = %+v, want both Clear fields set", ran)
			}
			if _, err := os.Stat(worktree); !os.IsNotExist(err) {
				t.Errorf("the worktree %s must be removed from disk", worktree)
			}
			if out := git(t, owner, "branch", "--list", "work"); out != "" {
				t.Errorf("branch --list = %q, want the branch deleted", out)
			}
		})
	}
}
