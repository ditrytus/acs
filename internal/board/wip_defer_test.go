package board

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const deferProfile = `
profile: defer
task_types: {feature: delivery}
agents:
  coordinator: {model: opus}
  developer:   {model: sonnet, limit: 1}
workflows:
  delivery:
    statuses:
      new:               {category: todo,   owner: coordinator}
      in-progress:       {category: active, owner: developer}
      awaiting-decision: {category: frozen, interrupt: decision}
      awaiting-task:     {category: frozen, interrupt: task}
      done:              {category: done,   final: true}
    transitions:
      - {from: new, to: in-progress, restrict: [coordinator, human]}
      - {from: in-progress, to: done, restrict: [developer, human]}
`

func deferProject(t *testing.T) *Project {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "profile.yaml")
	if err := os.WriteFile(path, []byte(deferProfile), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "agents"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "agents", "developer.md"), []byte("developer prose\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	p := newProject(t, path)
	p.spawnBackend = &fakeBackend{name: "fake", startRef: "workspace:1"}
	return p
}

func eventTypes(task *Task) []string {
	var out []string
	for _, e := range task.events {
		out = append(out, e.ShortType())
	}
	return out
}

func mustState(t *testing.T, p *Project) *State {
	t.Helper()
	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestWaitingTaskHoldsNoSlotAndItsAutomaticReturnIsDeferredThenRuns(t *testing.T) {
	t.Parallel()
	p := deferProject(t)
	a, b := mustCreate(t, p, "a"), mustCreate(t, p, "b")
	mustMove(t, p, coordinator, a.ID, "in-progress")
	if _, err := p.AskTask(developer, Ask{ID: a.ID, BlockedBy: b.ID}); err != nil {
		t.Fatal(err)
	}
	if got := p.AgentCounts(mustState(t, p))["developer"]; got != 0 {
		t.Fatalf("developer count = %d, want 0: a waiting task holds no slot", got)
	}
	mustMove(t, p, coordinator, b.ID, "in-progress")

	mustMove(t, p, developer, b.ID, "done")

	s := mustState(t, p)
	got := s.Tasks[a.ID]
	if got.Status != "in-progress" || got.ReturnTo != "" || got.Deferred != nil {
		t.Fatalf("a = %s (return to %q, deferred %v), want it back in in-progress", got.Status, got.ReturnTo, got.Deferred)
	}
	types := eventTypes(got)
	n := len(types)
	di := slices.Index(types, TypeTaskReturnDeferred)
	if di < 0 || types[n-1] != TypeTaskAnswered || !slices.Contains(types[di:], TypeActionRan) {
		t.Fatalf("a's events = %v, want task.return-deferred, then action.ran, then task.answered", types)
	}
	var def TaskReturnDeferred
	if err := got.events[di].DecodeData(&def); err != nil || !def.Auto || !strings.Contains(def.Reason, "developer is at its limit (1 of 1): "+b.ID) {
		t.Errorf("deferral = %+v (%v)", def, err)
	}
	var ans TaskAnswered
	if err := got.events[n-1].DecodeData(&ans); err != nil || !ans.Auto || !strings.Contains(ans.Note, "deferral") {
		t.Errorf("return = %+v (%v), want an automatic return whose note names the deferral", ans, err)
	}
}

func TestDeferredReturnStaysUntilASlotFrees(t *testing.T) {
	t.Parallel()
	p := deferProject(t)
	a, b, c := mustCreate(t, p, "a"), mustCreate(t, p, "b"), mustCreate(t, p, "c")
	mustMove(t, p, coordinator, a.ID, "in-progress")
	if _, err := p.AskTask(developer, Ask{ID: a.ID, BlockedBy: b.ID}); err != nil {
		t.Fatal(err)
	}
	mustMove(t, p, coordinator, b.ID, "in-progress")
	// c holds the only slot when b finishes.
	mustMove(t, p, human, c.ID, "in-progress")
	mustMove(t, p, developer, b.ID, "done")

	got := mustState(t, p).Tasks[a.ID]
	if got.Status != "awaiting-task" || got.Deferred == nil {
		t.Fatalf("a = %s, deferred %v, want it deferred in awaiting-task", got.Status, got.Deferred)
	}
	if n := countType(got, TypeTaskReturnDeferred); n != 1 {
		t.Errorf("task.return-deferred events = %d, want 1", n)
	}

	if _, err := p.Poll(); err != nil {
		t.Fatal(err)
	}
	if got := mustState(t, p).Tasks[a.ID]; got.Status != "awaiting-task" {
		t.Fatalf("a = %s: a poll with no free slot must not return it", got.Status)
	}
	if n := countType(mustState(t, p).Tasks[a.ID], TypeTaskReturnDeferred); n != 1 {
		t.Errorf("task.return-deferred events = %d after a poll, want still 1", n)
	}

	mustMove(t, p, developer, c.ID, "done")
	if got := mustState(t, p).Tasks[a.ID]; got.Status != "in-progress" {
		t.Fatalf("a = %s, want it returned when c's move freed the slot", got.Status)
	}
}

func TestDeferredAnswerIsOnTheBoardAndAHumanMoveThatFreesASlotReturnsIt(t *testing.T) {
	t.Parallel()
	p := deferProject(t)
	a, b, c := mustCreate(t, p, "a"), mustCreate(t, p, "b"), mustCreate(t, p, "c")
	mustMove(t, p, coordinator, a.ID, "in-progress")
	mustMove(t, p, developer, a.ID, "done")
	mustMove(t, p, coordinator, b.ID, "in-progress")
	if _, err := p.AskTask(developer, Ask{ID: b.ID, Text: "which way?"}); err != nil {
		t.Fatal(err)
	}
	mustMove(t, p, coordinator, c.ID, "in-progress")
	if _, err := p.AnswerTask(coordinator, Answer{ID: b.ID, Text: "this way"}); err != nil {
		t.Fatal(err)
	}
	got := mustState(t, p).Tasks[b.ID]
	if got.Status != "awaiting-decision" || got.Deferred == nil || got.Deferred.Answer != "this way" {
		t.Fatalf("b = %s, deferred %+v, want the answer on the board and the return deferred", got.Status, got.Deferred)
	}
	if got.LastNote != "this way" {
		t.Errorf("last note = %q, want the answer", got.LastNote)
	}

	if _, err := p.MoveTask(human, Move{ID: c.ID, To: "done"}); err != nil {
		t.Fatal(err)
	}
	if got := mustState(t, p).Tasks[b.ID]; got.Status != "in-progress" {
		t.Fatalf("b = %s, want it returned", got.Status)
	}
}

func TestCoordinatorAnswerIsDeferredAndAHumanAnswerReturnsAtOnce(t *testing.T) {
	t.Parallel()
	p := deferProject(t)
	a, b := mustCreate(t, p, "a"), mustCreate(t, p, "b")
	mustMove(t, p, coordinator, a.ID, "in-progress")
	mustAsk(t, p, developer, a.ID, "which way?")
	mustMove(t, p, coordinator, b.ID, "in-progress")

	got, err := p.AnswerTask(coordinator, Answer{ID: a.ID, Text: "left"})
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != "awaiting-decision" || got.Deferred == nil {
		t.Fatalf("a = %s, deferred %v, want the return deferred", got.Status, got.Deferred)
	}
	var def TaskReturnDeferred
	if err := got.events[len(got.events)-1].DecodeData(&def); err != nil || def.Answer != "left" || !strings.Contains(def.Reason, "developer is at its limit (1 of 1): "+b.ID) {
		t.Errorf("deferral = %+v (%v)", def, err)
	}
	if strings.Contains(def.Reason, a.ID) {
		t.Errorf("reason %q names the waiting task", def.Reason)
	}

	got, err = p.AnswerTask(human, Answer{ID: a.ID, Text: "right"})
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != "in-progress" || got.Deferred != nil {
		t.Fatalf("a = %s, deferred %v, want the human's answer to return it at once", got.Status, got.Deferred)
	}
}

func countType(t *Task, typ string) int {
	n := 0
	for _, e := range t.events {
		if e.ShortType() == typ {
			n++
		}
	}
	return n
}

func TestDeferredReturnIsInTheTaskView(t *testing.T) {
	t.Parallel()
	p := deferProject(t)
	a, b := mustCreate(t, p, "a"), mustCreate(t, p, "b")
	mustMove(t, p, coordinator, a.ID, "in-progress")
	mustAsk(t, p, developer, a.ID, "which way?")
	mustMove(t, p, coordinator, b.ID, "in-progress")
	if _, err := p.AnswerTask(coordinator, Answer{ID: a.ID, Text: "left"}); err != nil {
		t.Fatal(err)
	}

	s := mustState(t, p)
	v := unwrap(p.TaskView(s, s.Tasks[a.ID], nil))
	if want := "returns to in-progress when a developer slot frees"; v.ReturnDeferred != want {
		t.Errorf("ReturnDeferred = %q, want %q", v.ReturnDeferred, want)
	}
	if got := unwrap(p.TaskView(s, s.Tasks[b.ID], nil)).ReturnDeferred; got != "" {
		t.Errorf("ReturnDeferred of a task with no deferral = %q", got)
	}
}

func TestAnAnsweredQuestionWhoseReturnIsDeferredDoesNotNeedYou(t *testing.T) {
	t.Parallel()
	p := deferProject(t)
	a, b := mustCreate(t, p, "a"), mustCreate(t, p, "b")
	mustMove(t, p, coordinator, a.ID, "in-progress")
	mustAsk(t, p, developer, a.ID, "which way?")
	mustMove(t, p, coordinator, b.ID, "in-progress")
	check := func(when string, want int) {
		t.Helper()
		s := mustState(t, p)
		if got := len(unwrap(p.NeedsYouView(s)).Questions); got != want {
			t.Errorf("%s: questions of NeedsYouView = %d, want %d", when, got, want)
		}
		if got := unwrap(p.WorkflowCounts(s))[s.Tasks[a.ID].Workflow].NeedsYou; got != want {
			t.Errorf("%s: NeedsYou count = %d, want %d", when, got, want)
		}
		if got := strings.Count(unwrap(p.needsYou(s)), "acs answer "+a.ID); got != want {
			t.Errorf("%s: answer commands in the Needs you text = %d, want %d", when, got, want)
		}
	}

	check("before the answer", 1)
	if _, err := p.AnswerTask(coordinator, Answer{ID: a.ID, Text: "left"}); err != nil {
		t.Fatal(err)
	}
	check("after the answer", 0)
}
