package board

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// failedMoveProfileYAML has two triggered moves from review, each with an
// action that fails with the text of a file, and a first action on the move
// to "back" that closes the sessions of other agents.
const failedMoveProfileYAML = `
profile: failed-move
task_types: {feature: delivery}
actions:
  boom-a: {run: boom-a.sh}
  boom-b: {run: boom-b.sh}
triggers:
  ta: {probe: probe.sh}
  tb: {probe: probe.sh}
workflows:
  delivery:
    statuses:
      review: {category: active, owner: human}
      back:   {category: active, owner: coordinator}
      other:  {category: active, owner: coordinator}
      manual: {category: active, owner: coordinator}
    transitions:
      - {from: review, to: back, on: ta, actions: [agents.close, boom-a]}
      - {from: review, to: other, on: tb, actions: [boom-b]}
      - {from: review, to: manual, restrict: human, actions: [boom-a]}
`

func failedMoveProject(t *testing.T) (*Project, string) {
	t.Helper()
	dir := t.TempDir()
	for _, n := range []string{"a", "b"} {
		body := "#!/bin/sh\ncat '" + filepath.Join(dir, "out-"+n) + "'\nexit 1\n"
		if err := os.WriteFile(filepath.Join(dir, "boom-"+n+".sh"), []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
		setFailedOutput(t, dir, n, "no "+n)
	}
	if err := os.WriteFile(filepath.Join(dir, "probe.sh"), []byte("#!/bin/sh\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "profile.yaml")
	if err := os.WriteFile(path, []byte(failedMoveProfileYAML), 0o644); err != nil {
		t.Fatal(err)
	}
	return newProject(t, path), dir
}

func setFailedOutput(t *testing.T, dir, which, text string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, "out-"+which), []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// triggered makes the triggered move of task to status to, as a poll does.
func triggered(p *Project, id, to, on string, cut *Cut) error {
	_, err := p.MoveTask(Actor{Name: "system"}, Move{ID: id, To: to, On: on, Transition: "review-to-" + to + "-on-" + on, Cut: cut})
	return err
}

func failedLines(t *testing.T, p *Project, id string) int {
	t.Helper()
	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	events, err := s.Tasks[id].Events()
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range events {
		var d ActionRan
		if e.ShortType() == TypeActionRan && e.DecodeData(&d) == nil && !d.Pass {
			n++
		}
	}
	return n
}

func TestFailedMoveRepeatWritesOnceAndShowsInNeedsYou(t *testing.T) {
	t.Parallel()
	p, _ := failedMoveProject(t)
	task := mustCreate(t, p, "work")
	for range 4 {
		if err := triggered(p, task.ID, "back", "ta", nil); err == nil {
			t.Fatal("the move must fail")
		}
	}
	if n := failedLines(t, p, task.ID); n != 1 {
		t.Fatalf("failed action lines = %d, want 1", n)
	}
	s, _ := p.State()
	v := p.NeedsYouView(s)
	if len(v.Failed) != 1 || v.Failed[0].Action != "boom-a" || !strings.Contains(v.Failed[0].Output, "no a") || v.Failed[0].To != "back" {
		t.Fatalf("Failed = %+v", v.Failed)
	}
	if md := p.needsYou(s); !strings.Contains(md, "### Failed moves") || !strings.Contains(md, "no a") {
		t.Fatalf("the markdown has no failed move:\n%s", md)
	}
	counts, err := p.WorkflowCounts(s)
	if err != nil {
		t.Fatal(err)
	}
	if got := counts["delivery"].NeedsYou; got != 2 { // the status is the human's, and the move failed
		t.Errorf("NeedsYou = %d, want 2", got)
	}
}

func TestFailedMoveWithDifferentOutputIsAnotherLine(t *testing.T) {
	t.Parallel()
	p, dir := failedMoveProject(t)
	task := mustCreate(t, p, "work")
	_ = triggered(p, task.ID, "back", "ta", nil)
	setFailedOutput(t, dir, "a", "other")
	_ = triggered(p, task.ID, "back", "ta", nil)
	_ = triggered(p, task.ID, "back", "ta", nil)
	if n := failedLines(t, p, task.ID); n != 2 {
		t.Fatalf("failed action lines = %d, want 2", n)
	}
}

func TestFailedMoveIsKeptForEachMove(t *testing.T) {
	t.Parallel()
	p, _ := failedMoveProject(t)
	task := mustCreate(t, p, "work")
	for range 3 {
		_ = triggered(p, task.ID, "back", "ta", nil)
		_ = triggered(p, task.ID, "other", "tb", nil)
	}
	if n := failedLines(t, p, task.ID); n != 2 {
		t.Fatalf("failed action lines = %d, want 2, one for each move", n)
	}
}

func TestInterruptedActionIsNotAFailedMove(t *testing.T) {
	t.Parallel()
	p, _ := failedMoveProject(t)
	task := mustCreate(t, p, "work")
	_ = triggered(p, task.ID, "back", "ta", nil)
	cut := NewCut()
	cut.Stop()
	if err := triggered(p, task.ID, "back", "ta", cut); !errors.Is(err, ErrInterrupted) {
		t.Fatalf("err = %v, want ErrInterrupted", err)
	}
	s, _ := p.State()
	if f := s.Tasks[task.ID].FailedMove(); f == nil || !strings.Contains(f.Output, "no a") {
		t.Fatalf("FailedMove = %+v, want the earlier failure", f)
	}
	_ = triggered(p, task.ID, "back", "ta", nil)
	if n := failedLines(t, p, task.ID); n != 2 { // the failure, and the interrupted attempt
		t.Fatalf("failed action lines = %d, want 2", n)
	}
}

func TestFailedMoveOfAPersonIsNotAFailedMove(t *testing.T) {
	t.Parallel()
	p, _ := failedMoveProject(t)
	task := mustCreate(t, p, "work")
	if _, err := p.MoveTask(human, Move{ID: task.ID, To: "manual"}); err == nil {
		t.Fatal("the move must fail")
	}
	if n := failedLines(t, p, task.ID); n != 1 {
		t.Fatalf("failed action lines = %d, want the one failed action.ran of the person's move", n)
	}
	s, _ := p.State()
	if f := s.Tasks[task.ID].FailedMove(); f != nil {
		t.Fatalf("FailedMove = %+v, want none: an action.ran with no `on` is not a triggered move", f)
	}
}

func TestRepeatedFailureStillWritesWhatAPassedActionChanged(t *testing.T) {
	t.Parallel()
	p, _ := failedMoveProject(t)
	task := mustCreate(t, p, "work")
	recordTestSession(t, p, task.ID, "developer", "n1", "fake", "ref-1")
	fb := &fakeBackend{name: "fake", closeResult: CloseClosed}
	p.backendByName = func(string) (Backend, error) { return fb, nil }

	_ = triggered(p, task.ID, "back", "ta", nil)
	recordTestSession(t, p, task.ID, "developer", "n2", "fake", "ref-2")
	_ = triggered(p, task.ID, "back", "ta", nil)

	s, _ := p.State()
	for _, sess := range s.Tasks[task.ID].Sessions {
		if !sess.Closed {
			t.Errorf("session %s is open after the second pass closed it", sess.Ref)
		}
	}
	if n := failedLines(t, p, task.ID); n != 1 {
		t.Fatalf("failed action lines = %d, want 1", n)
	}
}

func TestChangedByIsFalseForAnActionThatFindsItsWorkDone(t *testing.T) {
	t.Parallel()
	task := &Task{Workdir: "/w", Branch: "b", BranchFrom: "main", Sessions: []Session{{Ref: "r1"}, {Ref: "r0", Closed: true}}}
	for _, c := range []struct {
		name string
		r    ActionRan
		want bool
	}{
		{"same workdir and branch", ActionRan{Workdir: "/w", Branch: "b", BranchFrom: "main"}, false},
		{"new workdir", ActionRan{Workdir: "/x"}, true},
		{"new branch", ActionRan{Branch: "c"}, true},
		{"clear of a workdir that is there", ActionRan{ClearWorkdir: true}, true},

		{"a live session that is found", ActionRan{Spawned: "developer", SpawnRef: "r1"}, false},
		{"a closed session that is spawned again", ActionRan{Spawned: "developer", SpawnRef: "r0"}, true},
		{"a new session", ActionRan{Spawned: "developer", SpawnRef: "r2"}, true},
		{"nothing", ActionRan{}, false},
	} {
		if got := task.changedBy(c.r); got != c.want {
			t.Errorf("%s: changedBy = %v, want %v", c.name, got, c.want)
		}
	}
	empty := &Task{}
	if empty.changedBy(ActionRan{ClearWorkdir: true, ClearBranch: true}) {
		t.Error("a clear of a task with no workdir and no branch changes nothing")
	}
}
