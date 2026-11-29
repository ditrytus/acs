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
	d := newTaskDetailView(v, &board.Task{}, l)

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

const agentText = "**Options:**\n- one\n- two\n```\nacs move X\n```"

func TestNeedsYouViewRendersMarkdown(t *testing.T) {
	v := newNeedsYouView(board.NeedsYouView{
		Waiting:     []board.WaitingView{{ID: "T-1", Message: agentText}},
		Needs:       []board.NeedsTaskView{{ID: "T-1", Needs: agentText, Excerpt: agentText}},
		Questions:   []board.QuestionView{{ID: "T-1", Question: agentText}},
		Assumptions: []board.AssumptionView{{ID: "T-1", Text: agentText}},
	}, linker{})
	for name, got := range map[string]string{
		"message_html":  v.Waiting[0].MessageHTML,
		"needs_html":    v.Needs[0].NeedsHTML,
		"excerpt_html":  v.Needs[0].ExcerptHTML,
		"question_html": v.Questions[0].QuestionHTML,
		"text_html":     v.Assumptions[0].TextHTML,
	} {
		for _, want := range []string{"<strong>Options:</strong>", "<ul>", "<pre><code>acs move X</code></pre>"} {
			if !strings.Contains(got, want) {
				t.Errorf("%s = %q, want it to contain %q", name, got, want)
			}
		}
	}
}

func TestSummaryHTMLMovesAMarkedUpNoteUnderTheLine(t *testing.T) {
	summary := "#5 12:00 developer noted on **T-1**: " + "**Options:** one two"
	line, block := summaryHTML(summary, "**Options:**\none two", linker{})
	if strings.Contains(line, "Options") || !strings.Contains(block, "<strong>Options:</strong>") || !strings.Contains(block, "<br>") {
		t.Errorf("line = %q, block = %q; the note must leave the line and render as a block", line, block)
	}

	plain := "#5 12:00 developer noted on **T-1**: just words"
	line, block = summaryHTML(plain, "just words", linker{})
	if block != "" || !strings.Contains(line, "just words") {
		t.Errorf("line = %q, block = %q; a plain one-line note stays in its line", line, block)
	}
}

func TestStopTailCutInsideAFenceStillCloses(t *testing.T) {
	_, block := summaryHTML("x finished a turn: a", "see:\n```\nacs move", linker{})
	if !strings.Contains(block, "<pre><code>acs move</code></pre>") {
		t.Errorf("block = %q, want a closed fence", block)
	}
}

func TestSummaryHTMLBoldsATaskIDAndNothingElse(t *testing.T) {
	l := linker{prefix: "D", taskEmoji: func(string) (string, bool) { return "x", true }}
	id := `<strong><a href="#task=D-1" class="task-link">x D-1</a></strong>`
	cases := []struct{ summary, want string }{
		{"created **D-1** Once", "created " + id + " Once"},
		{"noted on **D-1**: (**x [y](https://e.com/a**)", "noted on " + id + `: (**x <a href="https://e.com/a**" target="_blank" rel="noopener noreferrer">y</a>`},
		{"created **D-1** **urgent** fix", "created " + id + " **urgent** fix"},
		{"started a turn for the project: `echo **x**`", "started a turn for the project: `echo **x**`"},
	}
	for _, c := range cases {
		if line, _ := summaryHTML(c.summary, "", l); line != c.want {
			t.Errorf("summaryHTML(%q) = %q, want %q", c.summary, line, c.want)
		}
	}
}
