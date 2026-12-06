package board

import (
	"slices"
	"strings"
	"testing"

	"github.com/ditrytus/acs/internal/eventlog"
)

func TestCreateWithPriority(t *testing.T) {
	t.Parallel()
	p := personal(t)
	n := 3
	task, err := p.CreateTask(human, NewTask{Title: "work", Type: "feature", Priority: &n})
	if err != nil {
		t.Fatal(err)
	}
	if task.Priority == nil || *task.Priority != 3 {
		t.Fatalf("priority = %v, want 3", task.Priority)
	}

	zero := 0
	if _, err := p.CreateTask(human, NewTask{Title: "x", Type: "feature", Priority: &zero}); err == nil ||
		!strings.Contains(err.Error(), "priority must be 1 or more") {
		t.Errorf("err = %v", err)
	}
}

func TestEditSetsAndClearsPriority(t *testing.T) {
	t.Parallel()
	p := personal(t)
	task := mustCreate(t, p, "work")
	if task.Priority != nil {
		t.Fatalf("a new task must have no priority: %v", task.Priority)
	}

	two := 2
	edited, err := p.EditTask(coordinator, Edit{ID: task.ID, Priority: &two, SetPriority: true})
	if err != nil {
		t.Fatal(err)
	}
	if edited.Priority == nil || *edited.Priority != 2 {
		t.Fatalf("priority = %v, want 2", edited.Priority)
	}

	last := edited.events[len(edited.events)-1]
	var d TaskEdited
	if err := last.DecodeData(&d); err != nil {
		t.Fatal(err)
	}
	if d.Priority == nil || d.Priority.From != nil || d.Priority.To == nil || *d.Priority.To != 2 {
		t.Errorf("priority delta = %+v", d.Priority)
	}

	edited, err = p.EditTask(coordinator, Edit{ID: task.ID, SetPriority: true}) // Priority left nil: clears it
	if err != nil {
		t.Fatal(err)
	}
	if edited.Priority != nil {
		t.Fatalf("priority = %v, want none", edited.Priority)
	}

	zero := 0
	if _, err := p.EditTask(coordinator, Edit{ID: task.ID, Priority: &zero, SetPriority: true}); err == nil ||
		!strings.Contains(err.Error(), "priority must be 1 or more") {
		t.Errorf("err = %v", err)
	}

	if _, err := p.EditTask(coordinator, Edit{ID: task.ID}); err == nil || !strings.Contains(err.Error(), "at least one") {
		t.Errorf("no field: err = %v", err)
	}
}

// TestEditPriorityChangesInAnyStatusThatIsNotDone proves the one exception
// that a priority edit gets over the todo-only rule of the other fields.
func TestEditPriorityChangesInAnyStatusThatIsNotDone(t *testing.T) {
	t.Parallel()
	p := personal(t)
	task := mustCreate(t, p, "work") // new: todo, owner coordinator

	one := 1
	if _, err := p.EditTask(coordinator, Edit{ID: task.ID, Priority: &one, SetPriority: true}); err != nil {
		t.Fatalf("todo: %v", err)
	}

	mustMove(t, p, coordinator, task.ID, "in-progress") // active, owner developer
	two := 2
	if _, err := p.EditTask(developer, Edit{ID: task.ID, Priority: &two, SetPriority: true}); err != nil {
		t.Fatalf("active: %v", err)
	}
	if _, err := p.EditTask(developer, Edit{ID: task.ID, Title: "x", SetTitle: true}); err != nil {
		t.Fatalf("title in active: %v", err)
	}

	mustMove(t, p, developer, task.ID, "blocked") // frozen, owner human
	three := 3
	if _, err := p.EditTask(human, Edit{ID: task.ID, Priority: &three, SetPriority: true}); err != nil {
		t.Fatalf("frozen: %v", err)
	}

	mustMove(t, p, coordinator, task.ID, "in-progress")
	mustMove(t, p, human, task.ID, "dropped") // done
	four := 4
	if _, err := p.EditTask(human, Edit{ID: task.ID, Priority: &four, SetPriority: true}); err == nil ||
		!strings.Contains(err.Error(), "a done task is not edited") {
		t.Fatalf("done: err = %v", err)
	}
}

func TestEditPriorityAloneDoesNotMakeAnApprovalStale(t *testing.T) {
	t.Parallel()
	p := approvalProject(t)
	task := mustCreate(t, p, "work") // new: todo, owner coordinator

	if err := p.ApproveTask(human, task.ID, ""); err != nil {
		t.Fatal(err)
	}
	one := 1
	if _, err := p.EditTask(coordinator, Edit{ID: task.ID, Priority: &one, SetPriority: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := p.MoveTask(coordinator, Move{ID: task.ID, To: "done"}); err != nil {
		t.Fatalf("a priority-only edit must not stale the approval: %v", err)
	}
}

// TestPriorityBridgesFromTheLatestOldNote proves the one-time bridge from
// the log that already used the "priority: N" note convention (d06).
func TestPriorityBridgesFromTheLatestOldNote(t *testing.T) {
	t.Parallel()
	p := personal(t)
	task := mustCreate(t, p, "work")

	if err := p.NoteTask(human, task.ID, "priority: 9"); err != nil {
		t.Fatal(err)
	}
	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	got, err := s.Task(task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Priority == nil || *got.Priority != 9 {
		t.Fatalf("priority = %v, want 9", got.Priority)
	}

	if err := p.NoteTask(human, task.ID, "priority: 3"); err != nil {
		t.Fatal(err)
	}
	s, err = p.State()
	if err != nil {
		t.Fatal(err)
	}
	got, err = s.Task(task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Priority == nil || *got.Priority != 3 {
		t.Fatalf("priority must follow the latest note: got %v, want 3", got.Priority)
	}
}

// TestPriorityFieldStopsAnOldNoteFromCounting proves that once a task's
// priority field is touched, a later "priority: N" note has no effect.
func TestPriorityFieldStopsAnOldNoteFromCounting(t *testing.T) {
	t.Parallel()
	p := personal(t)
	task := mustCreate(t, p, "work")

	if err := p.NoteTask(human, task.ID, "priority: 9"); err != nil {
		t.Fatal(err)
	}
	two := 2
	if _, err := p.EditTask(coordinator, Edit{ID: task.ID, Priority: &two, SetPriority: true}); err != nil {
		t.Fatal(err)
	}
	if err := p.NoteTask(human, task.ID, "priority: 40"); err != nil {
		t.Fatal(err)
	}

	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	got, err := s.Task(task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Priority == nil || *got.Priority != 2 {
		t.Fatalf("a note must not override the real field: priority = %v, want 2", got.Priority)
	}
}

// TestClearingPriorityStopsAnOldNoteFromCounting proves that an explicit
// clear (acs edit --priority none) also touches the field, so a later
// "priority: N" note does not bring the priority back.
func TestClearingPriorityStopsAnOldNoteFromCounting(t *testing.T) {
	t.Parallel()
	p := personal(t)
	task := mustCreate(t, p, "work")

	if err := p.NoteTask(human, task.ID, "priority: 9"); err != nil {
		t.Fatal(err)
	}
	if _, err := p.EditTask(coordinator, Edit{ID: task.ID, SetPriority: true}); err != nil {
		t.Fatal(err)
	}
	if err := p.NoteTask(human, task.ID, "priority: 40"); err != nil {
		t.Fatal(err)
	}

	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	got, err := s.Task(task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Priority != nil {
		t.Fatalf("priority = %v, want none", got.Priority)
	}
}

func TestDescribeAndDescribeFullShowAPriorityChange(t *testing.T) {
	t.Parallel()
	three := 3
	e, _ := eventlog.New(TypeTaskEdited, "T-1", TaskEdited{
		Priority: &TaskEditPriority{To: &three},
	})
	e.Actor = "human"
	d := Describe(e)
	if !strings.Contains(d, "edited **T-1**: priority changed") {
		t.Errorf("Describe = %q", d)
	}
	full := DescribeFull(e)
	if !strings.Contains(full, "priority: none -> 3") {
		t.Errorf("DescribeFull = %q", full)
	}
}

func TestComparePrioritySortsNoneLastThenByIDNumerically(t *testing.T) {
	t.Parallel()
	one, two := 1, 2
	a := &Task{ID: "T-2", Priority: &two}
	b := &Task{ID: "T-1", Priority: &one}
	c := &Task{ID: "T-10"}
	d := &Task{ID: "T-9"}
	tasks := []*Task{a, c, b, d}
	slices.SortStableFunc(tasks, comparePriority)

	var got []string
	for _, t := range tasks {
		got = append(got, t.ID)
	}
	want := []string{"T-1", "T-2", "T-9", "T-10"}
	if !slices.Equal(got, want) {
		t.Errorf("order = %v, want %v", got, want)
	}
}

func TestSortTaskViewsForListGroupsByCategoryThenPriorityThenID(t *testing.T) {
	t.Parallel()
	p := personal(t)
	one, two, three := 1, 2, 3

	todoHigh := mustCreate(t, p, "todo high")
	todoLow := mustCreate(t, p, "todo low")
	active := mustCreate(t, p, "active")

	if _, err := p.EditTask(coordinator, Edit{ID: todoHigh.ID, Priority: &one, SetPriority: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := p.EditTask(coordinator, Edit{ID: todoLow.ID, Priority: &two, SetPriority: true}); err != nil {
		t.Fatal(err)
	}
	mustMove(t, p, coordinator, active.ID, "in-progress")
	if _, err := p.EditTask(developer, Edit{ID: active.ID, Priority: &three, SetPriority: true}); err != nil {
		t.Fatal(err)
	}

	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	var views []TaskView
	for _, id := range s.Order {
		views = append(views, mustTaskView(t, p, s, s.Tasks[id], nil))
	}
	SortTaskViewsForList(views)
	var got []string
	for _, v := range views {
		got = append(got, v.ID)
	}
	// active's category sorts before todo's, no matter the priority number.
	want := []string{active.ID, todoHigh.ID, todoLow.ID}
	if !slices.Equal(got, want) {
		t.Errorf("order = %v, want %v", got, want)
	}
}

func TestBoardToDoTableHasThePriorityColumnAndSortsByIt(t *testing.T) {
	t.Parallel()
	p := personal(t)
	one, two := 1, 2

	low := mustCreate(t, p, "low")
	high := mustCreate(t, p, "high")
	none := mustCreate(t, p, "none")

	if _, err := p.EditTask(coordinator, Edit{ID: low.ID, Priority: &two, SetPriority: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := p.EditTask(coordinator, Edit{ID: high.ID, Priority: &one, SetPriority: true}); err != nil {
		t.Fatal(err)
	}

	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	out := mustRenderState(t, p, s)
	todo := out[strings.Index(out, "## To do"):]
	if !strings.Contains(todo, "| Task | Priority | Title |") {
		t.Errorf("the To do table has no Priority column:\n%s", todo)
	}
	active := out[strings.Index(out, "## Active"):strings.Index(out, "## To do")]
	if strings.Contains(active, "Priority") {
		t.Errorf("the Active table must not have a Priority column:\n%s", active)
	}

	ihigh, ilow, inone := strings.Index(todo, high.ID), strings.Index(todo, low.ID), strings.Index(todo, none.ID)
	if !(ihigh < ilow && ilow < inone) {
		t.Errorf("the To do table must be sorted priority 1, 2, then none:\n%s", todo)
	}
}
