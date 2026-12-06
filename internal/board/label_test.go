package board

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/ditrytus/acs/internal/eventlog"
)

func TestCreateTaskWithLabelsRecordsATaskLabeledEvent(t *testing.T) {
	t.Parallel()
	p := personal(t)
	task, err := p.CreateTask(human, NewTask{Title: "work", Type: "feature", Labels: map[string]string{"initiative": "acs-96"}})
	if err != nil {
		t.Fatal(err)
	}
	if got := task.Labels["initiative"]; got != "acs-96" {
		t.Errorf("Labels[initiative] = %q, want acs-96", got)
	}
	if len(task.events) != 2 || task.events[1].ShortType() != TypeTaskLabeled {
		t.Fatalf("Events = %v, want [task.created, task.labeled]", task.events)
	}
}

func TestCreateTaskWithNoLabelsRecordsNoTaskLabeledEvent(t *testing.T) {
	t.Parallel()
	p := personal(t)
	task := mustCreate(t, p, "work")
	if len(task.events) != 1 {
		t.Fatalf("Events = %v, want only task.created", task.events)
	}
	if task.Labels == nil {
		t.Error("Labels must not be nil, even with none")
	}
}

func TestCreateTaskValidatesLabels(t *testing.T) {
	t.Parallel()
	p := personal(t)
	cases := []struct{ name, value string }{
		{"Initiative", "x"}, // upper case
		{"1nit", "x"},       // starts with a digit
		{"init tive", "x"},  // whitespace in the name
		{"init", ""},        // empty value
		{"init", "a b"},     // whitespace in the value
	}
	for _, c := range cases {
		if _, err := p.CreateTask(human, NewTask{Title: "work", Type: "feature", Labels: map[string]string{c.name: c.value}}); err == nil {
			t.Errorf("label %q=%q must be refused", c.name, c.value)
		}
	}
}

func TestEditTaskLabelSetsAndReplaces(t *testing.T) {
	t.Parallel()
	p := personal(t)
	task := mustCreate(t, p, "work")

	if _, err := p.EditTask(coordinator, Edit{ID: task.ID, Label: map[string]string{"initiative": "acs-96"}}); err != nil {
		t.Fatal(err)
	}
	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	if got := s.Tasks[task.ID].Labels["initiative"]; got != "acs-96" {
		t.Errorf("Labels[initiative] = %q, want acs-96", got)
	}

	// A second set of the same name replaces it, and leaves another name
	// untouched.
	if _, err := p.EditTask(coordinator, Edit{ID: task.ID, Label: map[string]string{"initiative": "acs-97", "repo": "acs"}}); err != nil {
		t.Fatal(err)
	}
	s, err = p.State()
	if err != nil {
		t.Fatal(err)
	}
	got := s.Tasks[task.ID].Labels
	if got["initiative"] != "acs-97" || got["repo"] != "acs" {
		t.Errorf("Labels = %v, want initiative=acs-97 repo=acs", got)
	}
}

func TestEditTaskUnlabelRemoves(t *testing.T) {
	t.Parallel()
	p := personal(t)
	task := mustCreate(t, p, "work")
	if _, err := p.EditTask(coordinator, Edit{ID: task.ID, Label: map[string]string{"initiative": "acs-96", "repo": "acs"}}); err != nil {
		t.Fatal(err)
	}

	if _, err := p.EditTask(coordinator, Edit{ID: task.ID, Unlabel: []string{"repo"}}); err != nil {
		t.Fatal(err)
	}
	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	got := s.Tasks[task.ID].Labels
	if _, ok := got["repo"]; ok {
		t.Errorf("Labels = %v, want repo removed", got)
	}
	if got["initiative"] != "acs-96" {
		t.Errorf("Labels = %v, want initiative kept", got)
	}
}

func TestEditTaskLabelChangesInAnyStatusThatIsNotDone(t *testing.T) {
	t.Parallel()
	p := personal(t)
	task := mustCreate(t, p, "work") // new: todo, owner coordinator

	if _, err := p.EditTask(coordinator, Edit{ID: task.ID, Label: map[string]string{"a": "1"}}); err != nil {
		t.Fatalf("todo: %v", err)
	}

	mustMove(t, p, coordinator, task.ID, "in-progress") // active, owner developer
	if _, err := p.EditTask(developer, Edit{ID: task.ID, Label: map[string]string{"a": "2"}}); err != nil {
		t.Fatalf("active: %v", err)
	}

	mustMove(t, p, developer, task.ID, "blocked") // frozen, owner human
	if _, err := p.EditTask(human, Edit{ID: task.ID, Label: map[string]string{"a": "3"}}); err != nil {
		t.Fatalf("frozen: %v", err)
	}

	mustMove(t, p, coordinator, task.ID, "in-progress")
	mustMove(t, p, human, task.ID, "dropped") // done
	if _, err := p.EditTask(human, Edit{ID: task.ID, Label: map[string]string{"a": "4"}}); err == nil ||
		!strings.Contains(err.Error(), "a done task is not edited") {
		t.Fatalf("done: err = %v", err)
	}
}

func TestEditTaskLabelValidatesNameAndOverlap(t *testing.T) {
	t.Parallel()
	p := personal(t)
	task := mustCreate(t, p, "work")

	if _, err := p.EditTask(coordinator, Edit{ID: task.ID, Label: map[string]string{"Bad": "x"}}); err == nil {
		t.Error("an upper-case label name must be refused")
	}
	if _, err := p.EditTask(coordinator, Edit{ID: task.ID, Unlabel: []string{"Bad"}}); err == nil {
		t.Error("an upper-case label name must be refused for --unlabel too")
	}
	if _, err := p.EditTask(coordinator, Edit{ID: task.ID, Label: map[string]string{"a": "1"}, Unlabel: []string{"a"}}); err == nil {
		t.Error("the same name in --label and --unlabel must be refused")
	}
}

func TestEditTaskLabelChangesNothingIsRefused(t *testing.T) {
	t.Parallel()
	p := personal(t)
	task := mustCreate(t, p, "work")
	if _, err := p.EditTask(coordinator, Edit{ID: task.ID, Unlabel: []string{"never-set"}}); err == nil {
		t.Error("unlabeling a name the task does not have must be refused: the edit changes nothing")
	}
}

func TestEditTaskLabelIsNotAContentEventForApprovals(t *testing.T) {
	t.Parallel()
	p := approvalProject(t)
	task := mustCreate(t, p, "work")

	if err := p.ApproveTask(human, task.ID, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := p.EditTask(coordinator, Edit{ID: task.ID, Label: map[string]string{"a": "1"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := p.MoveTask(coordinator, Move{ID: task.ID, To: "done"}); err != nil {
		t.Fatalf("a label change must not make the approval stale: %v", err)
	}
}

func TestDescribeShowsALabel(t *testing.T) {
	t.Parallel()
	e, _ := eventlog.New(TypeTaskLabeled, "T-1", TaskLabeled{Labels: map[string]string{"initiative": "acs-96"}})
	e.Actor = "developer"
	if d := Describe(e); !strings.Contains(d, "labeled **T-1**: initiative=acs-96") {
		t.Errorf("Describe = %q", d)
	}
}

func TestRenderShowsLabelsBesideTheTitle(t *testing.T) {
	t.Parallel()
	p := personal(t)
	task := mustCreate(t, p, "work")
	if _, err := p.EditTask(coordinator, Edit{ID: task.ID, Label: map[string]string{"initiative": "acs-96"}}); err != nil {
		t.Fatal(err)
	}
	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	out := mustRenderState(t, p, s)
	if !strings.Contains(out, "work `initiative=acs-96`") {
		t.Errorf("the board table has no label beside the title:\n%s", out)
	}
}

// TestFoldWithNoLabelEventsLeavesLabelsEmpty folds a log with no
// task.labeled event at all — the exact shape a BOARD.log from before this
// feature has — and proves it still folds, with an empty, non-nil Labels
// map. A BOARD.log from an earlier version must continue to fold.
func TestFoldWithNoLabelEventsLeavesLabelsEmpty(t *testing.T) {
	t.Parallel()
	created, _ := eventlog.New(TypeTaskCreated, "T-1", TaskCreated{ID: "T-1", Title: "x", Workflow: "delivery", Status: "new"})
	moved, _ := eventlog.New(TypeTaskMoved, "T-1", TaskMoved{From: "new", To: "in-progress"})
	s, err := Fold([]eventlog.Event{created, moved})
	if err != nil {
		t.Fatal(err)
	}
	if labels := s.Tasks["T-1"].Labels; labels == nil || len(labels) != 0 {
		t.Errorf("Labels = %v, want an empty, non-nil map", labels)
	}
}

// TestTaskLabeledCarriesTheFullMapNotADelta proves that a task.labeled
// event's own JSON has no "from" or "old" field: it is a full replacement
// of the label map, not a delta the way task.edited's fields are.
func TestTaskLabeledCarriesTheFullMapNotADelta(t *testing.T) {
	t.Parallel()
	e, err := eventlog.New(TypeTaskLabeled, "T-1", TaskLabeled{Labels: map[string]string{"a": "1", "b": "2"}})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(e.Data)
	if err != nil {
		t.Fatal(err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatal(err)
	}
	if _, ok := decoded["from"]; ok {
		t.Error("task.labeled must carry no delta field")
	}
	labels, ok := decoded["labels"].(map[string]any)
	if !ok || len(labels) != 2 {
		t.Errorf("labels = %v, want the full map of 2 entries", decoded["labels"])
	}
}
