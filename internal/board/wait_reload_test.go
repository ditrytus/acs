package board

import (
	"os"
	"strings"
	"testing"
)

const extraWorkflow = `  ops:
    initial: draft
    statuses:
      draft: {category: todo, owner: human, needs: "Shape it."}
      done:  {category: done, final: true}
    transitions:
      drop: {from: draft, to: done, restrict: human}
`

// addOpsWorkflow adds a workflow and a task type for it to the profile at path.
func addOpsWorkflow(t *testing.T, path string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := strings.Replace(string(data), "task_types: {feature: delivery}", "task_types: {feature: delivery, chore: ops}", 1)
	if err := os.WriteFile(path, []byte(text+extraWorkflow), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestWaitGoesOnWhenATaskIsCreatedInAWorkflowAddedAfterItStarted(t *testing.T) {
	p, path := describedProject(t)
	w := startWait(t, p, coordinator, WaitOptions{})

	addOpsWorkflow(t, path)
	writer, err := Load(p.Root)
	if err != nil {
		t.Fatal(err)
	}
	task, err := writer.CreateTask(human, NewTask{Title: "ops work", Type: "chore"})
	if err != nil {
		t.Fatal(err)
	}
	res := w.result(t)
	if !res.Matched || len(res.Events) != 1 || res.Events[0].Subject != task.ID {
		t.Fatalf("the wait must wake on the creation of %s: %+v", task.ID, res)
	}
}

func TestWaitKeepsTheLastGoodProfileWhenTheProfileIsBroken(t *testing.T) {
	p, path := describedProject(t)
	var errs strings.Builder
	w := startWait(t, p, coordinator, WaitOptions{Errors: &errs})

	if err := os.WriteFile(path, []byte("profile: [broken"), 0o644); err != nil {
		t.Fatal(err)
	}
	w.pass(t)
	w.pass(t)
	if n := strings.Count(errs.String(), "keeping the last good one"); n != 1 {
		t.Errorf("the broken profile was reported %d times, want once:\n%s", n, errs.String())
	}
	task := mustCreate(t, p, "work")
	if err := p.NoteTask(human, task.ID, "go ahead"); err != nil {
		t.Fatal(err)
	}
	if res := w.result(t); !res.Matched {
		t.Fatalf("the wait must go on and wake: %+v", res)
	}
}
