package board

import (
	"strings"
	"testing"
)

func renameWorkflow(p *Project, from, to string, keepWas bool) {
	w := p.Profile.Workflows[from]
	delete(p.Profile.Workflows, from)
	p.Profile.Workflows[to] = w
	for typ, name := range p.Profile.TaskTypes {
		if name == from {
			p.Profile.TaskTypes[typ] = to
		}
	}
	if keepWas {
		w.Was = []string{from}
	}
}

func TestTaskUnderAFormerWorkflowNameIsReadAsTheRenamedWorkflow(t *testing.T) {
	t.Parallel()
	p := personal(t)
	task := mustCreate(t, p, "work")
	renameWorkflow(p, "delivery", "shipping", true)

	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	if got := s.Tasks[task.ID].Workflow; got != "shipping" {
		t.Fatalf("Workflow = %q, want shipping", got)
	}

	if err := p.NoteTask(human, task.ID, "after the rename"); err != nil {
		t.Fatal(err)
	}
	events, err := p.Log.ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if last := events[len(events)-1]; last.Subject != task.ID || last.Workflow != "shipping" {
		t.Errorf("newest event = %s workflow %q, want %s shipping", last.Subject, last.Workflow, task.ID)
	}
	if err := p.NoteTask(human, task.ID, "again"); err != nil {
		t.Fatal(err)
	}
	events, err = p.Log.ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if last := events[len(events)-1]; last.Workflow != "" {
		t.Errorf("second event workflow = %q, want none: the log already holds the new name", last.Workflow)
	}
	s, err = p.State()
	if err != nil {
		t.Fatal(err)
	}
	if got := s.Tasks[task.ID].Workflow; got != "shipping" {
		t.Errorf("after the stamp: Workflow = %q, want shipping", got)
	}
}

func TestTaskUnderAnUnknownWorkflowNameStillRefuses(t *testing.T) {
	t.Parallel()
	p := personal(t)
	task := mustCreate(t, p, "work")
	renameWorkflow(p, "delivery", "shipping", false)

	_, err := p.State()
	want := `task ` + task.ID + ` uses workflow "delivery", which profile `
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("err = %v, want it to contain %q", err, want)
	}
}
