package board

import (
	"cmp"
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
func (p *Project) needsYou(s *State) string {
	var b strings.Builder
	b.WriteString("## Needs you\n\n")
	fmt.Fprintf(&b, "Commands run in `%s`, or with `ACS_BOARD=%s`.\n\n", p.Root, p.Root)

	b.WriteString(p.savedStateOffLines())
	b.WriteString(p.unwatchedLines(s))
	b.WriteString(p.stalePromptLines(s))

	needs, asked := p.needsAndAsked(s)

	if len(needs) == 0 {
		b.WriteString("Nothing.\n\n")
	}
	for _, t := range needs {
		p.writeNeedsBlock(&b, s, t)
	}

	writeFailedMoves(&b, failedMoves(s))

	if len(asked) > 0 {
		b.WriteString("### Questions\n\n")
		for _, t := range asked {
			writeQuestion(&b, t)
		}
		b.WriteString("\n")
	}

	writeCardItems(&b, p.cardItems(s))

	return b.String()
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
func (p *Project) unwatchedLines(s *State) string {
	since := p.unwatchedSince(s)
	if len(since) == 0 {
		return ""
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
		return ""
	}
	return "### Unwatched\n\n" + b.String() + "\n"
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
func (p *Project) unwatchedSince(s *State) map[string]time.Time {
	since := map[string]time.Time{}
	for actor, at := range s.unwatched {
		if p.Profile.Agents[actor].Watch {
			since[actor] = at
		}
	}
	return since
}

// A cardItem is an open item that a card of "Needs you" shows, with its task
// and the outcomes that the card offers to the human.
type cardItem struct {
	Task *Task
	*Item
	Type     *profile.ItemType
	Outcomes []string
	words    typeWords
}

// cardItems returns every open item of s whose type says that it is a card and
// that the human can close, ordered by type, then task, then item. It spans
// every task, not only the ones a human owns: an open item of a task that is
// done still needs a human.
func (p *Project) cardItems(s *State) []cardItem {
	var out []cardItem
	for _, id := range s.Order {
		t := s.Tasks[id]
		for _, i := range t.OpenItems() {
			if outcomes := p.cardOutcomes(t, i); len(outcomes) > 0 {
				out = append(out, cardItem{Task: t, Item: i, Type: p.Profile.Items[i.Type], Outcomes: outcomes, words: p.itemWords(i.Type)})
			}
		}
	}
	slices.SortStableFunc(out, func(a, b cardItem) int { return cmp.Compare(a.Item.Type, b.Item.Type) })
	return out
}

// verb is the word for what the opener of the item did.
func (c cardItem) verb() string { return cmp.Or(c.words.verb, "opened") }

// outcome is the outcome of the type that the word of a card closes the item
// with: the outcome of that name, else the one that takes an option.
func (c cardItem) outcome(word string) profile.ItemOutcome {
	if o, ok := c.Type.Outcomes[word]; ok {
		return o
	}
	return c.Type.Outcomes[c.Type.ChoiceOutcome()]
}

// command is the command of acs that closes the item with the first outcome
// that needs no note, or else with the first outcome. For a choice, it is the
// command that takes the word of one of them.
func (c cardItem) command() string {
	if c.Type.Response == profile.ItemResponseChoice {
		return fmt.Sprintf("acs item close %s %d OUTCOME", c.Task.ID, c.Seq)
	}
	outcome, note := c.Outcomes[0], " NOTE"
	for _, o := range c.Outcomes {
		if !c.outcome(o).NoteRequired() {
			outcome, note = o, ""
			break
		}
	}
	// A close that gives an answer needs the text in the command.
	if c.Type.Response == profile.ItemResponseText {
		note = " NOTE"
	}
	if short := c.outcome(outcome).Command; short != "" {
		return fmt.Sprintf("acs %s %s %d%s", short, c.Task.ID, c.Seq, note)
	}
	return fmt.Sprintf("acs item close %s %d %s%s", c.Task.ID, c.Seq, outcome, note)
}

// writeCardItems writes one list for each type of items, with a line for each
// item.
func writeCardItems(b *strings.Builder, items []cardItem) {
	for n, c := range items {
		if n == 0 || items[n-1].Item.Type != c.Item.Type {
			fmt.Fprintf(b, "### %s%ss\n\n", strings.ToUpper(c.Item.Type[:1]), c.Item.Type[1:])
		}
		var choices string
		if c.Type.Response == profile.ItemResponseChoice {
			choices = " (OUTCOME: " + cell(strings.Join(c.Outcomes, ", ")) + ")"
		}
		fmt.Fprintf(b, "- **%s** %s — %s by %s — `%s`%s\n", c.Task.ID, cell(c.Text()), c.verb(), c.Actor, c.command(), choices)
		if n == len(items)-1 || items[n+1].Item.Type != c.Item.Type {
			b.WriteString("\n")
		}
	}
}

// writeNeedsBlock writes one "Needs you" block for task t: its ID, title,
// status and since when; the status's needs line, if it has one; its
// excerpt, if it has one; and one command line for each transition a human
// can do from t's status, with the reason beside it if a validator refuses
// the move now. A triggered transition names no command here: a poll of
// its trigger makes that move, not a human.
func (p *Project) writeNeedsBlock(b *strings.Builder, s *State, t *Task) {
	st := p.Status(t)
	fmt.Fprintf(b, "### %s %s%s\n", t.ID, cell(t.Title), labelsSuffix(t.Labels))
	fmt.Fprintf(b, "`%s` since %s\n\n", t.Status, stamp(t.Since))
	if st.Needs != "" {
		fmt.Fprintf(b, "%s\n\n", st.Needs)
	}
	text := p.excerpt(t, st)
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
}

// writeQuestion writes one line of the "Questions" list for task t, which
// is in a decision interrupt: its question, who asked it, and the command
// that answers it.
func writeQuestion(b *strings.Builder, t *Task) {
	_, actor, question, _ := t.LastAsk()
	fmt.Fprintf(b, "- **%s** %s — asked by %s — `acs answer %s \"...\"`\n", t.ID, cell(question), actor, t.ID)
}

// AskSequence returns the sequence number of the [TaskAsked] event that moved
// t to the interrupt it waits in, or 0 if t waits in none.
func (t *Task) AskSequence() int {
	if t.ReturnTo == "" {
		return 0
	}
	sequence, _, _, _ := t.LastAsk()
	return sequence
}

// LastAsk returns the sequence number, the actor, the question and the kind
// of the last [TaskAsked] event of t that decodes, and zero values if t has
// none. It reads the fold's own facts, not the raw events.
func (t *Task) LastAsk() (sequence int, actor, question, kind string) {
	a := t.facts.ask
	return a.seq, a.actor, a.question, a.kind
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
	return t.facts.note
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

// A FailedMove is the last triggered move of a task whose action failed, while
// the task is still in the status that the move leaves.
type FailedMove struct {
	// On is the trigger, To the target status and Transition the name of the
	// transition, which is empty for an unnamed one.
	On, To, Transition string
	// Action is the action that failed and Output what it printed.
	Action, Output string
	// Seq and Time are those of the action.ran event of the failure.
	Seq  int
	Time time.Time
}

// FailedMove returns the latest failed action of a triggered move from the
// current status of t, or nil when there is none: a move that was made, or any
// other change of status, ends it.
func (t *Task) FailedMove() *FailedMove {
	var best *failedFact
	for i := range t.facts.failed {
		if f := &t.facts.failed[i]; f.seq > t.SinceSeq && (best == nil || f.seq > best.seq) {
			best = f
		}
	}
	if best == nil {
		return nil
	}
	return &FailedMove{On: best.on, To: best.to, Transition: best.transition, Action: best.action, Output: best.errOutput, Seq: best.seq, Time: best.at}
}

// repeatsFailure reports whether r, the failed action of a triggered move, is
// the last failure of that move since t entered its status: the same action
// and the same output.
func (t *Task) repeatsFailure(r ActionRan) bool {
	for _, f := range t.facts.failed {
		if f.seq > t.SinceSeq && f.on == r.On && f.to == r.To && f.transition == r.Transition {
			return f.action == r.Action && f.errOutput == r.Error
		}
	}
	return false
}

// changedBy reports whether r, an action that passed, changes t: it gives the
// workdir or the branch a new value, clears one that t has, or names a session
// that t does not have. An action that finds its work done returns the same
// values, and changes nothing.
func (t *Task) changedBy(r ActionRan) bool {
	switch {
	case r.Workdir != "" && r.Workdir != t.Workdir,
		r.Branch != "" && r.Branch != t.Branch,
		r.BranchFrom != "" && r.BranchFrom != t.BranchFrom,
		r.ClearWorkdir && t.Workdir != "",
		r.ClearBranch && t.Branch != "":
		return true
	}
	if r.SpawnRef == "" && r.Spawned == "" {
		return false
	}
	return !slices.ContainsFunc(t.Sessions, func(s Session) bool { return s.Ref == r.SpawnRef && !s.Closed })
}

// failedMoves returns the tasks of s that have a [Task.FailedMove], in board
// order.
func failedMoves(s *State) []*Task {
	var out []*Task
	for _, id := range s.Order {
		if t := s.Tasks[id]; t.FailedMove() != nil {
			out = append(out, t)
		}
	}
	return out
}

// writeFailedMoves writes the "Failed moves" subsection of "Needs you": for
// each task whose last triggered move failed, the move, the action and what
// the action printed.
func writeFailedMoves(b *strings.Builder, tasks []*Task) {
	if len(tasks) == 0 {
		return
	}
	b.WriteString("### Failed moves\n\n")
	for _, t := range tasks {
		f := t.FailedMove()
		fmt.Fprintf(b, "- **%s** %s: the move `%s -> %s` (on %s) waits: its action `%s` failed at %s. A poll tries it again at each pass where the trigger fires, and makes the move when the action passes.\n\n",
			t.ID, cell(t.Title), t.Status, f.To, f.On, f.Action, stamp(f.Time))
		for line := range strings.SplitSeq(f.Output, "\n") {
			fmt.Fprintf(b, "  > %s\n", line)
		}
		b.WriteString("\n")
	}
}
