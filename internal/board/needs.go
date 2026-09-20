package board

import (
	"fmt"
	"slices"
	"strings"

	"github.com/ditrytus/acs/internal/eventlog"
	"github.com/ditrytus/acs/internal/profile"
)

// excerptMaxLines is the most lines that an `excerpt: body` shows.
const excerptMaxLines = 8

// needsYou returns the "Needs you" section of the board: one block for each
// task whose current status a human owns, and the open questions of tasks
// in a decision interrupt. The blocks are by priority, none last, then by
// ID: priority can matter for a review or a rollout, not only a proposal.
func (p *Project) needsYou(s *State) string {
	var b strings.Builder
	b.WriteString("## Needs you\n\n")
	fmt.Fprintf(&b, "Commands run in `%s`, or with `ACS_BOARD=%s`.\n\n", p.Root, p.Root)

	var needs, asked []*Task
	for _, id := range s.Order {
		t := s.Tasks[id]
		switch st := p.Status(t); {
		case st.Owner == profile.ActorHuman:
			needs = append(needs, t)
		case st.Interrupt == profile.InterruptDecision:
			asked = append(asked, t)
		}
	}
	slices.SortStableFunc(needs, comparePriority)

	if len(needs) == 0 {
		b.WriteString("Nothing.\n\n")
	}
	for _, t := range needs {
		p.writeNeedsBlock(&b, s, t)
	}

	if len(asked) > 0 {
		b.WriteString("### Questions\n\n")
		for _, t := range asked {
			writeQuestion(&b, t)
		}
		b.WriteString("\n")
	}

	if open := openAssumptions(s); len(open) > 0 {
		b.WriteString("### Assumptions\n\n")
		for _, oa := range open {
			writeAssumption(&b, oa)
		}
		b.WriteString("\n")
	}

	return b.String()
}

// An openTaskAssumption pairs an open [Assumption] with the task it belongs
// to, for the "Assumptions" list, which spans every task, not only the ones
// a human owns: an open assumption of a task that is done still needs a
// human to see it.
type openTaskAssumption struct {
	Task *Task
	*Assumption
}

// openAssumptions returns every open assumption in state s, ordered by task
// and, within a task, by the order it was taken.
func openAssumptions(s *State) []openTaskAssumption {
	var out []openTaskAssumption
	for _, id := range s.Order {
		t := s.Tasks[id]
		for _, a := range t.OpenAssumptions() {
			out = append(out, openTaskAssumption{Task: t, Assumption: a})
		}
	}
	return out
}

// writeAssumption writes one line of the "Assumptions" list: the task, who
// took the assumption, its text, and the command that acknowledges it.
func writeAssumption(b *strings.Builder, oa openTaskAssumption) {
	fmt.Fprintf(b, "- **%s** %s — assumed by %s — `acs ack %s %d`\n", oa.Task.ID, cell(oa.Text), oa.Actor, oa.Task.ID, oa.Seq)
}

// writeNeedsBlock writes one "Needs you" block for task t: its ID, title,
// status and since when; the status's needs line, if it has one; its
// excerpt, if it has one; and one command line for each transition a human
// can do from t's status, with the reason beside it if a validator refuses
// the move now.
func (p *Project) writeNeedsBlock(b *strings.Builder, s *State, t *Task) {
	st := p.Status(t)
	fmt.Fprintf(b, "### %s %s\n", t.ID, cell(t.Title))
	fmt.Fprintf(b, "`%s` since %s\n\n", t.Status, stamp(t.Since))
	if st.Needs != "" {
		fmt.Fprintf(b, "%s\n\n", st.Needs)
	}
	if text := p.excerpt(t, st); text != "" {
		for line := range strings.SplitSeq(text, "\n") {
			fmt.Fprintf(b, "> %s\n", line)
		}
		b.WriteString("\n")
	}
	w := p.Profile.Workflows[t.Workflow]
	for _, o := range p.Options(s, t, Actor{Name: profile.ActorHuman}) {
		if o.Verb != "" {
			continue // an ask or answer option, not a move
		}
		cmd := fmt.Sprintf("acs move %s %s", t.ID, o.Transition.To)
		if isBackward(w, t.Status, o.Transition.To) {
			cmd += ` --note "..."`
		}
		if o.Transition.Name != "" {
			fmt.Fprintf(b, "- %s: `%s`", o.Transition.Name, cmd)
		} else {
			fmt.Fprintf(b, "- `%s`", cmd)
		}
		if len(o.Blocked) > 0 {
			fmt.Fprintf(b, " — not now: %s", strings.Join(o.Blocked, "; "))
		}
		b.WriteString("\n")
	}
	b.WriteString("\n")
}

// writeQuestion writes one line of the "Questions" list for task t, which
// is in a decision interrupt: its question, who asked it, and the command
// that answers it.
func writeQuestion(b *strings.Builder, t *Task) {
	actor, question := lastAsk(t)
	fmt.Fprintf(b, "- **%s** %s — asked by %s — `acs answer %s \"...\"`\n", t.ID, cell(question), actor, t.ID)
}

// lastAsk returns the actor and the question of the [TaskAsked] event that
// moved t to its current decision interrupt.
func lastAsk(t *Task) (actor, question string) {
	for i := len(t.Events) - 1; i >= 0; i-- {
		e := t.Events[i]
		if e.ShortType() != TypeTaskAsked {
			continue
		}
		var d TaskAsked
		if err := e.DecodeData(&d); err != nil {
			continue
		}
		return e.Actor, d.Question
	}
	return "", ""
}

// isBackward reports whether to comes at or before from in the declared
// order of w's statuses: a move that usually carries a note that says what
// to change.
func isBackward(w *profile.Workflow, from, to string) bool {
	fi, ti := slices.Index(w.Order, from), slices.Index(w.Order, to)
	return fi >= 0 && ti >= 0 && ti < fi
}

// excerpt returns the text that "Needs you" shows for t, chosen by
// st.Excerpt: the first paragraph of the current body, or the last note.
// With no excerpt field, it shows the last note, like excerpt: note.
func (p *Project) excerpt(t *Task, st profile.Status) string {
	if st.Excerpt == profile.ExcerptBody {
		text, cut := firstParagraph(t.Body, excerptMaxLines)
		if cut {
			text += "\n…"
		}
		return text
	}
	return lastVisibleNote(t)
}

// firstParagraph returns the first paragraph of s, the text up to the first
// blank line, cut to at most n lines. cut is true if firstParagraph dropped
// lines to fit.
func firstParagraph(s string, n int) (text string, cut bool) {
	s = strings.TrimSpace(s)
	if para, _, found := strings.Cut(s, "\n\n"); found {
		s = para
	}
	lines := strings.Split(s, "\n")
	if len(lines) <= n {
		return s, false
	}
	return strings.Join(lines[:n], "\n"), true
}

// lastVisibleNote returns the note-like text of the most recent event on t
// that carries one, skipping a priority: note: the prefix that stands in
// for a priority field until acs has one.
func lastVisibleNote(t *Task) string {
	for i := len(t.Events) - 1; i >= 0; i-- {
		if text, ok := noteText(t.Events[i]); ok {
			return text
		}
	}
	return ""
}

// noteText returns the note-like text of event e, and whether it has one: a
// [TaskMoved] note, a [TaskNoted] text (unless it starts with "priority:"),
// a [TaskAsked] question, or a [TaskAnswered] answer.
func noteText(e eventlog.Event) (string, bool) {
	switch e.ShortType() {
	case TypeTaskMoved:
		var d TaskMoved
		_ = e.DecodeData(&d)
		return d.Note, d.Note != ""
	case TypeTaskNoted:
		var d TaskNoted
		_ = e.DecodeData(&d)
		if strings.HasPrefix(d.Text, "priority:") {
			return "", false
		}
		return d.Text, true
	case TypeTaskAsked:
		var d TaskAsked
		_ = e.DecodeData(&d)
		return d.Question, d.Question != ""
	case TypeTaskAnswered:
		var d TaskAnswered
		_ = e.DecodeData(&d)
		return d.Answer, d.Answer != ""
	}
	return "", false
}
