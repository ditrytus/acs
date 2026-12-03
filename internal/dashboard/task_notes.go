package dashboard

import (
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
)

// The states of a question. An assumption has the states of
// [board.Assumption.State].
const (
	questionOpen       = "open"
	questionAnswered   = "answered"
	questionUnanswered = "not answered"
)

// A taskNoteView is one note, question, answer or assumption of a task.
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
}

// An answeredQuestionView names a question: its sequence number and its first
// line.
type answeredQuestionView struct {
	Sequence int    `json:"sequence"`
	LineHTML string `json:"line_html"`
}

// taskNoteViews returns the notes, questions, answers and assumptions of t,
// oldest first, rendered through l. A wait for a task is not a question. An
// answer that a limit deferred shows once, as of the actor who gave it.
func taskNoteViews(t *board.Task, l linker) []taskNoteView {
	var out []taskNoteView
	// asked is the index in out of the latest question, -1 with none, and
	// deferred the answer to it that waits for the return.
	asked, deferred := -1, ""
	var question *answeredQuestionView
	for _, e := range t.Events {
		v := taskNoteView{Sequence: e.Seq(), Time: e.Time, Actor: e.Actor}
		text := ""
		switch e.ShortType() {
		case board.TypeTaskNoted:
			v.Kind, text = noteKindNote, board.EventBlock(e)
		case board.TypeTaskAsked:
			var d board.TaskAsked
			if e.DecodeData(&d) != nil || d.Kind != profile.InterruptDecision {
				continue
			}
			v.Kind, text, v.State = noteKindQuestion, d.Question, questionUnanswered
			if e.Seq() == t.AskSequence() {
				v.State = questionOpen
			}
			asked, deferred = len(out), ""
			question = &answeredQuestionView{Sequence: e.Seq(), LineHTML: renderInline(firstLine(d.Question), l)}
		case board.TypeTaskReturnDeferred:
			var d board.TaskReturnDeferred
			if e.DecodeData(&d) != nil || d.Answer == "" {
				continue
			}
			v.Kind, text, deferred = noteKindAnswer, d.Answer, d.Answer
		case board.TypeTaskAnswered:
			var d board.TaskAnswered
			if e.DecodeData(&d) != nil || d.Answer == "" || d.Answer == deferred {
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
	}
	return out
}

// firstLine returns the first line of s that is not blank, without the marks
// of a heading.
func firstLine(s string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(s), "\n")
	return strings.TrimSpace(strings.TrimLeft(line, "#"))
}
