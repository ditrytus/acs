package board

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ditrytus/acs/internal/checkwait"
	"github.com/ditrytus/acs/internal/eventlog"
	"gopkg.in/yaml.v3"
)

// checkProfileYAML is a small workflow with one transition that a check
// validator guards ("new" to "done"), and one that does not ("new" to
// "other"), so a test can move a task away while a check on the first
// transition is still running.
func checkProfileYAML(cmd string) string {
	return fmt.Sprintf(`
profile: check
task_types: {feature: delivery}
workflows:
  delivery:
    statuses:
      new:   {category: todo, owner: coordinator}
      other: {category: todo, owner: coordinator}
      done:  {category: done, final: true}
    transitions:
      - {from: new, to: done, restrict: [coordinator, human], validate: [check: %q]}
      - {from: new, to: other, restrict: [coordinator, human]}
`, cmd)
}

func checkProject(t *testing.T, cmd string) *Project {
	t.Helper()
	path := filepath.Join(t.TempDir(), "profile.yaml")
	if err := os.WriteFile(path, []byte(checkProfileYAML(cmd)), 0o644); err != nil {
		t.Fatal(err)
	}
	return newProject(t, path)
}

// checkProjectWithWorkdir is like [checkProject], but it also sets the
// project's configured workdir, for the directory-order tests.
func checkProjectWithWorkdir(t *testing.T, cmd, workdir string) *Project {
	t.Helper()
	path := filepath.Join(t.TempDir(), "profile.yaml")
	if err := os.WriteFile(path, []byte(checkProfileYAML(cmd)), 0o644); err != nil {
		t.Fatal(err)
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		t.Fatal(err)
	}
	p, err := Init(t.TempDir(), Config{Name: "test", Prefix: "T", Profile: abs, Checkpoint: CheckpointOff, Workdir: workdir, Fixture: true}, noEnv)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// checkRanEvent returns the data of the first check.ran event of task id.
func checkRanEvent(t *testing.T, p *Project, id string) CheckRan {
	t.Helper()
	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range s.Tasks[id].events {
		if e.ShortType() == TypeCheckRan {
			var d CheckRan
			if err := e.DecodeData(&d); err != nil {
				t.Fatal(err)
			}
			return d
		}
	}
	t.Fatal("no check.ran event")
	return CheckRan{}
}

// checkRanDir returns the Dir of the first check.ran event of task id.
func checkRanDir(t *testing.T, p *Project, id string) string {
	t.Helper()
	return checkRanEvent(t, p, id).Dir
}

func TestCheckValidatorPassPermitsMoveAndOrdersEvents(t *testing.T) {
	t.Parallel()
	p := checkProject(t, "true")
	task := mustCreate(t, p, "work")

	moved, err := p.MoveTask(coordinator, Move{ID: task.ID, To: "done"})
	if err != nil {
		t.Fatal(err)
	}
	if moved.Status != "done" {
		t.Errorf("status = %s, want done", moved.Status)
	}
	events := moved.events
	if len(events) != 3 {
		t.Fatalf("events = %d, want 3 (created, check.ran, moved): %+v", len(events), events)
	}
	if events[1].ShortType() != TypeCheckRan || events[2].ShortType() != TypeTaskMoved {
		t.Fatalf("event order = %s, %s; want check.ran before task.moved", events[1].ShortType(), events[2].ShortType())
	}
	var d CheckRan
	if err := events[1].DecodeData(&d); err != nil {
		t.Fatal(err)
	}
	if !d.Pass || d.ExitCode != 0 || d.Command != "true" {
		t.Errorf("check.ran = %+v", d)
	}
}

func TestCheckValidatorFailRefusesMoveAndRecordsTheRun(t *testing.T) {
	t.Parallel()
	p := checkProject(t, "echo boom; exit 3")
	task := mustCreate(t, p, "work")

	_, err := p.MoveTask(coordinator, Move{ID: task.ID, To: "done"})
	if err == nil || !strings.Contains(err.Error(), "exit code 3") || !strings.Contains(err.Error(), "boom") {
		t.Fatalf("err = %v, want it to name the exit code and the output", err)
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
			t.Error("no move event must be written when a check fails")
		}
		if e.ShortType() == TypeCheckRan {
			found = true
			var d CheckRan
			if err := e.DecodeData(&d); err != nil {
				t.Fatal(err)
			}
			if d.Pass || d.ExitCode != 3 || !strings.Contains(d.Output, "boom") {
				t.Errorf("check.ran = %+v", d)
			}
		}
	}
	if !found {
		t.Error("no check.ran event was written")
	}
}

// TestCheckEnvironmentHasStatusSinceAndLinks proves that a check validator's
// command sees the same environment as a trigger's probe (d13): ACS_STATUS,
// ACS_STATUS_SINCE and one ACS_LINK_<KIND> per link, in addition to
// ACS_TASK and ACS_BOARD — the task's own values, not a different value
// that the caller's own environment happens to carry.
func TestCheckEnvironmentHasStatusSinceAndLinks(t *testing.T) {
	// Not parallel: it sets an environment variable of the process.
	t.Setenv("ACS_LINK_PR", "https://example.com/pr/leaked-from-caller")
	cmd := `printf 'PR=%s SINCE=%s STATUS=%s TASK=%s BOARD=%s\n' "$ACS_LINK_PR" "$ACS_STATUS_SINCE" "$ACS_STATUS" "$ACS_TASK" "$ACS_BOARD"`
	p := checkProject(t, cmd)
	task := mustCreate(t, p, "work")
	if err := p.LinkTask(human, task.ID, "pr", "https://example.com/pr/9"); err != nil {
		t.Fatal(err)
	}
	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	since := s.Tasks[task.ID].Since.UTC().Format(time.RFC3339)

	if _, err := p.MoveTask(coordinator, Move{ID: task.ID, To: "done"}); err != nil {
		t.Fatal(err)
	}
	want := fmt.Sprintf("PR=https://example.com/pr/9 SINCE=%s STATUS=new TASK=%s BOARD=%s", since, task.ID, p.Root)
	if got := checkRanEvent(t, p, task.ID).Output; got != want {
		t.Errorf("check output = %q, want %q", got, want)
	}
}

// TestCheckWithNoLinkLeavesTheEnvironmentVariableEmpty proves that a check
// validator's command does not see a stray ACS_LINK_PR that the caller's
// own environment happens to carry — for example, from a different task,
// when acs runs inside a session that acs itself started — for a task that
// has no pr link of its own.
func TestCheckWithNoLinkLeavesTheEnvironmentVariableEmpty(t *testing.T) {
	// Not parallel: it sets an environment variable of the process.
	t.Setenv("ACS_LINK_PR", "https://example.com/pr/leaked-from-caller")
	cmd := `printf 'PR=%s\n' "$ACS_LINK_PR"`
	p := checkProject(t, cmd)
	task := mustCreate(t, p, "work")

	if _, err := p.MoveTask(coordinator, Move{ID: task.ID, To: "done"}); err != nil {
		t.Fatal(err)
	}
	want := "PR="
	if got := checkRanEvent(t, p, task.ID).Output; got != want {
		t.Errorf("check output = %q, want %q", got, want)
	}
}

// TestCheckEnvironmentHasLabels proves acceptance criterion 2: a check
// validator's command sees one ACS_LABEL_<NAME> per label of the task, next
// to ACS_LINK_<KIND>.
func TestCheckEnvironmentHasLabels(t *testing.T) {
	t.Parallel()
	cmd := `printf 'INITIATIVE=%s\n' "$ACS_LABEL_INITIATIVE"`
	p := checkProject(t, cmd)
	task, err := p.CreateTask(human, NewTask{Title: "work", Type: "feature", Labels: map[string]string{"initiative": "acs-96"}})
	if err != nil {
		t.Fatal(err)
	}

	if _, err := p.MoveTask(coordinator, Move{ID: task.ID, To: "done"}); err != nil {
		t.Fatal(err)
	}
	want := "INITIATIVE=acs-96"
	if got := checkRanEvent(t, p, task.ID).Output; got != want {
		t.Errorf("check output = %q, want %q", got, want)
	}
}

// TestCheckWithNoLabelLeavesTheEnvironmentVariableEmpty proves acceptance
// criterion 2's other half: a check validator's command never sees a stray
// ACS_LABEL_INITIATIVE that the caller's own environment happens to carry,
// for a task with no such label of its own.
func TestCheckWithNoLabelLeavesTheEnvironmentVariableEmpty(t *testing.T) {
	// Not parallel: it sets an environment variable of the process.
	t.Setenv("ACS_LABEL_INITIATIVE", "leaked-from-a-different-task")
	cmd := `printf 'INITIATIVE=%s\n' "$ACS_LABEL_INITIATIVE"`
	p := checkProject(t, cmd)
	task := mustCreate(t, p, "work")

	if _, err := p.MoveTask(coordinator, Move{ID: task.ID, To: "done"}); err != nil {
		t.Fatal(err)
	}
	want := "INITIATIVE="
	if got := checkRanEvent(t, p, task.ID).Output; got != want {
		t.Errorf("check output = %q, want %q", got, want)
	}
}

// TestCheckCommandPathBesideTheProfileResolves proves that a check
// command's first word, when it names a file relative to the directory of
// the profile file, resolves there, the same as a trigger's probe path —
// even though the check itself runs in a different directory (the caller's
// worktree or the project workdir).
func TestCheckCommandPathBesideTheProfileResolves(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	script := filepath.Join(dir, "ok.sh")
	if err := os.WriteFile(script, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "profile.yaml")
	if err := os.WriteFile(path, []byte(checkProfileYAML("ok.sh")), 0o644); err != nil {
		t.Fatal(err)
	}
	p := newProject(t, path)
	task := mustCreate(t, p, "work")

	if _, err := p.MoveTask(coordinator, Move{ID: task.ID, To: "done"}); err != nil {
		t.Fatal(err)
	}
}

func TestForceSkipsTheCheckCommand(t *testing.T) {
	t.Parallel()
	marker := filepath.Join(t.TempDir(), "ran")
	p := checkProject(t, "touch "+marker)
	task := mustCreate(t, p, "work")

	if _, err := p.MoveTask(human, Move{ID: task.ID, To: "done", Force: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(marker); err == nil {
		t.Error("the check command ran despite --force")
	}
	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range s.Tasks[task.ID].events {
		if e.ShortType() == TypeCheckRan {
			t.Error("no check.ran event must be written when a human forces the move")
		}
	}
}

// heldCheckProject returns a project whose check runs until release is called.
// started returns when the check runs. The check gives up and fails after half a
// minute or more, so a test that deadlocks with it ends.
func heldCheckProject(t *testing.T) (p *Project, started, release func()) {
	t.Helper()
	dir := t.TempDir()
	runs, released := filepath.Join(dir, "runs"), filepath.Join(dir, "released")
	p = checkProject(t, fmt.Sprintf(
		"touch '%s'; i=0; while [ ! -e '%s' ]; do i=$((i+1)); [ $i -le 3000 ] || exit 1; sleep 0.01; done",
		runs, released))
	started = func() {
		t.Helper()
		for deadline := time.Now().Add(time.Minute); ; time.Sleep(10 * time.Millisecond) {
			if _, err := os.Stat(runs); err == nil {
				return
			}
			if time.Now().After(deadline) {
				t.Fatal("the check did not start")
			}
		}
	}
	release = func() {
		t.Helper()
		if err := os.WriteFile(released, nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return p, started, release
}

func TestCheckDoesNotHoldTheLogLockWhileItRuns(t *testing.T) {
	t.Parallel()
	p, started, release := heldCheckProject(t)
	task := mustCreate(t, p, "work")

	moveDone := make(chan error, 1)
	go func() {
		_, err := p.MoveTask(coordinator, Move{ID: task.ID, To: "done"})
		moveDone <- err
	}()
	started()

	if err := p.NoteTask(coordinator, task.ID, "still free"); err != nil {
		t.Fatal(err)
	}
	release()
	if err := <-moveDone; err != nil {
		t.Fatalf("the check ended before NoteTask returned; the log lock must be free: %v", err)
	}
}

func TestCheckRefusesIfTheStatusChangesWhileItRuns(t *testing.T) {
	t.Parallel()
	p, started, release := heldCheckProject(t)
	task := mustCreate(t, p, "work")

	moveErr := make(chan error, 1)
	go func() {
		_, err := p.MoveTask(coordinator, Move{ID: task.ID, To: "done"})
		moveErr <- err
	}()
	started()
	mustMove(t, p, coordinator, task.ID, "other")
	release()

	if err := <-moveErr; err == nil || !strings.Contains(err.Error(), "while a check or an action ran") {
		t.Errorf("err = %v, want the move refused because the status changed while the check ran", err)
	}
	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	tt := s.Tasks[task.ID]
	if tt.Status != "other" {
		t.Errorf("status = %s, want other", tt.Status)
	}
	for _, e := range tt.events {
		if e.ShortType() != TypeTaskMoved {
			continue
		}
		var d TaskMoved
		if err := e.DecodeData(&d); err != nil {
			t.Fatal(err)
		}
		if d.To == "done" {
			t.Error("no move event to done must be written")
		}
	}
}

func TestCheckTimeLimitKillsTheProcessGroup(t *testing.T) {
	t.Parallel()
	marker := filepath.Join(t.TempDir(), "child-survived")
	cmd := fmt.Sprintf("(sleep 0.3 && touch %s) & sleep 5", marker)
	p := checkProject(t, cmd)
	p.checkTimeout = 100 * time.Millisecond
	task := mustCreate(t, p, "work")

	start := time.Now()
	_, err := p.MoveTask(coordinator, Move{ID: task.ID, To: "done"})
	if err == nil {
		t.Fatal("a check that runs past the time limit must fail")
	}
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Errorf("MoveTask took %v, want it to return soon after the time limit", elapsed)
	}

	time.Sleep(500 * time.Millisecond)
	if _, err := os.Stat(marker); err == nil {
		t.Error("a child process survived the time limit; the whole process group must be killed")
	}

	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	var found bool
	for _, e := range s.Tasks[task.ID].events {
		if e.ShortType() != TypeCheckRan {
			continue
		}
		found = true
		var d CheckRan
		if err := e.DecodeData(&d); err != nil {
			t.Fatal(err)
		}
		if !d.TimedOut {
			t.Error("timed_out is not recorded")
		}
		if d.Pass {
			t.Error("a check that the time limit kills must not pass")
		}
	}
	if !found {
		t.Error("no check.ran event was written")
	}
}

func TestCheckDirFallsBackToTheProjectWorkdir(t *testing.T) {
	// Not parallel: it changes the working directory of the process.
	workdir := t.TempDir()
	git(t, workdir, "init", "-q", "-b", "main")

	p := checkProjectWithWorkdir(t, "true", workdir)
	task := mustCreate(t, p, "work")
	t.Chdir(t.TempDir()) // the caller is not in any worktree of workdir

	if _, err := p.MoveTask(coordinator, Move{ID: task.ID, To: "done"}); err != nil {
		t.Fatal(err)
	}
	want, err := filepath.Abs(workdir)
	if err != nil {
		t.Fatal(err)
	}
	if got := checkRanDir(t, p, task.ID); got != want {
		t.Errorf("dir = %s, want the project workdir %s", got, want)
	}
}

func TestCheckDirUsesTheCallersWorktreeOfTheProjectWorkdir(t *testing.T) {
	// Not parallel: it changes the working directory of the process.
	base := t.TempDir()
	repo := filepath.Join(base, "repo")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	git(t, repo, "init", "-q", "-b", "main")
	if err := os.WriteFile(filepath.Join(repo, "f"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, repo, "add", "f")
	git(t, repo, "commit", "-q", "-m", "init")
	wt := filepath.Join(base, "wt")
	git(t, repo, "worktree", "add", "-q", "--detach", wt)

	p := checkProjectWithWorkdir(t, "true", repo)
	task := mustCreate(t, p, "work")
	t.Chdir(wt)

	if _, err := p.MoveTask(coordinator, Move{ID: task.ID, To: "done"}); err != nil {
		t.Fatal(err)
	}
	want, err := filepath.Abs(wt)
	if err != nil {
		t.Fatal(err)
	}
	if got := checkRanDir(t, p, task.ID); got != want {
		t.Errorf("dir = %s, want the caller's worktree %s", got, want)
	}
}

func TestCheckDirExpandsHomeInTheWorkdirAndUsesTheCallersWorktree(t *testing.T) {
	// Not parallel: it sets an environment variable of the process; it changes the working directory of the process.
	base := t.TempDir()
	t.Setenv("HOME", base)
	repo := filepath.Join(base, "repo")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	git(t, repo, "init", "-q", "-b", "main")
	if err := os.WriteFile(filepath.Join(repo, "f"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, repo, "add", "f")
	git(t, repo, "commit", "-q", "-m", "init")
	wt := filepath.Join(base, "wt")
	git(t, repo, "worktree", "add", "-q", "--detach", wt)

	p := checkProjectWithWorkdir(t, "true", "~/repo")
	task := mustCreate(t, p, "work")
	t.Chdir(wt)

	if _, err := p.MoveTask(coordinator, Move{ID: task.ID, To: "done"}); err != nil {
		t.Fatal(err)
	}
	want, err := filepath.Abs(wt)
	if err != nil {
		t.Fatal(err)
	}
	if got := checkRanDir(t, p, task.ID); got != want {
		t.Errorf("dir = %s, want the caller's worktree %s", got, want)
	}
}

func TestCheckOnAMissingWorkdirGivesAClearMessage(t *testing.T) {
	t.Parallel()
	missing := filepath.Join(t.TempDir(), "does-not-exist")

	p := checkProjectWithWorkdir(t, "true", missing)
	task := mustCreate(t, p, "work")

	_, err := p.MoveTask(coordinator, Move{ID: task.ID, To: "done"})
	if err == nil || !strings.Contains(err.Error(), missing) || !strings.Contains(err.Error(), "does not exist") || !strings.Contains(err.Error(), "workdir") {
		t.Fatalf("err = %v, want it to name the resolved directory %q and the acs.yaml field", err, missing)
	}

	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	var found bool
	for _, e := range s.Tasks[task.ID].events {
		if e.ShortType() != TypeCheckRan {
			continue
		}
		found = true
		var d CheckRan
		if err := e.DecodeData(&d); err != nil {
			t.Fatal(err)
		}
		if d.Pass {
			t.Error("a check on a missing workdir must not pass")
		}
		if !strings.Contains(d.Output, missing) {
			t.Errorf("check.ran output = %q, want it to name %q", d.Output, missing)
		}
	}
	if !found {
		t.Error("no check.ran event was written")
	}
}

func TestOptionsShowACheckValidatorAsInfoNotBlocked(t *testing.T) {
	t.Parallel()
	p := checkProject(t, "true")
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
		t.Errorf("a check validator must not block the option in advance: %v", opt.Blocked)
	}
	if len(opt.Info) != 1 || !strings.Contains(opt.Info[0], `check: true runs at the time of the move`) {
		t.Errorf("info = %v", opt.Info)
	}
}

func TestDescribeShowsACheckRun(t *testing.T) {
	t.Parallel()
	e, _ := eventlog.New(TypeCheckRan, "T-1", CheckRan{Command: "make check", Pass: true, ExitCode: 0, Duration: "1.2s"})
	e.Actor = "developer"
	if d := Describe(e); !strings.Contains(d, "ran check on **T-1**: `make check` passed (exit 0, 1.2s)") {
		t.Errorf("Describe = %q", d)
	}

	e2, _ := eventlog.New(TypeCheckRan, "T-1", CheckRan{Command: "make check", Pass: false, ExitCode: 1, Duration: "1s", TimedOut: true})
	e2.Actor = "developer"
	if d := Describe(e2); !strings.Contains(d, "failed (exit 1, 1s), the time limit ended it") {
		t.Errorf("Describe = %q", d)
	}

	e3, _ := eventlog.New(TypeCheckRan, "T-1", CheckRan{Command: "make check", ExitCode: -1, Duration: "2s", WaitedTooLong: true})
	e3.Actor = "developer"
	if d := Describe(e3); !strings.Contains(d, "failed (exit -1, 2s), it waited too long for its turn") {
		t.Errorf("Describe = %q", d)
	}
}

func TestRepoCheckCommandResolution(t *testing.T) {
	t.Parallel()
	p := checkProject(t, "true")
	p.Config.Check = "top"
	p.Config.Repos = map[string]RepoConfig{
		"docs": {Workdir: "/x", Check: "docs-check"},
		"bare": {Workdir: "/y"},
	}
	for _, tc := range []struct {
		name   string
		labels map[string]string
		want   string
	}{
		{"entry check", map[string]string{RepoLabel: "docs"}, "docs-check"},
		{"entry without check ignores the top-level one", map[string]string{RepoLabel: "bare"}, "make check"},
		{"own repository uses the top-level check", nil, "top"},
	} {
		got, err := p.repoCheckCommand(&Task{ID: "T-1", Labels: tc.labels})
		if err != nil || got != tc.want {
			t.Errorf("%s: got %q, %v; want %q", tc.name, got, err, tc.want)
		}
	}
	p.Config.Check = ""
	if got, _ := p.repoCheckCommand(&Task{ID: "T-1"}); got != "make check" {
		t.Errorf("fallback: got %q, want make check", got)
	}
}

func TestRepoCheckResolvesItsFileBesideAcsYaml(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "profile.yaml")
	profileYAML := strings.Replace(checkProfileYAML("true"), "check: \"true\"", "repo-check: true", 1)
	if err := os.WriteFile(path, []byte(profileYAML), 0o644); err != nil {
		t.Fatal(err)
	}
	p := newProject(t, path)
	workdir := t.TempDir()
	p.Config.Workdir = workdir
	if err := os.MkdirAll(filepath.Join(p.Root, "checks"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(p.Root, "checks", "x.sh"), []byte("#!/bin/sh\ntouch ran\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	p.Config.Check = "checks/x.sh"
	task := mustCreate(t, p, "work")
	if _, err := p.MoveTask(coordinator, Move{ID: task.ID, To: "done"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(workdir, "ran")); err != nil {
		t.Errorf("the script beside acs.yaml did not run: %v", err)
	}
}

func TestCheckKeyOfAcsYamlMustBeAString(t *testing.T) {
	t.Parallel()
	for _, doc := range []string{
		"check: true",
		"check: 5",
		"check: [a, b]",
		"repos: {docs: {workdir: /x, check: true}}",
		"repos: {docs: {workdir: /x, check: [a]}}",
	} {
		var cfg Config
		if err := yaml.Unmarshal([]byte(doc), &cfg); err == nil {
			t.Errorf("%q: no error", doc)
		}
	}
	var cfg Config
	if err := yaml.Unmarshal([]byte("check: make check"), &cfg); err != nil || cfg.Check != "make check" {
		t.Errorf("string check: %q, %v", cfg.Check, err)
	}
}

// lastCheck returns the data of the latest check.ran event of the task.
func lastCheck(t *testing.T, p *Project, id string) CheckRan {
	t.Helper()
	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	var d CheckRan
	for _, e := range s.Tasks[id].events {
		if e.ShortType() != TypeCheckRan {
			continue
		}
		d = CheckRan{}
		if err := e.DecodeData(&d); err != nil {
			t.Fatal(err)
		}
	}
	return d
}

func TestCheckTimeLimitDoesNotCountTheReportedWait(t *testing.T) {
	t.Parallel()
	p := checkProject(t, `echo 3600 >"$ACS_CHECK_WAIT_FILE"; sleep 1`)
	p.checkTimeout = 300 * time.Millisecond
	task := mustCreate(t, p, "work")

	if _, err := p.MoveTask(coordinator, Move{ID: task.ID, To: "done"}); err != nil {
		t.Fatalf("a check that waited for its turn must not be refused for the wait: %v", err)
	}
}

func TestCheckTimeLimitStillBoundsTheWork(t *testing.T) {
	t.Parallel()
	for name, report := range map[string]string{
		"a short wait": "echo 0.1",
		"no number":    "echo soon",
		"an empty":     "printf ''",
		"not a number": "echo NaN",
		"infinity":     "echo inf",
		"a negative":   "echo -5000",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := checkProject(t, report+` >"$ACS_CHECK_WAIT_FILE"; sleep 30`)
			p.checkTimeout = 300 * time.Millisecond
			task := mustCreate(t, p, "work")

			_, err := p.MoveTask(coordinator, Move{ID: task.ID, To: "done"})
			if err == nil || !strings.Contains(err.Error(), "the time limit ended it") {
				t.Fatalf("err = %v, want the time limit", err)
			}
		})
	}
}

func TestCheckThatWaitsTooLongIsStopped(t *testing.T) {
	t.Parallel()
	for _, reported := range []string{"7201", "1e10"} {
		t.Run(reported, func(t *testing.T) {
			t.Parallel()
			p := checkProject(t, `echo `+reported+` >"$ACS_CHECK_WAIT_FILE"; sleep 30`)
			p.checkTimeout = time.Second
			task := mustCreate(t, p, "work")

			start := time.Now()
			_, err := p.MoveTask(coordinator, Move{ID: task.ID, To: "done"})
			if err == nil || !strings.Contains(err.Error(), "waited too long for its turn") || strings.Contains(err.Error(), "the time limit") {
				t.Fatalf("err = %v, want a refusal for the wait", err)
			}
			if elapsed := time.Since(start); elapsed > 10*time.Second {
				t.Errorf("MoveTask took %v, want it to stop the command", elapsed)
			}
			if d := lastCheck(t, p, task.ID); !d.WaitedTooLong || d.TimedOut || d.Pass {
				t.Errorf("check.ran = %+v, want waited_too_long alone", d)
			}
		})
	}
}

func TestACheckThatExitedByItselfIsNotRecordedAsStopped(t *testing.T) {
	t.Parallel()
	// The command exits at once, and a child holds its output open past the
	// time limit, so the limit passes after the exit.
	p := checkProject(t, "sleep 5 & exit 0")
	p.checkTimeout = 300 * time.Millisecond
	task := mustCreate(t, p, "work")

	if _, err := p.MoveTask(coordinator, Move{ID: task.ID, To: "done"}); err != nil {
		t.Fatal(err)
	}
	if d := lastCheck(t, p, task.ID); !d.Pass || d.TimedOut {
		t.Errorf("check.ran = %+v, want a pass that no limit ended", d)
	}
}

func TestOnlyAFixtureBoardTakesTheCheckLimitOfTheEnvironment(t *testing.T) {
	// Not parallel: it sets a variable of the process.
	t.Setenv(checkLimitEnv, "3s")
	for _, c := range []struct {
		fixture bool
		want    time.Duration
	}{
		{fixture: true, want: 3 * time.Second},
		{fixture: false, want: defaultCheckTimeout},
	} {
		p := &Project{Config: Config{Fixture: c.fixture}}
		if got := p.CheckLimit(); got != c.want {
			t.Errorf("fixture %v: limit = %v, want %v", c.fixture, got, c.want)
		}
	}
}

func TestCheckGetsAWaitFileOfItsOwn(t *testing.T) {
	// Not parallel: it sets a variable of the process.
	outer := filepath.Join(t.TempDir(), "outer")
	t.Setenv(checkwait.Env, outer)
	p := checkProject(t, fmt.Sprintf(`test -n "$%[1]s" && test "$%[1]s" != %[2]s`, checkwait.Env, outer))
	task := mustCreate(t, p, "work")

	if _, err := p.MoveTask(coordinator, Move{ID: task.ID, To: "done"}); err != nil {
		t.Fatal(err)
	}
}
