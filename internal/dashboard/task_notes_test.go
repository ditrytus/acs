package dashboard

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/ditrytus/acs/internal/board"
	"github.com/ditrytus/acs/internal/eventlog"
)

func detailOf(t *testing.T, s *Server, id string) (d struct {
	Notes []struct {
		Sequence int    `json:"sequence"`
		Actor    string `json:"actor"`
		Kind     string `json:"kind"`
		HTML     string `json:"html"`
		State    string `json:"state"`
		Question *struct {
			Sequence int    `json:"sequence"`
			LineHTML string `json:"line_html"`
		} `json:"question"`
		ReasonHTML string `json:"reason_html"`
		ClosedBy   string `json:"closed_by"`
	} `json:"notes"`
	History []struct {
		Type     string `json:"type"`
		LineHTML string `json:"line_html"`
	} `json:"history"`
}) {
	t.Helper()
	status, body := get(t, s, "/api/tasks/"+id)
	if status != 200 {
		t.Fatalf("status = %d: %s", status, body)
	}
	if err := json.Unmarshal([]byte(body), &d); err != nil {
		t.Fatal(err)
	}
	return d
}

func TestTaskDetailNotes(t *testing.T) {
	p, _, id := fixture(t)
	human := board.Actor{Name: "human"}
	developer := board.Actor{Name: "developer", Session: "sess-1"}
	ok := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	appendEvent := func(typ, actor string, data any) {
		t.Helper()
		_, err := p.Log.Transact(func([]eventlog.Event) ([]eventlog.Event, error) {
			e, err := eventlog.New(typ, id, data)
			e.Actor = actor
			return []eventlog.Event{e}, err
		})
		ok(err)
	}

	ok(p.NoteTask(developer, id, "- one\n- two"))
	appendEvent(board.TypeTaskAsked, "developer", board.TaskAsked{Kind: "decision", From: "review", To: "awaiting-decision", Question: "## Which **port**?\n\nSay a number."})
	if state := detailOf(t, newTestServer(t, p), id).Notes; state[len(state)-1].State != "open" {
		t.Errorf("an unanswered question that waits = %+v", state[len(state)-1])
	}
	appendEvent(board.TypeTaskReturnDeferred, "coordinator", board.TaskReturnDeferred{From: "awaiting-decision", To: "review", Reason: "the limit", Answer: "8080"})
	appendEvent(board.TypeTaskAnswered, "system", board.TaskAnswered{From: "awaiting-decision", To: "review", Answer: "8080"})
	ok(p.AssumeTask(developer, id, "Port 9000"))
	seqs := detailOf(t, newTestServer(t, p), id).Notes
	ok(p.RejectAssumption(human, id, seqs[len(seqs)-1].Sequence, "Use `9090`"))

	d := detailOf(t, newTestServer(t, p), id)
	var kinds []string
	for _, n := range d.Notes {
		kinds = append(kinds, n.Kind+" "+n.Actor+" "+n.State)
	}
	want := []string{
		"note developer ",
		"assumption developer open",
		"note developer ",
		"question developer answered",
		"answer coordinator ",
		"assumption developer rejected",
	}
	if strings.Join(kinds, "|") != strings.Join(want, "|") {
		t.Fatalf("notes = %q, want %q", kinds, want)
	}
	if got := d.Notes[2].HTML; got != "<ul>\n<li>one</li>\n<li>two</li>\n</ul>\n" {
		t.Errorf("a note = %q", got)
	}
	question, answer, rejected := d.Notes[3], d.Notes[4], d.Notes[5]
	if answer.Question == nil || answer.Question.Sequence != question.Sequence || answer.Question.LineHTML != "Which <strong>port</strong>?" {
		t.Errorf("the question of the answer = %+v", answer.Question)
	}
	if rejected.ReasonHTML != "<p>Use <code>9090</code></p>\n" || rejected.ClosedBy != "" {
		t.Errorf("the rejected assumption = %+v", rejected)
	}

	lines := map[string]string{}
	for _, e := range d.History {
		lines[e.Type] = e.LineHTML
	}
	for typ, want := range map[string]string{
		"task.created": "created Add the &#34;quote&#34; parser, and comma handling",
		"task.noted":   "noted: - one - two",
		"task.assumed": "assumed: Port 9000",
	} {
		if lines[typ] != want {
			t.Errorf("the line of %s = %q, want %q", typ, lines[typ], want)
		}
	}
}
