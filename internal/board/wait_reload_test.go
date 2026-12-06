package board

import (
	"os"
	"strings"
	"testing"
)

func TestWaitGoesOnWhenATaskIsCreatedInAWorkflowAddedAfterItStarted(t *testing.T) {
	p, path := describedProject(t)
	w := startWait(t, p, coordinator, WaitOptions{})

	writeProfileWith(t, path, "one", true)
	writer, err := Load(p.Root)
	if err != nil {
		t.Fatal(err)
	}
	task := mustCreateType(t, writer, "extra work", "extra")

	res := w.result(t)
	if !res.Matched || len(res.Events) != 1 || res.Events[0].Subject != task.ID {
		t.Fatalf("the wait must wake on the creation of %s: %+v", task.ID, res)
	}
}

func TestWaitSeesAProfileChangedBeforeItStarted(t *testing.T) {
	p, path := describedProject(t)
	writeProfileWith(t, path, "one", true)
	writer, err := Load(p.Root)
	if err != nil {
		t.Fatal(err)
	}
	task := mustCreateType(t, writer, "extra work", "extra")

	res, err := p.Wait(coordinator, WaitOptions{After: 0, AfterSet: true, Poll: fastPoll, Timeout: hangLimit})
	if err != nil {
		t.Fatalf("the first pass must read the profile that the caller loaded before the change: %v", err)
	}
	if !res.Matched || res.Events[len(res.Events)-1].Subject != task.ID {
		t.Fatalf("unexpected result: %+v", res)
	}
}

func TestWaitReadsTheProfileAfterTheLog(t *testing.T) {
	p, path := describedProject(t)
	events, err := p.Log.ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	var task *Task
	// The pass has read the log when it loads the profile. A writer changes
	// the profile and creates a task in the new workflow at that moment, so
	// that the log of the pass does not have the task.
	p.loadForReload = func(root string) (*Project, error) {
		loaded, err := Load(root)
		if task == nil {
			writeProfileWith(t, path, "one", true)
			writer, werr := Load(root)
			if werr != nil {
				t.Fatal(werr)
			}
			task = mustCreateType(t, writer, "extra work", "extra")
		}
		return loaded, err
	}
	res, err := p.Wait(coordinator, WaitOptions{After: lastSeq(events), AfterSet: true, Poll: fastPoll, Timeout: hangLimit})
	if err != nil {
		t.Fatalf("the wait must fold the log it read with a profile as new as that log: %v", err)
	}
	if !res.Matched || len(res.Events) != 1 || res.Events[0].Subject != task.ID {
		t.Fatalf("the wait must wake on the creation of %s: %+v", task.ID, res)
	}
}

func TestWaitKeepsTheLastGoodProfileWhenTheProfileIsBroken(t *testing.T) {
	p, path := describedProject(t)
	var errs strings.Builder
	w := startWait(t, p, coordinator, WaitOptions{Errors: &errs})

	// A rename, so that no turn of the wait reads a half-written file, which
	// is a second error.
	if err := os.WriteFile(path+".new", []byte("profile: [broken"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(path+".new", path); err != nil {
		t.Fatal(err)
	}
	w.pass(t)
	w.pass(t)
	if n := strings.Count(errs.String(), "keeping the last good one"); n != 1 {
		t.Errorf("the broken profile was reported %d times, want once:\n%s", n, errs.String())
	}
	task := mustCreate(t, p, "work")
	if res := w.result(t); !res.Matched || res.Events[0].Subject != task.ID {
		t.Fatalf("the wait must go on and wake: %+v", res)
	}
}

func TestWaitKeepsTheLastGoodProfileWhenTheNewOneDoesNotAgreeWithTheLog(t *testing.T) {
	p, path := describedProject(t)
	writeProfileWith(t, path, "one", true)
	writer, err := Load(p.Root)
	if err != nil {
		t.Fatal(err)
	}
	mustCreateType(t, writer, "extra work", "extra")
	p, err = Load(p.Root)
	if err != nil {
		t.Fatal(err)
	}
	var errs strings.Builder
	events, err := p.Log.ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	w := startWait(t, p, coordinator, WaitOptions{After: lastSeq(events), AfterSet: true, Errors: &errs})

	writeProfileWith(t, path, "one", false)
	w.pass(t)
	w.pass(t)
	if n := strings.Count(errs.String(), "does not agree with the log"); n != 1 {
		t.Errorf("the profile that lost a workflow was reported %d times, want once:\n%s", n, errs.String())
	}
}
