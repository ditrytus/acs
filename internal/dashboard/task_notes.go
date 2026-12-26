package dashboard

import (
	"slices"
	"strings"
	"time"

	"github.com/ditrytus/acs/internal/board"
	"github.com/ditrytus/acs/internal/profile"
)

// The kinds of a [taskNoteView].
const (
	noteKindNote     = "note"
	noteKindQuestion = "question"
	noteKindAnswer   = "answer"
	noteKindMove     = "move"
)

// The states of a question. An item has the states of
// [board.Project.ItemState].
const (
	questionOpen       = "open"
	questionAnswered   = "answered"
	questionUnanswered = "not answered"
)

// A taskNoteView is one note, question, answer or item of a task, or the
// note of one of its moves.
type taskNoteView struct {
	Sequence int       `json:"sequence"`
	Time     time.Time `json:"time"`
	Actor    string    `json:"actor"`
	Kind     string    `json:"kind"`
	HTML     string    `json:"html"`
	// State is the state of a question or of an item.
	State string `json:"state,omitempty"`
	// Question is the question that an answer answers.
	Question *answeredQuestionView `json:"question,omitempty"`
	// ReasonHTML is the note of the event that closed an item, and ClosedBy
	// the actor who closed it.
	ReasonHTML string `json:"reason_html,omitempty"`
	ClosedBy   string `json:"closed_by,omitempty"`
	// Move is the move that a note of the kind move came with.
	Move *notedMoveView `json:"move,omitempty"`
}

// A notedMoveView names a move: the statuses that it left and entered.
type notedMoveView struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// An answeredQuestionView names a question: its sequence number and its first
// line.
type answeredQuestionView struct {
	Sequence int    `json:"sequence"`
	LineHTML string `json:"line_html"`
}

// taskNoteViews returns the notes, questions, answers and items of t and
// the notes of its moves, oldest first, rendered through l. A move that no
// actor wrote a note for is not there. A wait for a task is not a question. An
// answer names a question only when it answers one. An answer that a limit
// deferred in a log of an earlier version is there once, with the actor who
// gave it; a later answer of the same deferral takes its place.
func taskNoteViews(p *board.Project, t *board.Task, l linker) ([]taskNoteView, error) {
	events, err := t.Events()
	if err != nil {
		return nil, err
	}
	questionType, answer := p.Profile.QuestionType()
	n := noteViews{p: p, t: t, l: l, asked: map[int]int{}}
	// old is the id of the open question of a log of an earlier version, whose
	// answer does not name it; deferred is the index of the deferred answer of
	// that question, -1 with none, and given its text, which the end of the
	// wait repeats.
	old, deferred, given := 0, -1, ""
	endWait := func() { old, deferred, given = 0, -1, "" }
	for _, e := range events {
		v := taskNoteView{Sequence: e.Seq(), Time: e.Time, Actor: e.Actor}
		switch e.ShortType() {
		case board.TypeTaskNoted:
			v.Kind = noteKindNote
			n.add(v, board.EventBlock(e))
		case board.TypeTaskMoved:
			endWait()
			var d board.TaskMoved
			if e.DecodeData(&d) != nil || strings.TrimSpace(d.Note) == "" {
				continue
			}
			v.Kind, v.Move = noteKindMove, &notedMoveView{From: d.From, To: d.To}
			n.add(v, d.Note)
		case board.TypeTaskAsked:
			endWait()
			var d board.TaskAsked
			if e.DecodeData(&d) != nil || d.Kind != profile.InterruptDecision {
				continue
			}
			old = e.Seq()
			n.question(v, d.Question)
		case board.TypeTaskReturnDeferred:
			var d board.TaskReturnDeferred
			if e.DecodeData(&d) != nil || d.Answer == "" {
				continue
			}
			if deferred >= 0 {
				n.remove(deferred)
			}
			deferred, given = len(n.out), d.Answer
			n.answer(v, old, d.Answer)
		case board.TypeTaskAnswered:
			var d board.TaskAnswered
			if e.DecodeData(&d) == nil && d.Answer != "" && d.Answer != given {
				n.answer(v, old, d.Answer)
			}
			endWait()
		case board.TypeItemClosed:
			var d board.ItemClosed
			if e.DecodeData(&d) != nil {
				continue
			}
			if _, asked := n.asked[d.Item]; asked && d.Outcome == answer {
				n.answer(v, d.Item, d.Note)
			}
		case board.TypeTaskAssumed, board.TypeItemOpened:
			i := t.Item(e.Seq())
			if i == nil {
				continue
			}
			if i.Type == questionType {
				n.question(v, i.Text())
				continue
			}
			v.Kind, v.State = i.Type, p.ItemState(i)
			v.ReasonHTML, v.ClosedBy = renderMarkdown(i.Note, l), namedCloser(p, i)
			n.add(v, i.Text())
		}
	}
	return n.out, nil
}

// noteViews builds the list of [taskNoteViews].
type noteViews struct {
	p   *board.Project
	t   *board.Task
	l   linker
	out []taskNoteView
	// asked is the index in out of each question, by the id of its item.
	asked map[int]int
}

func (n *noteViews) add(v taskNoteView, text string) {
	v.HTML = renderMarkdown(text, n.l)
	n.out = append(n.out, v)
}

// question adds the question whose item has the id of v.
func (n *noteViews) question(v taskNoteView, text string) {
	v.Kind, v.State = noteKindQuestion, questionUnanswered
	if i := n.t.Item(v.Sequence); i != nil && i.Open() {
		v.State = questionOpen
	}
	n.asked[v.Sequence] = len(n.out)
	n.add(v, text)
}

// answer adds the answer to the question with the id asked, which can be none.
func (n *noteViews) answer(v taskNoteView, asked int, text string) {
	v.Kind = noteKindAnswer
	if i, ok := n.asked[asked]; ok {
		n.out[i].State = questionAnswered
		item := n.t.Item(asked)
		v.Question = &answeredQuestionView{Sequence: asked, LineHTML: renderInline(firstLine(item.Text()), n.l)}
	}
	n.add(v, text)
}

// remove takes the entry at index k out of the list. Only an answer is removed.
func (n *noteViews) remove(k int) { n.out = slices.Delete(n.out, k, k+1) }

// firstLine returns the first line of s that is not blank, without the marks
// of a heading.
func firstLine(s string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(s), "\n")
	return strings.TrimSpace(strings.TrimLeft(line, "#"))
}

// namedCloser is who closed i, when it was the engine or the outcome lets an
// actor other than the human choose it, so that the detail says which one did.
func namedCloser(p *board.Project, i *board.Item) string {
	if typ := p.Profile.Items[i.Type]; typ != nil && i.ClosedBy != profile.ActorSystem && slices.Equal(typ.Outcomes[i.Outcome].Restrict, profile.Actors{profile.ActorHuman}) {
		return ""
	}
	return i.ClosedBy
}
