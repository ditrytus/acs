package board

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/ditrytus/acs/internal/eventlog"
	"github.com/ditrytus/acs/internal/profile"
)

// excerptMaxLines is the most lines that an `excerpt: body` shows.
const excerptMaxLines = 8

// needsAndAsked returns the tasks of "Needs you" in state s: needs holds each
// task whose current status a human owns, by priority, and asked holds each
// task whose question waits for an answer. A task in a decision interrupt
// whose return is deferred has an answer to its question, so asked does not
// hold it, although [Project.AnswerTask] still accepts a second answer.
func (p *Project) needsAndAsked(s *State) (needs, asked []*Task) {
	for _, id := range s.Order {
		t := s.Tasks[id]
		switch st := p.Status(t); {
		case st.Owner == profile.ActorHuman:
			needs = append(needs, t)
		case st.Interrupt == profile.InterruptDecision && t.Deferred == nil:
			asked = append(asked, t)
		}
	}
	slices.SortStableFunc(needs, comparePriority)
	return needs, asked
}

// needsYou returns the "Needs you" section of the board: one block for each
// task whose current status a human owns, and the questions that wait for an
// answer. The blocks are by priority, none last, then by ID: priority can
// matter for a review or a rollout, not only a proposal.
func (p *Project) needsYou(s *State) (string, error) {
	var b strings.Builder
	b.WriteString("## Needs you\n\n")
	fmt.Fprintf(&b, "Commands run in `%s`, or with `ACS_BOARD=%s`.\n\n", p.Root, p.Root)

	b.WriteString(p.savedStateOffLines())
	unwatched, err := p.unwatchedLines(s)
	if err != nil {
		return "", err
	}
	b.WriteString(unwatched)
	prompts, err := p.stalePromptLines(s)
	if err != nil {
		return "", err
	}
	b.WriteString(prompts)

	needs, asked := p.needsAndAsked(s)

	if len(needs) == 0 {
		b.WriteString("Nothing.\n\n")
	}
	for _, t := range needs {
		if err := p.writeNeedsBlock(&b, s, t); err != nil {
			return "", err
		}
	}

	if len(asked) > 0 {
		b.WriteString("### Questions\n\n")
		for _, t := range asked {
			if err := writeQuestion(&b, t); err != nil {
				return "", err
			}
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

	return b.String(), nil
}

// SavedStateOffLine returns the line of "Needs you" for a saved state that is
// switched off, and "" while it is not.
func (p *Project) SavedStateOffLine() string {
	if !p.SavedStateSwitchedOff() {
		return ""
	}
	return "The saved state is switched off: it differed from the log, so every command reads the whole log and is slow. " +
		"Find the cause in the event project.state-differed, then remove " + SavedStateBadFile + " in the project root."
}

// savedStateOffLines returns the "Saved state" subsection of "Needs you": the
// line of [Project.SavedStateOffLine] while the saved state is switched off.
func (p *Project) savedStateOffLines() string {
	line := p.SavedStateOffLine()
	if line == "" {
		return ""
	}
	return "### Saved state\n\n- " + line + "\n\n"
}

// unwatchedLines returns the "Unwatched" subsection of "Needs you": one line
// for each watching agent type ([profile.Agent.Watch]) whose last turn ended
// with no wait armed ([Project.unwatchedSince]) and has no live wait now.
// The log never records a wait armed again — nothing un-happens in an
// append-only log — so this checks [Project.LiveWaitForAgent] fresh at
// render time instead of folding the answer into [State]: a line goes away
// the moment a wait is live again, with no new event needed.
func (p *Project) unwatchedLines(s *State) (string, error) {
	since, err := p.unwatchedSince(s)
	if err != nil {
		return "", err
	}
	if len(since) == 0 {
		return "", nil
	}
	agents := make([]string, 0, len(since))
	for agent := range since {
		agents = append(agents, agent)
	}
	slices.Sort(agents)

	var b strings.Builder
	for _, agent := range agents {
		if live, _ := p.LiveWaitForAgent(agent); live {
			continue
		}
		fmt.Fprintf(&b, "- The %s runs with no wait armed since %s: it reacts to nothing. Wake it, or start it again.\n",
			agent, stamp(since[agent]))
	}
	if b.Len() == 0 {
		return "", nil
	}
	return "### Unwatched\n\n" + b.String() + "\n", nil
}

// unwatchedSince maps each watching agent type ([profile.Agent.Watch]) whose
// most recent turn-end event — session.started, session.stopped, session.ended
// or session.unwatched — is a session.unwatched, to that event's time: the
// moment its last turn ended with no wait armed. A later session.stopped with
// no [SessionStopped.Reason] clears the entry: paired with no
// session.unwatched, it means the turn it ended had a wait armed. A later
// session.ended clears it too: the session itself is gone, with nothing left to
// watch for. A session.stopped with a [SessionStopped.Reason] clears nothing,
// because no stop hook examined the wait of that turn. A later session.started
// also clears it: a new session starts with no history. [unwatchedLines] and
// [Project.NeedsYouView] both filter this further by [Project.LiveWaitForAgent]
// at render time, since a live wait is not folded into [State].
func (p *Project) unwatchedSince(s *State) (map[string]time.Time, error) {
	since := map[string]time.Time{}
	events, err := s.Events()
	if err != nil {
		return nil, err
	}
	for _, e := range events {
		switch e.ShortType() {
		case TypeSessionStarted, TypeSessionStopped, TypeSessionEnded, TypeSessionUnwatched:
		default:
			continue
		}
		if !p.Profile.Agents[e.Actor].Watch {
			continue
		}
		if e.ShortType() == TypeSessionStopped && stopReason(e) != "" {
			continue
		}
		if e.ShortType() == TypeSessionUnwatched {
			since[e.Actor] = e.Time
		} else {
			delete(since, e.Actor)
		}
	}
	return since, nil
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
// the move now. A triggered transition names no command here: a poll of
// its trigger makes that move, not a human.
func (p *Project) writeNeedsBlock(b *strings.Builder, s *State, t *Task) error {
	st := p.Status(t)
	fmt.Fprintf(b, "### %s %s%s\n", t.ID, cell(t.Title), labelsSuffix(t.Labels))
	fmt.Fprintf(b, "`%s` since %s\n\n", t.Status, stamp(t.Since))
	if st.Needs != "" {
		fmt.Fprintf(b, "%s\n\n", st.Needs)
	}
	text, err := p.excerpt(t, st)
	if err != nil {
		return err
	}
	if text != "" {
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
		if o.Transition.On != "" {
			continue // a triggered transition; a poll of it moves the task, not this command
		}
		cmd := fmt.Sprintf("acs move %s %s", t.ID, o.Transition.To)
		if IsBackward(w, t.Status, o.Transition.To) {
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
	return nil
}

// writeQuestion writes one line of the "Questions" list for task t, which
// is in a decision interrupt: its question, who asked it, and the command
// that answers it.
func writeQuestion(b *strings.Builder, t *Task) error {
	_, actor, question, err := lastAsk(t)
	if err != nil {
		return err
	}
	fmt.Fprintf(b, "- **%s** %s — asked by %s — `acs answer %s \"...\"`\n", t.ID, cell(question), actor, t.ID)
	return nil
}

// AskSequence returns the sequence number of the [TaskAsked] event that moved
// t to the interrupt it waits in, or 0 if t waits in none.
//
// The error is the error of [Task.Events].
func (t *Task) AskSequence() (int, error) {
	if t.ReturnTo == "" {
		return 0, nil
	}
	sequence, _, _, err := lastAsk(t)
	return sequence, err
}

// lastAsk returns the sequence number, the actor and the question of the
// last [TaskAsked] event of t.
func lastAsk(t *Task) (sequence int, actor, question string, err error) {
	events, err := t.Events()
	if err != nil {
		return 0, "", "", err
	}
	for i := len(events) - 1; i >= 0; i-- {
		e := events[i]
		if e.ShortType() != TypeTaskAsked {
			continue
		}
		var d TaskAsked
		if err := e.DecodeData(&d); err != nil {
			continue
		}
		return e.Seq(), e.Actor, d.Question, nil
	}
	return 0, "", "", nil
}

// IsBackward reports whether to comes at or before from in the declared
// order of w's statuses: a move that usually carries a note that says what
// to change. [Project.writeNeedsBlock] uses it for the board's own `--note
// "..."` hint; the dashboard's API reuses it for the same reason (D23,
// ACS-74).
func IsBackward(w *profile.Workflow, from, to string) bool {
	fi, ti := slices.Index(w.Order, from), slices.Index(w.Order, to)
	return fi >= 0 && ti >= 0 && ti < fi
}

// excerpt returns the text that "Needs you" shows for t, chosen by
// st.Excerpt: the first paragraph of the current body, or the last note.
// With no excerpt field, it shows the last note, like excerpt: note.
func (p *Project) excerpt(t *Task, st profile.Status) (string, error) {
	if st.Excerpt == profile.ExcerptBody {
		text, cut := firstParagraph(t.Body, excerptMaxLines)
		if cut {
			text += "\n…"
		}
		return text, nil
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
func lastVisibleNote(t *Task) (string, error) {
	events, err := t.Events()
	if err != nil {
		return "", err
	}
	for i := len(events) - 1; i >= 0; i-- {
		if text, ok := noteText(events[i]); ok {
			return text, nil
		}
	}
	return "", nil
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
