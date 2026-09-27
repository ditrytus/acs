package dashboard

import (
	"strings"
	"testing"

	"github.com/ditrytus/acs/internal/board"
)

// TestNewTaskDetailViewRendersLastNoteAndHistory is the rest of ACS-106's
// own acceptance criterion 2 for `GET /api/tasks/{id}`: the last note and
// each history entry's own summary each have their own _html twin,
// rendered through [linkify] — a task ID here, since [renderMarkdown]'s own
// integration with it is [TestRenderMarkdownLinkifiesBody]'s job.
func TestNewTaskDetailViewRendersLastNoteAndHistory(t *testing.T) {
	l := linker{prefix: "ACS", taskEmoji: func(id string) (string, bool) {
		if id == "ACS-1" {
			return "🐶", true
		}
		return "", false
	}}
	v := board.TaskView{
		LastNote: "see ACS-1",
		History:  []board.HistoryEntry{{Sequence: 1, Summary: "did something, see ACS-1"}},
	}
	d := newTaskDetailView(v, l)

	wantLink := `<a href="#task=ACS-1" class="task-link">🐶 ACS-1</a>`
	if !strings.Contains(d.LastNoteHTML, wantLink) {
		t.Errorf("LastNoteHTML = %q, want it to contain %q", d.LastNoteHTML, wantLink)
	}
	if len(d.History) != 1 || !strings.Contains(d.History[0].SummaryHTML, wantLink) {
		t.Errorf("History[0].SummaryHTML = %+v, want it to contain %q", d.History, wantLink)
	}
}

// TestTaskColumnDrawsAnInterruptedTaskWhereItReturns checks where the
// picture draws a task's chip (taskListItem.Column): its own status,
// unless it waits in an interrupt, when it is the status it returns to
// instead — the rule ACS-73 gives for "a frozen status with an interrupt
// kind is not a box: its tasks are drawn in the status they return to".
func TestTaskColumnDrawsAnInterruptedTaskWhereItReturns(t *testing.T) {
	cases := []struct {
		name, status, returnTo, want string
	}{
		{"not interrupted", "review", "", "review"},
		{"waits in a decision interrupt", "awaiting-decision", "review", "review"},
		{"waits in a task interrupt", "awaiting-task", "in-progress", "in-progress"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := taskColumn(c.status, c.returnTo); got != c.want {
				t.Errorf("taskColumn(%q, %q) = %q, want %q", c.status, c.returnTo, got, c.want)
			}
		})
	}
}
