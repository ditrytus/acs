package board

import (
	"time"

	"github.com/ditrytus/acs/internal/eventlog"
)

// A TaskView is the complete, structured description of one task: every
// fact that `acs show` and `acs list` show today, plus what a task blocks,
// its sessions and what it waits for, in one shape that every output
// format renders. Field names are lower_snake_case, documented in
// README.md, and the same in JSON and YAML.
//
// Transitions is set only when the caller passed an actor: without one,
// acs show does not know which transitions are open, the same as in text.
type TaskView struct {
	ID        string    `json:"id" yaml:"id"`
	Title     string    `json:"title" yaml:"title"`
	Type      string    `json:"type" yaml:"type"`
	Workflow  string    `json:"workflow" yaml:"workflow"`
	Status    string    `json:"status" yaml:"status"`
	Category  string    `json:"category" yaml:"category"`
	Owner     string    `json:"owner,omitempty" yaml:"owner,omitempty"`
	Since     time.Time `json:"since" yaml:"since"`
	Workdir   string    `json:"workdir,omitempty" yaml:"workdir,omitempty"`
	Branch    string    `json:"branch,omitempty" yaml:"branch,omitempty"`
	BlockedBy []string  `json:"blocked_by,omitempty" yaml:"blocked_by,omitempty"`
	Blocks    []string  `json:"blocks,omitempty" yaml:"blocks,omitempty"`
	WaitsFor  []string  `json:"waits_for,omitempty" yaml:"waits_for,omitempty"`
	LastNote  string    `json:"last_note,omitempty" yaml:"last_note,omitempty"`

	Sessions    []SessionView    `json:"sessions,omitempty" yaml:"sessions,omitempty"`
	Transitions []TransitionView `json:"transitions,omitempty" yaml:"transitions,omitempty"`

	Body    string         `json:"body,omitempty" yaml:"body,omitempty"`
	History []HistoryEntry `json:"history,omitempty" yaml:"history,omitempty"`
}

// A SessionView is one session that ran, or runs, on a task: the fold of
// its session.* hook events into one entry. State is the short type of the
// last such event (started, waiting, stopped or ended), and Message is that
// event's own text: the wait message, the last assistant message's tail, or
// the end reason. Name, Backend and Ref come from a spawn record; they stay
// empty where the task has none.
type SessionView struct {
	Agent      string     `json:"agent" yaml:"agent"`
	SessionID  string     `json:"session_id,omitempty" yaml:"session_id,omitempty"`
	Name       string     `json:"name,omitempty" yaml:"name,omitempty"`
	Backend    string     `json:"backend,omitempty" yaml:"backend,omitempty"`
	Ref        string     `json:"ref,omitempty" yaml:"ref,omitempty"`
	Started    *time.Time `json:"started,omitempty" yaml:"started,omitempty"`
	State      string     `json:"state" yaml:"state"`
	StateSince time.Time  `json:"state_since" yaml:"state_since"`
	Message    string     `json:"message,omitempty" yaml:"message,omitempty"`
}

// A TransitionView is one transition open from a task's current status, for
// the actor that asked for the view, with the reasons that stop it now.
// Verb is empty for a plain move, or "ask", "ask --blocked-by" or "answer".
type TransitionView struct {
	Verb     string   `json:"verb,omitempty" yaml:"verb,omitempty"`
	To       string   `json:"to" yaml:"to"`
	Restrict []string `json:"restrict,omitempty" yaml:"restrict,omitempty"`
	On       string   `json:"on,omitempty" yaml:"on,omitempty"`
	Blocked  []string `json:"blocked,omitempty" yaml:"blocked,omitempty"`
	Info     []string `json:"info,omitempty" yaml:"info,omitempty"`
}

// A HistoryEntry is one event of a task's history. Summary is the same text
// that the text format and the board show for the event.
type HistoryEntry struct {
	Sequence int       `json:"sequence" yaml:"sequence"`
	Time     time.Time `json:"time" yaml:"time"`
	Actor    string    `json:"actor" yaml:"actor"`
	Type     string    `json:"type" yaml:"type"`
	Summary  string    `json:"summary" yaml:"summary"`
}

// TaskView returns the complete, structured view of task t within state s.
// a is the caller's actor, for [Project.Options]; a nil a leaves Transitions
// empty, the same as `acs show` does in text when it cannot detect an actor.
func (p *Project) TaskView(s *State, t *Task, a *Actor) TaskView {
	st := p.Status(t)
	v := TaskView{
		ID:        t.ID,
		Title:     t.Title,
		Type:      t.Type,
		Workflow:  t.Workflow,
		Status:    t.Status,
		Category:  st.Category,
		Owner:     st.Owner,
		Since:     t.Since,
		Workdir:   t.Workdir,
		Branch:    t.Branch,
		BlockedBy: append([]string(nil), t.BlockedBy...),
		Blocks:    s.Blocks(t.ID),
		WaitsFor:  p.openBlockers(s, t),
		LastNote:  t.LastNote,
		Sessions:  sessionViews(t.Events),
		Body:      t.Body,
		History:   historyViews(t.Events),
	}
	if a != nil {
		v.Transitions = transitionViews(p.Options(s, t, *a))
	}
	return v
}

// transitionViews converts [Option]s, as `acs show` prints them in text,
// into the structured shape that JSON and YAML render.
func transitionViews(opts []Option) []TransitionView {
	out := make([]TransitionView, 0, len(opts))
	for _, o := range opts {
		out = append(out, TransitionView{
			Verb:     o.Verb,
			To:       o.Transition.To,
			Restrict: append([]string(nil), o.Transition.Restrict...),
			On:       o.Transition.On,
			Blocked:  o.Blocked,
			Info:     o.Info,
		})
	}
	return out
}

// historyViews converts a task's events into the structured shape that JSON
// and YAML render, in the same order and with the same summary that the
// text format and the board show.
func historyViews(events []eventlog.Event) []HistoryEntry {
	out := make([]HistoryEntry, 0, len(events))
	for _, e := range events {
		out = append(out, HistoryEntry{
			Sequence: e.Seq(),
			Time:     e.Time,
			Actor:    e.Actor,
			Type:     e.ShortType(),
			Summary:  Describe(e),
		})
	}
	return out
}

// sessionViews folds a task's session.* events into one [SessionView] per
// session, keyed by the actor and the session ID, in the order each session
// first appears. It is pure derivation from events that already exist: no
// new state.
func sessionViews(events []eventlog.Event) []SessionView {
	type key struct{ agent, id string }
	var order []key
	views := map[key]*SessionView{}
	get := func(agent, id string) *SessionView {
		k := key{agent, id}
		v, ok := views[k]
		if !ok {
			v = &SessionView{Agent: agent, SessionID: id}
			views[k] = v
			order = append(order, k)
		}
		return v
	}
	for _, e := range events {
		var (
			id, state, message string
			started            *time.Time
		)
		switch e.ShortType() {
		case TypeSessionStarted:
			var d SessionStarted
			_ = e.DecodeData(&d)
			id, state = d.SessionID, "started"
			when := e.Time
			started = &when
		case TypeSessionStopped:
			var d SessionStopped
			_ = e.DecodeData(&d)
			id, state, message = d.SessionID, "stopped", d.MessageTail
		case TypeSessionEnded:
			var d SessionEnded
			_ = e.DecodeData(&d)
			id, state, message = d.SessionID, "ended", d.Reason
		case TypeSessionWaiting:
			var d SessionWaiting
			_ = e.DecodeData(&d)
			id, state, message = d.SessionID, "waiting", d.Message
		default:
			continue
		}
		v := get(e.Actor, id)
		if started != nil {
			v.Started = started
		}
		v.State, v.StateSince, v.Message = state, e.Time, message
	}
	out := make([]SessionView, 0, len(order))
	for _, k := range order {
		out = append(out, *views[k])
	}
	return out
}
