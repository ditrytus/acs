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
	noteKindNote       = "note"
	noteKindQuestion   = "question"
	noteKindAnswer     = "answer"
	noteKindAssumption = "assumption"
	noteKindMove       = "move"
)

// The states of a question. An assumption has the states of
// [board.Assumption.State].
const (
	questionOpen       = "open"
	questionAnswered   = "answered"
	questionUnanswered = "not answered"
)

// A taskNoteView is one note, question, answer or assumption of a task, or the
// note of one of its moves.
type taskNoteView struct {
	Sequence int       `json:"sequence"`
	Time     time.Time `json:"time"`
	Actor    string    `json:"actor"`
	Kind     string    `json:"kind"`
	HTML     string    `json:"html"`
	// State is the state of a question or of an assumption.
	State string `json:"state,omitempty"`
	// Question is the question that an answer answers.
	Question *answeredQuestionView `json:"question,omitempty"`
	// ReasonHTML is the note of the event that rejected or withdrew an
	// assumption, and ClosedBy the actor who withdrew it.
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

// taskNoteViews returns the notes, questions, answers and assumptions of t and
// the notes of its moves, oldest first, rendered through l. A move that no
// actor wrote a note for is not there. A wait for a task is not a question. An
// answer names a question only when it ends, or defers the end of, the wait of
// that question. An answer that a limit deferred is there once, with the actor
// who gave it; a later answer of the same deferral takes its place.
func taskNoteViews(t *board.Task, l linker) ([]taskNoteView, error) {
	events, err := t.Events()
	if err != nil {
		return nil, err
	}
	askSeq, err := t.AskSequence()
	if err != nil {
		return nil, err
	}
	var out []taskNoteView
	// asked is the index in out of the question of the current wait, and
	// deferred the index of the deferred answer of that wait. Each is -1 with
	// none.
	asked, deferred := -1, -1
	var question *answeredQuestionView
	// given is the text of the deferred answer, which the end of the wait
	// repeats.
	given := ""
	endWait := func() { asked, deferred, question, given = -1, -1, nil, "" }
	for _, e := range events {
		v := taskNoteView{Sequence: e.Seq(), Time: e.Time, Actor: e.Actor}
		text := ""
		switch e.ShortType() {
		case board.TypeTaskNoted:
			v.Kind, text = noteKindNote, board.EventBlock(e)
		case board.TypeTaskMoved:
			endWait()
			var d board.TaskMoved
			if e.DecodeData(&d) != nil || strings.TrimSpace(d.Note) == "" {
				continue
			}
			v.Kind, text, v.Move = noteKindMove, d.Note, &notedMoveView{From: d.From, To: d.To}
		case board.TypeTaskAsked:
			endWait()
			var d board.TaskAsked
			if e.DecodeData(&d) != nil || d.Kind != profile.InterruptDecision {
				continue
			}
			v.Kind, text, v.State = noteKindQuestion, d.Question, questionUnanswered
			// A forced move leaves the wait with no answer.
			if e.Seq() == askSeq && t.Status == d.To {
				v.State = questionOpen
			}
			asked = len(out)
			question = &answeredQuestionView{Sequence: e.Seq(), LineHTML: renderInline(firstLine(d.Question), l)}
		case board.TypeTaskReturnDeferred:
			var d board.TaskReturnDeferred
			if e.DecodeData(&d) != nil || d.Answer == "" {
				continue
			}
			if deferred >= 0 {
				out = slices.Delete(out, deferred, deferred+1)
			}
			v.Kind, text, given, deferred = noteKindAnswer, d.Answer, d.Answer, len(out)
		case board.TypeTaskAnswered:
			var d board.TaskAnswered
			if e.DecodeData(&d) != nil || d.Answer == "" || d.Answer == given {
				endWait()
				continue
			}
			v.Kind, text = noteKindAnswer, d.Answer
		case board.TypeTaskAssumed:
			a := t.Assumption(e.Seq())
			if a == nil {
				continue
			}
			v.Kind, text, v.State = noteKindAssumption, a.Text, a.State()
			v.ReasonHTML, v.ClosedBy = renderMarkdown(a.Note, l), a.WithdrawnBy
		default:
			continue
		}
		if v.Kind == noteKindAnswer && asked >= 0 {
			v.Question = question
			out[asked].State = questionAnswered
		}
		v.HTML = renderMarkdown(text, l)
		out = append(out, v)
		if e.ShortType() == board.TypeTaskAnswered {
			endWait()
		}
	}
	return out, nil
}

// firstLine returns the first line of s that is not blank, without the marks
// of a heading.
func firstLine(s string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(s), "\n")
	return strings.TrimSpace(strings.TrimLeft(line, "#"))
}
