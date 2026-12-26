package dashboard

import (
	"encoding/json"
	"regexp"
	"strings"
	"testing"

	"github.com/ditrytus/acs/internal/board"
	"github.com/ditrytus/acs/internal/eventlog"
	"github.com/ditrytus/acs/internal/profile"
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
		Move       *struct {
			From string `json:"from"`
			To   string `json:"to"`
		} `json:"move"`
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
	p.Profile.Legacy = map[string]string{profile.LegacyQuestion: "question"}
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
	ok(assumeTask(p, developer, "", id, "Port 9000"))
	seqs := detailOf(t, newTestServer(t, p), id).Notes
	ok(rejectAssumption(p, human, id, seqs[len(seqs)-1].Sequence, "Use `9090`"))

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
		"item.opened":  "opened assumption: Port 9000",
	} {
		if lines[typ] != want {
			t.Errorf("the line of %s = %q, want %q", typ, lines[typ], want)
		}
	}
}

// Each case is the events that follow on one task of the fixture, and the entries
// that they add to its Notes: the kind, the text, the state, the first line of
// the question that an answer answers, and who withdrew an assumption.
func TestTaskNoteViews(t *testing.T) {
	decision := func(q string) any {
		return board.TaskAsked{Kind: "decision", From: "in-progress", To: "awaiting-decision", Question: q}
	}
	forTask := board.TaskAsked{Kind: "task", From: "in-progress", To: "awaiting-task", BlockedBy: "D-1"}
	answered := func(from, text string) any {
		return board.TaskAnswered{From: from, To: "in-progress", Answer: text}
	}
	deferred := func(text string) any {
		return board.TaskReturnDeferred{From: "awaiting-decision", To: "in-progress", Reason: "the limit", Answer: text}
	}
	type event struct {
		typ, actor string
		data       any
	}
	asked := func(data any) event { return event{board.TypeTaskAsked, "developer", data} }
	cases := []struct {
		name   string
		events []event
		want   []string
	}{
		{
			"an answer to a wait for a task names no question",
			[]event{
				asked(decision("Which port?")),
				{board.TypeTaskAnswered, "human", answered("awaiting-decision", "8080")},
				asked(forTask),
				{board.TypeTaskAnswered, "human", answered("awaiting-task", "go")},
			},
			[]string{"question Which port? answered", "answer 8080 -> Which port?", "answer go"},
		},
		{
			"the same text in a later wait is another answer",
			[]event{
				asked(decision("Merge?")),
				{board.TypeTaskReturnDeferred, "coordinator", deferred("yes")},
				{board.TypeTaskAnswered, "system", answered("awaiting-decision", "")},
				asked(forTask),
				{board.TypeTaskAnswered, "human", answered("awaiting-task", "yes")},
			},
			[]string{"question Merge? answered", "answer yes -> Merge?", "answer yes"},
		},
		{
			"a deferral has one answer, the latest",
			[]event{
				asked(decision("Merge?")),
				{board.TypeTaskReturnDeferred, "coordinator", deferred("yes")},
				{board.TypeTaskReturnDeferred, "architect", deferred("no")},
				{board.TypeTaskAnswered, "system", answered("awaiting-decision", "no")},
			},
			[]string{"question Merge? answered", "answer no -> Merge?"},
		},
		{
			"a question that a move left has no answer",
			[]event{
				asked(decision("Merge?")),
				{board.TypeTaskMoved, "human", board.TaskMoved{From: "awaiting-decision", To: "dropped"}},
			},
			[]string{"question Merge? not answered"},
		},
		{
			"a move with a note is an entry, with its formatted note",
			[]event{
				{board.TypeTaskMoved, "reviewer", board.TaskMoved{From: "in-progress", To: "review", Note: "Two things:\n\n- one\n- **two**"}},
			},
			[]string{"move Two things:onetwo in-progress → review"},
		},
		{
			"a move with no words of an actor is not an entry",
			[]event{
				{board.TypeTaskMoved, "system", board.TaskMoved{From: "in-progress", To: "done", On: "pr-merged", Evidence: "merged"}},
				{board.TypeTaskMoved, "human", board.TaskMoved{From: "done", To: "review", Note: " \n "}},
			},
			nil,
		},
		{
			"a move that leaves a question follows it",
			[]event{
				asked(decision("Merge?")),
				{board.TypeTaskMoved, "human", board.TaskMoved{From: "awaiting-decision", To: "dropped", Note: "no need"}},
			},
			[]string{"question Merge? not answered", "move no need awaiting-decision → dropped"},
		},
		{
			"a withdrawn assumption names who withdrew it",
			[]event{
				{board.TypeTaskAssumed, "developer", board.TaskAssumed{Text: "Port 80"}},
				{board.TypeTaskAssumptionWithdrawn, "human", board.TaskAssumptionWithdrawn{Sequence: -1, Note: "gone"}},
			},
			[]string{"assumption Port 80 withdrawn by human"},
		},
	}
	text := regexp.MustCompile(`<[^>]*>|\n`)
	plain := func(html string) string { return text.ReplaceAllString(html, "") }
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			p, _, id := fixture(t)
			// The log of a case can hold the events of an earlier version.
			p.Profile.Legacy = map[string]string{profile.LegacyAssumption: "assumption", profile.LegacyQuestion: "question"}
			s := newTestServer(t, p)
			before := len(detailOf(t, s, id).Notes)
			if _, err := p.Log.Transact(func([]eventlog.Event) ([]eventlog.Event, error) {
				e, err := eventlog.New(board.TypeTaskMoved, id, board.TaskMoved{From: "review", To: "in-progress"})
				e.Actor = "human"
				return []eventlog.Event{e}, err
			}); err != nil {
				t.Fatal(err)
			}
			assumed := 0
			for _, ev := range c.events {
				if d, ok := ev.data.(board.TaskAssumptionWithdrawn); ok {
					d.Sequence = assumed
					ev.data = d
				}
				if _, err := p.Log.Transact(func([]eventlog.Event) ([]eventlog.Event, error) {
					e, err := eventlog.New(ev.typ, id, ev.data)
					e.Actor = ev.actor
					return []eventlog.Event{e}, err
				}); err != nil {
					t.Fatal(err)
				}
				if ev.typ == board.TypeTaskAssumed {
					notes := detailOf(t, s, id).Notes
					assumed = notes[len(notes)-1].Sequence
				}
			}
			var got []string
			for _, n := range detailOf(t, s, id).Notes[before:] {
				item := n.Kind + " " + plain(n.HTML)
				if n.State != "" {
					item += " " + n.State
				}
				if n.Move != nil {
					item += " " + n.Move.From + " → " + n.Move.To
				}
				if n.Question != nil {
					item += " -> " + plain(n.Question.LineHTML)
				}
				if n.ClosedBy != "" {
					item += " by " + n.ClosedBy
				}
				got = append(got, item)
			}
			if strings.Join(got, "|") != strings.Join(c.want, "|") {
				t.Errorf("notes = %q, want %q", got, c.want)
			}
		})
	}
}

// The detail says that the engine closed an item, also with an outcome that
// only the human can choose.
func TestTheDetailNamesTheSystemThatWithdrewAnItem(t *testing.T) {
	p, _, id := fixture(t)
	p.Profile.Items["assumption"].Outcomes["withdraw"] = profile.ItemOutcome{Restrict: profile.Actors{profile.ActorHuman}, Done: "withdrawn"}
	if err := assumeTask(p, board.Actor{Name: "developer"}, "", id, "Port 9000"); err != nil {
		t.Fatal(err)
	}
	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	seq := s.Tasks[id].OpenItems()[0].Seq
	if _, err := p.Log.Transact(func([]eventlog.Event) ([]eventlog.Event, error) {
		e, err := eventlog.New(board.TypeItemClosed, id, board.ItemClosed{Item: seq, Outcome: "withdraw"})
		e.Actor = profile.ActorSystem
		return []eventlog.Event{e}, err
	}); err != nil {
		t.Fatal(err)
	}
	for _, n := range detailOf(t, newTestServer(t, p), id).Notes {
		if n.Sequence != seq {
			continue
		}
		if n.ClosedBy != profile.ActorSystem {
			t.Errorf("closed by %q, want the system: %+v", n.ClosedBy, n)
		}
		return
	}
	t.Errorf("no entry of item #%d", seq)
}
