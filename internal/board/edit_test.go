package board

import (
	"slices"
	"strings"
	"testing"

	"github.com/ditrytus/acs/internal/eventlog"
)

func TestEditChangesTitleBodyAndBlockers(t *testing.T) {
	t.Parallel()
	p := personal(t)
	blocker := mustCreate(t, p, "the blocker")
	task := mustCreate(t, p, "work")

	edited, err := p.EditTask(coordinator, Edit{
		ID: task.ID, Title: "new title", SetTitle: true,
		Body: "new body", SetBody: true,
		BlockedBy: []string{blocker.ID}, SetBlockedBy: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if edited.Title != "new title" || edited.Body != "new body" || !slices.Equal(edited.BlockedBy, []string{blocker.ID}) {
		t.Fatalf("task = %+v", edited)
	}

	last := edited.Events[len(edited.Events)-1]
	if last.ShortType() != TypeTaskEdited {
		t.Fatalf("last event = %s", last.ShortType())
	}
	var d TaskEdited
	if err := last.DecodeData(&d); err != nil {
		t.Fatal(err)
	}
	if d.Title == nil || d.Title.From != "work" || d.Title.To != "new title" {
		t.Errorf("title delta = %+v", d.Title)
	}
	if d.Body == nil || d.Body.From != "" || d.Body.To != "new body" {
		t.Errorf("body delta = %+v", d.Body)
	}
	if d.BlockedBy == nil || len(d.BlockedBy.From) != 0 || !slices.Equal(d.BlockedBy.To, []string{blocker.ID}) {
		t.Errorf("blocked_by delta = %+v", d.BlockedBy)
	}
}

func TestEditAddAndRemoveBlocker(t *testing.T) {
	t.Parallel()
	p := personal(t)
	a := mustCreate(t, p, "a")
	b := mustCreate(t, p, "b")
	task := mustCreate(t, p, "work", a.ID)

	edited, err := p.EditTask(coordinator, Edit{ID: task.ID, AddBlockedBy: []string{b.ID}})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(edited.BlockedBy, []string{a.ID, b.ID}) {
		t.Fatalf("blocked by = %v", edited.BlockedBy)
	}

	edited, err = p.EditTask(coordinator, Edit{ID: task.ID, RemoveBlockedBy: []string{a.ID}})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(edited.BlockedBy, []string{b.ID}) {
		t.Fatalf("blocked by = %v", edited.BlockedBy)
	}

	if _, err := p.EditTask(coordinator, Edit{ID: task.ID, BlockedBy: []string{}, SetBlockedBy: true, AddBlockedBy: []string{a.ID}}); err == nil {
		t.Error("--blocked-by combined with --add-blocker must be refused")
	}
}

func lastEdit(t *testing.T, task *Task) TaskEdited {
	t.Helper()
	var d TaskEdited
	for i := len(task.Events) - 1; i >= 0; i-- {
		if task.Events[i].ShortType() == TypeTaskEdited {
			if err := task.Events[i].DecodeData(&d); err != nil {
				t.Fatal(err)
			}
			return d
		}
	}
	t.Fatal("no task.edited event")
	return d
}

func TestEditRefusesADoneTaskInEveryField(t *testing.T) {
	t.Parallel()
	p := personal(t)
	other := mustCreate(t, p, "other")
	task := mustCreate(t, p, "work")
	mustMove(t, p, coordinator, task.ID, "in-progress")
	mustMove(t, p, human, task.ID, "dropped")

	one := 1
	edits := map[string]Edit{
		"title":    {ID: task.ID, Title: "x", SetTitle: true},
		"body":     {ID: task.ID, Body: "x", SetBody: true},
		"blockers": {ID: task.ID, AddBlockedBy: []string{other.ID}},
		"priority": {ID: task.ID, Priority: &one, SetPriority: true},
		"labels":   {ID: task.ID, Label: map[string]string{"a": "1"}},
	}
	want := task.ID + " is done; a done task is not edited"
	for name, e := range edits {
		if _, err := p.EditTask(human, e); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: err = %v, want %q", name, err, want)
		}
	}
}

func TestEditAnyActorInAnyStatusRecordsOverrideWhenNotOwner(t *testing.T) {
	t.Parallel()
	p := personal(t)
	architect := Actor{Name: "architect"}
	blocker := mustCreate(t, p, "blocker")
	task := mustCreate(t, p, "work") // new, owner coordinator

	// A coordinator adds a blocker to a task in new: its own status.
	got, err := p.EditTask(coordinator, Edit{ID: task.ID, AddBlockedBy: []string{blocker.ID}})
	if err != nil {
		t.Fatal(err)
	}
	if lastEdit(t, got).Override {
		t.Error("the owner's edit must not be an override")
	}
	// An architect adds a blocker to a task in new: not its status.
	got, err = p.EditTask(architect, Edit{ID: task.ID, RemoveBlockedBy: []string{blocker.ID}})
	if err != nil {
		t.Fatal(err)
	}
	if !lastEdit(t, got).Override {
		t.Error("a non-owner's edit must be an override")
	}

	mustMove(t, p, coordinator, task.ID, "in-progress")
	// A developer edits the body of its own running task.
	got, err = p.EditTask(developer, Edit{ID: task.ID, Body: "refreshed", SetBody: true})
	if err != nil {
		t.Fatal(err)
	}
	if d := lastEdit(t, got); d.Override || d.Body == nil {
		t.Errorf("developer on own task: %+v", d)
	}
	// An architect sets a label on a running task.
	got, err = p.EditTask(architect, Edit{ID: task.ID, Label: map[string]string{"env": "dev"}})
	if err != nil {
		t.Fatal(err)
	}
	var lv TaskLabeled
	if err := got.Events[len(got.Events)-1].DecodeData(&lv); err != nil {
		t.Fatal(err)
	}
	if !lv.Override || lv.Labels["env"] != "dev" {
		t.Errorf("label event = %+v", lv)
	}

	// Parked (frozen): the architect edits the body, the human the title.
	mustMove(t, p, developer, task.ID, "blocked")
	got, err = p.EditTask(architect, Edit{ID: task.ID, Body: "parked", SetBody: true})
	if err != nil {
		t.Fatal(err)
	}
	if !lastEdit(t, got).Override {
		t.Error("architect on a parked task must be an override")
	}
	got, err = p.EditTask(human, Edit{ID: task.ID, Title: "by human", SetTitle: true})
	if err != nil {
		t.Fatal(err)
	}
	if d := lastEdit(t, got); d.Override != (p.Status(got).Owner != "human") || d.Title == nil {
		t.Errorf("human edit: %+v", d)
	}
}

func TestEditBlockersValidateExistenceSelfAndCycle(t *testing.T) {
	t.Parallel()
	p := personal(t)
	a := mustCreate(t, p, "a")
	b := mustCreate(t, p, "b")

	if _, err := p.EditTask(coordinator, Edit{ID: a.ID, BlockedBy: []string{"T-9"}, SetBlockedBy: true}); err == nil ||
		!strings.Contains(err.Error(), "T-9 does not exist") {
		t.Fatalf("missing blocker: err = %v", err)
	}
	if _, err := p.EditTask(coordinator, Edit{ID: a.ID, BlockedBy: []string{a.ID}, SetBlockedBy: true}); err == nil ||
		!strings.Contains(err.Error(), "a task cannot block on itself") {
		t.Fatalf("self block: err = %v", err)
	}

	if _, err := p.EditTask(coordinator, Edit{ID: a.ID, BlockedBy: []string{b.ID}, SetBlockedBy: true}); err != nil {
		t.Fatal(err)
	}
	_, err := p.EditTask(coordinator, Edit{ID: b.ID, BlockedBy: []string{a.ID}, SetBlockedBy: true})
	if err == nil || !strings.Contains(err.Error(), "a cycle: "+b.ID+" -> "+a.ID+" -> "+b.ID) {
		t.Fatalf("cycle: err = %v", err)
	}
}

func TestEditRequiresAtLeastOneFieldAndAnActualChange(t *testing.T) {
	t.Parallel()
	p := personal(t)
	task := mustCreate(t, p, "work")

	if _, err := p.EditTask(coordinator, Edit{ID: task.ID}); err == nil || !strings.Contains(err.Error(), "at least one") {
		t.Fatalf("no field: err = %v", err)
	}
	if _, err := p.EditTask(coordinator, Edit{ID: task.ID, Title: task.Title, SetTitle: true}); err == nil ||
		!strings.Contains(err.Error(), "changes nothing") {
		t.Fatalf("no-op title: err = %v", err)
	}
	if _, err := p.EditTask(coordinator, Edit{ID: task.ID, Title: "  ", SetTitle: true}); err == nil ||
		!strings.Contains(err.Error(), "title is empty") {
		t.Fatalf("blank title: err = %v", err)
	}
}

func TestEditAfterApprovalMakesItStale(t *testing.T) {
	t.Parallel()
	p := approvalProject(t)
	task := mustCreate(t, p, "work")

	if err := p.ApproveTask(human, task.ID, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := p.EditTask(coordinator, Edit{ID: task.ID, Title: "changed", SetTitle: true}); err != nil {
		t.Fatal(err)
	}

	_, err := p.MoveTask(coordinator, Move{ID: task.ID, To: "done"})
	if err == nil {
		t.Fatal("an edit from a different actor must make the approval stale")
	}
	for _, want := range []string{"the approval from human", "is stale", "coordinator edited on " + task.ID, "approve again"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("err = %v, want it to contain %q", err, want)
		}
	}

	if err := p.ApproveTask(human, task.ID, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := p.EditTask(human, Edit{ID: task.ID, Title: "changed again", SetTitle: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := p.MoveTask(coordinator, Move{ID: task.ID, To: "done"}); err != nil {
		t.Fatalf("the approver's own edit must not make its approval stale: %v", err)
	}
}

func TestDescribeShowsWhichFieldsAnEditChanged(t *testing.T) {
	t.Parallel()
	e, _ := eventlog.New(TypeTaskEdited, "T-1", TaskEdited{
		Title:     &TaskEditText{From: "old", To: "new"},
		BlockedBy: &TaskEditBlockedBy{To: []string{"T-2"}},
		Override:  true,
	})
	e.Actor = "human"
	d := Describe(e)
	if !strings.Contains(d, "edited **T-1**: title, blockers changed") || !strings.Contains(d, "(override)") {
		t.Errorf("Describe = %q", d)
	}
	if strings.Contains(d, "old") || strings.Contains(d, "new") {
		t.Errorf("Describe must not print the field values: %q", d)
	}
}

func TestDescribeFullPrintsTheOldAndNewValues(t *testing.T) {
	t.Parallel()
	e, _ := eventlog.New(TypeTaskEdited, "T-1", TaskEdited{
		Title:     &TaskEditText{From: "old title", To: "new title"},
		Body:      &TaskEditText{From: "old body", To: "new body"},
		BlockedBy: &TaskEditBlockedBy{To: []string{"T-2"}},
	})
	e.Actor = "human"
	d := DescribeFull(e)
	for _, want := range []string{`"old title" -> "new title"`, "none -> T-2", "old body", "new body"} {
		if !strings.Contains(d, want) {
			t.Errorf("DescribeFull = %q, want it to contain %q", d, want)
		}
	}
}

func TestCreateRefusesASelfBlock(t *testing.T) {
	t.Parallel()
	p := personal(t)
	if _, err := p.CreateTask(human, NewTask{ID: "T-9", Title: "x", Type: "feature", BlockedBy: []string{"T-9"}}); err == nil ||
		!strings.Contains(err.Error(), "a task cannot block on itself") {
		t.Errorf("err = %v", err)
	}
}
