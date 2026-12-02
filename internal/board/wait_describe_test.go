package board

import (
	"strconv"
	"strings"
	"testing"

	"github.com/ditrytus/acs/internal/eventlog"
)

// TestDescribeWaitCutsFreeTextAtTheDefaultLength checks the general rule:
// a piece of free text over 200 characters is cut to 200, with a pointer
// at the task to read the rest; [Describe] itself is unaffected.
func TestDescribeWaitCutsFreeTextAtTheDefaultLength(t *testing.T) {
	t.Parallel()
	text := strings.Repeat("x", 250)
	e, _ := eventlog.New(TypeTaskNoted, "T-1", TaskNoted{Text: text})
	e.Actor = "developer"

	got := DescribeWait(e)
	want := strings.Repeat("x", 200) + " … (acs show T-1)"
	if !strings.HasSuffix(got, want) {
		t.Errorf("DescribeWait = %q, want it to end with %q", got, want)
	}
	if strings.Contains(got, strings.Repeat("x", 201)) {
		t.Errorf("DescribeWait = %q, must not print more than 200 of the free text", got)
	}

	full := Describe(e)
	if !strings.HasSuffix(full, text) {
		t.Errorf("Describe = %q, want the free text whole", full)
	}
}

// TestDescribeWaitDoesNotCutShortFreeText checks that DescribeWait leaves
// text at or under the cut length untouched, with no pointer appended.
func TestDescribeWaitDoesNotCutShortFreeText(t *testing.T) {
	t.Parallel()
	text := strings.Repeat("x", 200)
	e, _ := eventlog.New(TypeTaskNoted, "T-1", TaskNoted{Text: text})
	e.Actor = "developer"

	got := DescribeWait(e)
	if strings.Contains(got, "…") {
		t.Errorf("DescribeWait = %q, must not cut text of exactly 200 characters", got)
	}
	if !strings.HasSuffix(got, text) {
		t.Errorf("DescribeWait = %q, want the text whole", got)
	}
}

// TestDescribeWaitKeepsTheExtendedLengthForTaskAskedSessionStoppedAndSessionWaiting
// checks the three event types that a caller acts on directly: their free
// text is cut at 500, not 200.
func TestDescribeWaitKeepsTheExtendedLengthForTaskAskedSessionStoppedAndSessionWaiting(t *testing.T) {
	t.Parallel()
	short := strings.Repeat("x", 300)
	long := strings.Repeat("x", 600)

	cases := []struct {
		name string
		e    eventlog.Event
	}{
		{"task.asked", mustEvent(t, TypeTaskAsked, "T-1", TaskAsked{Kind: "decision", From: "in-progress", To: "awaiting-decision", Question: short})},
		{"session.stopped", mustEvent(t, TypeSessionStopped, "T-1", SessionStopped{MessageTail: short})},
		{"session.waiting", mustEvent(t, TypeSessionWaiting, "T-1", SessionWaiting{Message: short})},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := DescribeWait(c.e); strings.Contains(got, "…") {
				t.Errorf("DescribeWait = %q, must not cut %d characters at the extended length", got, len(short))
			}
		})
	}

	askLong, _ := eventlog.New(TypeTaskAsked, "T-1", TaskAsked{Kind: "decision", From: "in-progress", To: "awaiting-decision", Question: long})
	askLong.Actor = "developer"
	got := DescribeWait(askLong)
	want := strings.Repeat("x", 500) + " … (acs show T-1)"
	if !strings.HasSuffix(got, want) {
		t.Errorf("DescribeWait = %q, want it to end with %q", got, want)
	}
}

// TestDescribeWaitNeverPrintsATaskEditedValue checks that a body edit
// prints only which fields changed, never the old or the new value, no
// matter how long the value is.
func TestDescribeWaitNeverPrintsATaskEditedValue(t *testing.T) {
	t.Parallel()
	e, _ := eventlog.New(TypeTaskEdited, "T-1", TaskEdited{Body: &TaskEditText{From: strings.Repeat("a", 900), To: strings.Repeat("b", 900)}})
	e.Actor = "developer"

	got := DescribeWait(e)
	if strings.Contains(got, strings.Repeat("a", 10)) || strings.Contains(got, strings.Repeat("b", 10)) {
		t.Errorf("DescribeWait = %q, must not print the body's old or new value", got)
	}
	if !strings.Contains(got, "body changed") {
		t.Errorf("DescribeWait = %q, want it to name the changed field", got)
	}
}

// TestDescribeWaitPrintsOnlyTheTitleOfACreatedTask checks that a created
// task's body never prints, in the short output or in full: [Describe] and
// [DescribeWait] have never read TaskCreated.Body.
func TestDescribeWaitPrintsOnlyTheTitleOfACreatedTask(t *testing.T) {
	t.Parallel()
	body := strings.Repeat("b", 900)
	e, _ := eventlog.New(TypeTaskCreated, "T-1", TaskCreated{ID: "T-1", Title: "work", Body: body})
	e.Actor = "developer"

	for name, got := range map[string]string{"DescribeWait": DescribeWait(e), "Describe": Describe(e)} {
		if strings.Contains(got, body[:10]) {
			t.Errorf("%s = %q, must not print the task's body", name, got)
		}
		if !strings.Contains(got, "created **T-1** work") {
			t.Errorf("%s = %q, want the title", name, got)
		}
	}
}

func mustEvent(t *testing.T, typ, subject string, data any) eventlog.Event {
	t.Helper()
	e, err := eventlog.New(typ, subject, data)
	if err != nil {
		t.Fatal(err)
	}
	e.Actor = "developer"
	e.Sequence = strconv.Itoa(1)
	return e
}
