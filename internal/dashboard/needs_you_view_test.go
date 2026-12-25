package dashboard

import (
	"strings"
	"testing"

	"github.com/ditrytus/acs/internal/board"
)

// TestNewNeedsYouViewRendersEveryField is ACS-106's own acceptance
// criterion 2 for `GET /api/needs-you`: every field the "Needs you" column
// shows as text — a waiting message, a needs line, an excerpt, a question
// and an assumption's text — has its own _html twin, rendered through
// [linkify]. A field [newNeedsYouView] adds later belongs in this table
// too, so it is never missed by accident.
func TestNewNeedsYouViewRendersEveryField(t *testing.T) {
	const url = "http://example.com"
	in := board.NeedsYouView{
		Waiting: []board.WaitingView{
			{ID: "T-1", Title: "a task", Agent: "developer", Message: "see " + url},
		},
		Needs: []board.NeedsTaskView{
			{ID: "T-2", Title: "a task", Status: "review", Needs: "see " + url, Excerpt: "see " + url},
		},
		Questions: []board.QuestionView{
			{ID: "T-3", Actor: "human", Question: "see " + url},
		},
		Assumptions: []board.AssumptionView{
			{ID: "T-4", Sequence: 1, Actor: "human", Text: "see " + url},
		},
	}
	out := newNeedsYouView(in, linker{})

	wantLink := `<a href="` + url + `" target="_blank" rel="noopener noreferrer">` + url + `</a>`
	cases := []struct{ name, got string }{
		{"waiting message", out.Waiting[0].MessageHTML},
		{"needs line", out.Needs[0].NeedsHTML},
		{"excerpt", out.Needs[0].ExcerptHTML},
		{"question", out.Questions[0].QuestionHTML},
		{"assumption text", out.Assumptions[0].TextHTML},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if !strings.Contains(c.got, wantLink) {
				t.Errorf("%s = %q, want it to contain %q", c.name, c.got, wantLink)
			}
		})
	}
}

// TestNewNeedsYouViewKeepsTheFailedMoves checks that `GET /api/needs-you`
// carries the failed moves of [board.NeedsYouView].
func TestNewNeedsYouViewKeepsTheFailedMoves(t *testing.T) {
	in := board.NeedsYouView{Failed: []board.FailedMoveView{
		{ID: "T-5", Title: "a task", Status: "review", On: "merged", To: "done", Action: "free-worktree", Output: "the worktree has changes"},
	}}
	out := newNeedsYouView(in, linker{})
	if len(out.Failed) != 1 || out.Failed[0].Output != "the worktree has changes" {
		t.Fatalf("Failed = %+v, want the failed move of the view", out.Failed)
	}
}
