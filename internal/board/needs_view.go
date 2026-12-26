package board

import (
	"cmp"
	"slices"
	"strings"
	"time"

	"github.com/ditrytus/acs/internal/profile"
)

// A NeedsYouView is the structured shape of the board's "Needs you" section:
// see [Project.NeedsYouView].
type NeedsYouView struct {
	Waiting   []WaitingView    `json:"waiting,omitempty"`
	Unwatched []UnwatchedView  `json:"unwatched,omitempty"`
	Silent    []SilentView     `json:"silent,omitempty"`
	Needs     []NeedsTaskView  `json:"needs,omitempty"`
	Failed    []FailedMoveView `json:"failed_moves,omitempty"`
	Questions []QuestionView   `json:"questions,omitempty"`
	Items     []ItemView       `json:"items,omitempty"`
	// SavedStateOff is the line that says that the saved state is switched off
	// and what to do. It is empty while no switch-off file exists.
	SavedStateOff string `json:"saved_state_off,omitempty"`
}

// A WaitingView is one active task whose most recent session reported that
// it waits for a human in its own window — a permission prompt, for
// example — and has reported nothing and used no tool since: see
// [Project.Waits]. This is not the same as [UnwatchedView]: here a wait is
// armed and live, but it blocks in a window of its own that the board cannot
// reach; the human must go to that window, not to the board, to clear it.
type WaitingView struct {
	ID      string    `json:"id"`
	Title   string    `json:"title"`
	Emoji   string    `json:"emoji"`
	Agent   string    `json:"agent"`
	Since   time.Time `json:"since"`
	Message string    `json:"message,omitempty"`
	// Waits is the [SessionWaiting.Waits] of the report, empty for a report
	// with no kind.
	Waits string `json:"waits,omitempty"`
	// ProcessGone is true when the recorded process of the session that
	// waits no longer runs. [Project.NeedsYouView] leaves it false; the
	// dashboard sets it from its own marks of Process.
	ProcessGone bool `json:"process_gone,omitempty"`
	// Process is the harness process that the session that waits recorded
	// at its start.
	Process SessionProcess `json:"-"`
}

// An UnwatchedView is one watching agent type with no wait armed now: see
// [Project.unwatchedSince].
type UnwatchedView struct {
	Agent string    `json:"agent"`
	Since time.Time `json:"since"`
}

// A SilentView is one stale task ([Project.Stale]): the agent type that owns
// its status has been silent on it for longer than its stale_after, and its
// session is idle, ended, gone or absent. Since is the time of the task's
// last event, and State is that session's state, as [StaleView.Session] says.
type SilentView struct {
	ID    string    `json:"id"`
	Title string    `json:"title"`
	Emoji string    `json:"emoji"`
	Agent string    `json:"agent"`
	Since time.Time `json:"since"`
	State string    `json:"state"`
}

// A NeedsTaskView is one task whose current status a human owns: its needs
// line and excerpt, if it has them, and the moves a human can make now, each
// with the reasons that stop it, if any.
type NeedsTaskView struct {
	ID      string           `json:"id"`
	Title   string           `json:"title"`
	Emoji   string           `json:"emoji"`
	Status  string           `json:"status"`
	Since   time.Time        `json:"since"`
	Needs   string           `json:"needs,omitempty"`
	Excerpt string           `json:"excerpt,omitempty"`
	Moves   []TransitionView `json:"moves,omitempty"`
}

// A FailedMoveView is one task whose last triggered move failed in an action:
// see [Task.FailedMove].
type FailedMoveView struct {
	ID         string    `json:"id"`
	Title      string    `json:"title"`
	Emoji      string    `json:"emoji"`
	Status     string    `json:"status"`
	On         string    `json:"on"`
	To         string    `json:"to"`
	Transition string    `json:"transition,omitempty"`
	Action     string    `json:"action"`
	Output     string    `json:"output"`
	Since      time.Time `json:"since"`
}

// A QuestionView is one task waiting for the answer to its question in a
// decision interrupt: who asked it, the question, and the sequence number of
// the event that asked it.
type QuestionView struct {
	ID       string `json:"id"`
	Sequence int    `json:"sequence"`
	Emoji    string `json:"emoji"`
	Actor    string `json:"actor"`
	Question string `json:"question"`
}

// An ItemView is one open item, from any task, that "Needs you" shows as a card.
type ItemView struct {
	ID       string `json:"id"`
	Emoji    string `json:"emoji"`
	Sequence int    `json:"sequence"`
	Type     string `json:"type"`
	Actor    string `json:"actor"`
	// Verb is the word for what Actor did.
	Verb string `json:"verb"`
	Text string `json:"text"`
	// Response is the response of the type, "none", "text" or "choice".
	Response string       `json:"response"`
	Outcomes []ItemChoice `json:"outcomes"`
}

// An ItemChoice is one outcome, or one option of the opener, that the card of
// an item offers to the human.
type ItemChoice struct {
	// Name is what closes the item.
	Name string `json:"name"`
	// Label is the text of the button of a choice.
	Label        string `json:"label,omitempty"`
	NoteRequired bool   `json:"note_required,omitempty"`
	// Busy is what a button says while the close runs, empty for the usual
	// word.
	Busy string `json:"busy,omitempty"`
}

// NeedsYouView returns the structured shape of the "Needs you" section of
// the board for state s: mostly the same content [Project.needsYou] renders
// as markdown, so that a client such as the dashboard's API can show it
// without parsing text, plus [NeedsYouView.Waiting] — a task whose session
// waits for a human in its own window has nowhere to go in the board table
// alone (D23, ACS-74), so this is the one part of the view the markdown does
// not carry. Where the two do overlap, the ordering matches: [NeedsTaskView.
// Moves] entries are the [Project.Options] a human can do from the task's
// status (excluding the ask/answer verbs and a triggered transition, which
// a human does not do by hand); [Unwatched] is sorted by agent name.
func (p *Project) NeedsYouView(s *State) NeedsYouView {
	var v NeedsYouView
	v.SavedStateOff = p.SavedStateOffLine()

	for _, id := range s.Order {
		t := s.Tasks[id]
		if p.Status(t).Category == profile.CategoryActive && p.Waits(t) {
			process := processOfSession(t, t.WaitingSession)
			v.Waiting = append(v.Waiting, WaitingView{
				ID: t.ID, Title: t.Title, Emoji: TaskEmoji(t.ID, t.Labels), Agent: t.WaitingAgent,
				Since: t.WaitingSince, Message: t.WaitingMessage, Waits: t.WaitingWords,
				Process: process,
			})
		}
	}

	stale, _ := p.Stale(s, p.Log.Now())
	for _, sv := range stale {
		t := s.Tasks[sv.Task]
		v.Silent = append(v.Silent, SilentView{
			ID: t.ID, Title: t.Title, Emoji: TaskEmoji(t.ID, t.Labels), Agent: sv.Owner, Since: sv.Since, State: sv.Session,
		})
	}

	since := p.unwatchedSince(s)
	agents := make([]string, 0, len(since))
	for agent := range since {
		agents = append(agents, agent)
	}
	slices.Sort(agents)
	for _, agent := range agents {
		if live, _ := p.LiveWaitForAgent(agent); live {
			continue
		}
		v.Unwatched = append(v.Unwatched, UnwatchedView{Agent: agent, Since: since[agent]})
	}

	needs, asked := p.needsAndAsked(s)
	for _, t := range needs {
		st := p.Status(t)
		excerpt := p.excerpt(t, st)
		v.Needs = append(v.Needs, NeedsTaskView{
			ID:      t.ID,
			Title:   t.Title,
			Emoji:   TaskEmoji(t.ID, t.Labels),
			Status:  t.Status,
			Since:   t.Since,
			Needs:   st.Needs,
			Excerpt: excerpt,
			Moves:   humanMoves(p.Options(s, t, Actor{Name: profile.ActorHuman})),
		})
	}

	for _, t := range failedMoves(s) {
		f := t.FailedMove()
		v.Failed = append(v.Failed, FailedMoveView{
			ID: t.ID, Title: t.Title, Emoji: TaskEmoji(t.ID, t.Labels), Status: t.Status, On: f.On, To: f.To,
			Transition: f.Transition, Action: f.Action, Output: f.Output, Since: f.Time,
		})
	}

	for _, t := range asked {
		sequence, actor, question, _ := t.LastAsk()
		v.Questions = append(v.Questions, QuestionView{ID: t.ID, Sequence: sequence, Emoji: TaskEmoji(t.ID, t.Labels), Actor: actor, Question: question})
	}

	for _, c := range p.cardItems(s) {
		iv := ItemView{
			ID: c.Task.ID, Emoji: TaskEmoji(c.Task.ID, c.Task.Labels), Sequence: c.Seq, Type: c.Item.Type, Actor: c.Actor,
			Verb: c.verb(), Text: c.Text(), Response: cmp.Or(c.Type.Response, profile.ItemResponseNone),
		}
		for _, o := range c.Outcomes {
			choice := ItemChoice{Name: o, NoteRequired: c.outcome(o).NoteRequired(), Busy: c.words.busy[o]}
			if c.Type.Response == profile.ItemResponseChoice {
				choice.Label = o
				if _, outcome := c.Type.Outcomes[o]; outcome {
					choice.Label = strings.ReplaceAll(o, "-", " ")
				}
			}
			iv.Outcomes = append(iv.Outcomes, choice)
		}
		v.Items = append(v.Items, iv)
	}

	return v
}

// processOfSession returns the recorded process of the session of t with
// the ID session, and the zero [SessionProcess] when t has none.
func processOfSession(t *Task, session string) SessionProcess {
	if session == "" {
		return SessionProcess{}
	}
	for _, v := range sessionViews(t) {
		if v.SessionID == session {
			return v.Process
		}
	}
	return SessionProcess{}
}

// humanMoves returns the [TransitionView]s of the moves a human can make by
// hand from opts: it drops the synthetic ask/answer options (Verb set) and a
// triggered transition (On set), the same as [Project.writeNeedsBlock] does
// for the board's own text.
func humanMoves(opts []Option) []TransitionView {
	var moves []Option
	for _, o := range opts {
		if o.Verb != "" || o.Transition.On != "" {
			continue
		}
		moves = append(moves, o)
	}
	return transitionViews(moves)
}
