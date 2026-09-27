package board

import (
	"sort"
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
	Priority  *int      `json:"priority,omitempty" yaml:"priority,omitempty"`
	Owner     string    `json:"owner,omitempty" yaml:"owner,omitempty"`
	Since     time.Time `json:"since" yaml:"since"`
	Workdir   string    `json:"workdir,omitempty" yaml:"workdir,omitempty"`
	Branch    string    `json:"branch,omitempty" yaml:"branch,omitempty"`
	BlockedBy []string  `json:"blocked_by,omitempty" yaml:"blocked_by,omitempty"`
	Blocks    []string  `json:"blocks,omitempty" yaml:"blocks,omitempty"`
	WaitsFor  []string  `json:"waits_for,omitempty" yaml:"waits_for,omitempty"`
	LastNote  string    `json:"last_note,omitempty" yaml:"last_note,omitempty"`

	// Links is the task's outside references, by kind, from acs link.
	Links map[string]string `json:"links,omitempty" yaml:"links,omitempty"`

	// Labels is the task's labels, by name, from acs create/edit --label.
	Labels map[string]string `json:"labels,omitempty" yaml:"labels,omitempty"`

	// Emoji is the task's own [TaskEmoji]: its "emoji" label when valid,
	// else a stable pick by a hash of its ID. Always set; never the label
	// map's own raw, possibly invalid, value.
	Emoji string `json:"emoji" yaml:"emoji"`

	Sessions    []SessionView    `json:"sessions,omitempty" yaml:"sessions,omitempty"`
	Transitions []TransitionView `json:"transitions,omitempty" yaml:"transitions,omitempty"`

	Body    string         `json:"body,omitempty" yaml:"body,omitempty"`
	History []HistoryEntry `json:"history,omitempty" yaml:"history,omitempty"`
}

// A SessionView is one session on a task: the fold of a session.spawned/
// session.closed pair ([Session]) and the matching session.started/stopped/
// ended/waiting hook events into one entry, matched by agent type and by
// position (the nth spawn record for an agent pairs with the nth hook
// session for that agent). State is spawned (a spawn record with no hook
// event yet), started, waiting, stopped, ended, or closed (the entry's
// spawn record has closed; this overrides whatever the hook events show,
// since a closed backend session is final). Message is the hook's own text
// (the wait message, the last assistant message's tail, or the end reason),
// or the close result (closed, gone or cannot-close) once closed. Name,
// Backend and Ref come from the spawn record and stay empty without one;
// SessionID, Started and Message stay empty without a hook event.
//
// Prompt is one of [PromptCurrent], [PromptAcked] or [PromptStale] — empty
// for a session with no [SessionSpawned.PromptHash] at all: one a human
// started by hand, or one a version of acs before the stale-prompt notice
// recorded. [Project.TaskView] fills it in, and PromptHash and PromptSince
// with it, by recomposing the prompt for Agent and the task's own current
// status; [sessionViews] itself, which only reads events, cannot.
// PromptHash is the session's own current reference: the most recent
// session.prompt-acked event's NewHash for Agent, or the spawn record's own
// PromptHash with none. PromptSince is when that reference was set.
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

	Prompt      string     `json:"prompt,omitempty" yaml:"prompt,omitempty"`
	PromptHash  string     `json:"prompt_hash,omitempty" yaml:"prompt_hash,omitempty"`
	PromptSince *time.Time `json:"prompt_since,omitempty" yaml:"prompt_since,omitempty"`

	// CanFocus is true when Backend implements [Focuser], so [Project.Focus]
	// can bring this session's own window to the front: the dashboard's own
	// signal to show, or hide, its "jump to a window" button (D23, ACS-75).
	// False for a session with no backend recorded, or one whose backend
	// cannot ([TerminalBackend], [NoneBackend]). See [Project.CanFocus].
	CanFocus bool `json:"can_focus,omitempty" yaml:"can_focus,omitempty"`

	// promptAgent and promptAcked carry what [sessionViews] already knows
	// about this entry's own spawn record, for [Project.TaskView]'s later
	// prompt pass; they are not part of the view's own JSON or YAML.
	promptAgent string
	promptAcked bool
}

// The three states [SessionView.Prompt] can name.
const (
	PromptCurrent = "current" // matches its reference; never acknowledged, or acknowledged and unchanged since
	PromptAcked   = "acked"   // matches its reference, which `acs prompt --ack` set
	PromptStale   = "stale"   // does not match its reference
)

// A TransitionView is one transition open from a task's current status, for
// the actor that asked for the view, with the reasons that stop it now.
// Name is empty for the synthetic ask/answer options, which are not a
// profile-declared transition. Verb is empty for a plain move, or "ask",
// "ask --blocked-by" or "answer".
type TransitionView struct {
	Name     string   `json:"name,omitempty" yaml:"name,omitempty"`
	Verb     string   `json:"verb,omitempty" yaml:"verb,omitempty"`
	To       string   `json:"to" yaml:"to"`
	Restrict []string `json:"restrict,omitempty" yaml:"restrict,omitempty"`
	On       string   `json:"on,omitempty" yaml:"on,omitempty"`
	Blocked  []string `json:"blocked,omitempty" yaml:"blocked,omitempty"`
	Info     []string `json:"info,omitempty" yaml:"info,omitempty"`
}

// A HistoryEntry is one event of a task's history. Summary is the same text
// that the text format and the board show for the event. Output is a
// check.ran event's own command output, which Summary never carries (D23,
// ACS-74): the dashboard's drawer is the first place that shows it once the
// event is logged, past the refusal message the move itself already got.
type HistoryEntry struct {
	Sequence int       `json:"sequence" yaml:"sequence"`
	Time     time.Time `json:"time" yaml:"time"`
	Actor    string    `json:"actor" yaml:"actor"`
	Type     string    `json:"type" yaml:"type"`
	Summary  string    `json:"summary" yaml:"summary"`
	Output   string    `json:"output,omitempty" yaml:"output,omitempty"`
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
		Priority:  t.Priority,
		Owner:     st.Owner,
		Since:     t.Since,
		Workdir:   t.Workdir,
		Branch:    t.Branch,
		BlockedBy: append([]string(nil), t.BlockedBy...),
		Blocks:    s.Blocks(t.ID),
		WaitsFor:  p.openBlockers(s, t),
		LastNote:  t.LastNote,
		Links:     t.Links,
		Labels:    t.Labels,
		Emoji:     TaskEmoji(t.ID, t.Labels),
		Sessions:  sessionViews(t),
		Body:      t.Body,
		History:   historyViews(t.Events),
	}
	p.fillPromptStates(v.Sessions, t.Status)
	for i := range v.Sessions {
		v.Sessions[i].CanFocus = p.CanFocus(v.Sessions[i].Backend)
	}
	if a != nil {
		v.Transitions = transitionViews(p.Options(s, t, *a))
	}
	return v
}

// ProjectSessions returns s's project-scope sessions (ACS-124): one
// [SessionView] for each project-scope agent type the profile declares that
// [ProjectSessionViews] has a recorded session for, in
// [profile.Profile.ProjectScopeAgentOrder] — the coordinator first — with
// each one's own CanFocus filled the same way [Project.TaskView] fills a
// task's. An agent type the log never recorded a project session for is
// left out entirely, not given an empty entry.
func (p *Project) ProjectSessions(s *State) []SessionView {
	byAgent := map[string]SessionView{}
	for _, v := range ProjectSessionViews(s.Events) {
		v.CanFocus = p.CanFocus(v.Backend)
		byAgent[v.Agent] = v
	}
	var out []SessionView
	for _, agent := range p.Profile.ProjectScopeAgentOrder() {
		if v, ok := byAgent[agent]; ok {
			out = append(out, v)
		}
	}
	return out
}

// fillPromptStates sets each session's own [SessionView.Prompt], by
// recomposing the prompt for its agent and status (the task's current one,
// the same status every live session of it works in), and comparing the
// result's hash to the session's own PromptHash, already resolved by
// [sessionViews] from its spawn record and any session.prompt-acked event.
// A session with no PromptHash at all (promptAgent left empty) is not
// touched: nothing to check, per [Project.CheckStalePrompt]'s own rule.
// composeCache avoids recomposing once per session of the same agent, since
// every live session on one task shares the one current status.
func (p *Project) fillPromptStates(sessions []SessionView, status string) {
	composeCache := map[string]string{}
	for i := range sessions {
		v := &sessions[i]
		if v.promptAgent == "" {
			continue
		}
		hash, ok := composeCache[v.promptAgent]
		if !ok {
			current, err := p.ComposePrompt(v.promptAgent, status)
			if err != nil {
				continue
			}
			hash = hashText(current.Text)
			composeCache[v.promptAgent] = hash
		}
		switch {
		case hash != v.PromptHash:
			v.Prompt = PromptStale
		case v.promptAcked:
			v.Prompt = PromptAcked
		default:
			v.Prompt = PromptCurrent
		}
	}
}

// transitionViews converts [Option]s, as `acs show` prints them in text,
// into the structured shape that JSON and YAML render.
func transitionViews(opts []Option) []TransitionView {
	out := make([]TransitionView, 0, len(opts))
	for _, o := range opts {
		out = append(out, TransitionView{
			Name:     o.Transition.Name,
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
		v := HistoryEntry{
			Sequence: e.Seq(),
			Time:     e.Time,
			Actor:    e.Actor,
			Type:     e.ShortType(),
			Summary:  Describe(e),
		}
		if e.ShortType() == TypeCheckRan {
			var d CheckRan
			if err := e.DecodeData(&d); err == nil {
				v.Output = d.Output
			}
		}
		out = append(out, v)
	}
	return out
}

// hookSession is one session.started/stopped/ended/waiting group: the
// hook-derived half of a [SessionView], before it is matched with a spawn
// record.
type hookSession struct {
	agent, id  string
	firstSeen  time.Time
	started    *time.Time
	state      string
	stateSince time.Time
	message    string
}

// hookSessions folds a task's session.started/stopped/ended/waiting events
// into one [hookSession] per agent and session ID, in the order each session
// first appears.
func hookSessions(events []eventlog.Event) []*hookSession {
	type key struct{ agent, id string }
	var order []key
	byKey := map[key]*hookSession{}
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
		k := key{e.Actor, id}
		hs, ok := byKey[k]
		if !ok {
			hs = &hookSession{agent: e.Actor, id: id, firstSeen: e.Time}
			byKey[k] = hs
			order = append(order, k)
		}
		if started != nil {
			hs.started = started
		}
		hs.state, hs.stateSince, hs.message = state, e.Time, message
	}
	out := make([]*hookSession, 0, len(order))
	for _, k := range order {
		out = append(out, byKey[k])
	}
	return out
}

// spawnRecord is one session.spawned event, with the session.closed event
// that later named the same Backend and Ref, if any: the spawn-side half of
// a [SessionView], before it is matched with a hook session. It mirrors
// [State.apply]'s own fold of the same two event types into [Task.Sessions],
// but keeps the time of each event, which [Session] does not.
type spawnRecord struct {
	Session
	spawnedAt time.Time
	closedAt  time.Time
}

// spawnRecords folds a task's session.spawned, session.closed and
// session.prompt-acked events, in the order each session.spawned event
// appears. A session.prompt-acked event, like [State.apply]'s own fold of
// it, updates the last spawnRecord of its own agent, whether or not that
// one has closed since: an ack of a session that has already ended still
// belongs to the record of the session it acked.
func spawnRecords(events []eventlog.Event) []*spawnRecord {
	var out []*spawnRecord
	for _, e := range events {
		switch e.ShortType() {
		case TypeSessionSpawned:
			var d SessionSpawned
			_ = e.DecodeData(&d)
			out = append(out, &spawnRecord{
				Session:   Session{Agent: d.Agent, Name: d.Name, Backend: d.Backend, Ref: d.Ref, PromptHash: d.PromptHash},
				spawnedAt: e.Time,
			})
		case TypeSessionPromptAcked:
			var d SessionPromptAcked
			_ = e.DecodeData(&d)
			for i := len(out) - 1; i >= 0; i-- {
				if out[i].Agent == d.Agent {
					out[i].AckedHash, out[i].AckedAt = d.NewHash, e.Time
					break
				}
			}
		case TypeSessionClosed:
			var d SessionClosed
			_ = e.DecodeData(&d)
			for _, sp := range out {
				if !sp.Closed && sp.Backend == d.Backend && sp.Ref == d.Ref {
					sp.Closed, sp.Result, sp.closedAt = true, d.Result, e.Time
					break
				}
			}
		}
	}
	return out
}

// sessionViews returns one [SessionView] per session on t, folding
// [hookSessions] (the session.* hook events) and [spawnRecords] (acs spawn's
// own session.spawned/session.closed events) into a single list: no second
// list of sessions. It is [sessionViewsOf] of t's own events.
func sessionViews(t *Task) []SessionView {
	return sessionViewsOf(t.Events)
}

// ProjectSessionViews returns the latest [SessionView] for each
// project-scope agent type that events ever recorded a session.spawned
// event for with no task ([projectEvents]): [Project.Start]'s own history,
// folded the same way [sessionViews] folds one task's. Unlike a task, which
// keeps every session it ever had, only the most recently spawned session
// per agent survives here — a second start replaces the fold's record of
// the first, since a project-scope agent runs at most one session at a
// time (D29). The result is sorted by agent name; [Project.ProjectSessions]
// reorders it with the coordinator first.
func ProjectSessionViews(events []eventlog.Event) []SessionView {
	latest := map[string]SessionView{}
	for _, v := range sessionViewsOf(projectEvents(events)) {
		latest[v.Agent] = v
	}
	agents := make([]string, 0, len(latest))
	for agent := range latest {
		agents = append(agents, agent)
	}
	sort.Strings(agents)
	out := make([]SessionView, 0, len(agents))
	for _, agent := range agents {
		out = append(out, latest[agent])
	}
	return out
}

// sessionViewsOf is [sessionViews]'s own worker, over a raw event slice
// rather than a [Task], so [ProjectSessionViews] can share it for a
// project-scope agent's own events ([projectEvents]), with no task to hold
// them. The two sources share no session identifier, so they are matched
// by agent type and by position: the nth spawn record for an agent pairs
// with the nth hook session for that agent, on the reasoning that the
// workflow runs at most one session of a given agent type at a time, so the
// two sequences advance together. A surplus on either side (a spawn record
// with no hook event yet, or a hook session from before acs spawn recorded
// sessions) becomes its own entry. It is pure derivation from events that
// already exist: no new state.
func sessionViewsOf(events []eventlog.Event) []SessionView {
	hooksByAgent := map[string][]*hookSession{}
	for _, hs := range hookSessions(events) {
		hooksByAgent[hs.agent] = append(hooksByAgent[hs.agent], hs)
	}
	spawnsByAgent := map[string][]*spawnRecord{}
	for _, sp := range spawnRecords(events) {
		spawnsByAgent[sp.Agent] = append(spawnsByAgent[sp.Agent], sp)
	}
	agents := make([]string, 0, len(hooksByAgent))
	seen := map[string]bool{}
	for agent := range hooksByAgent {
		if !seen[agent] {
			seen[agent] = true
			agents = append(agents, agent)
		}
	}
	for agent := range spawnsByAgent {
		if !seen[agent] {
			seen[agent] = true
			agents = append(agents, agent)
		}
	}
	sort.Strings(agents)

	type ordered struct {
		view  SessionView
		order time.Time
	}
	var all []ordered
	for _, agent := range agents {
		hooks, spawns := hooksByAgent[agent], spawnsByAgent[agent]
		n := len(hooks)
		if len(spawns) > n {
			n = len(spawns)
		}
		for i := 0; i < n; i++ {
			v := SessionView{Agent: agent}
			var order time.Time
			if i < len(hooks) {
				hs := hooks[i]
				v.SessionID, v.Started = hs.id, hs.started
				v.State, v.StateSince, v.Message = hs.state, hs.stateSince, hs.message
				order = hs.firstSeen
			}
			if i < len(spawns) {
				sp := spawns[i]
				v.Name, v.Backend, v.Ref = sp.Name, sp.Backend, sp.Ref
				if order.IsZero() || sp.spawnedAt.Before(order) {
					order = sp.spawnedAt
				}
				if i >= len(hooks) {
					v.State, v.StateSince = "spawned", sp.spawnedAt
				}
				if sp.Closed {
					v.State, v.StateSince, v.Message = "closed", sp.closedAt, sp.Result
				}
				if hash, ok := sp.Session.ReferenceHash(); ok {
					v.promptAgent, v.PromptHash, v.promptAcked = agent, hash, sp.AckedHash != ""
					since := sp.Session.ReferenceSince(sp.spawnedAt)
					v.PromptSince = &since
				}
			}
			all = append(all, ordered{v, order})
		}
	}
	sort.SliceStable(all, func(i, j int) bool { return all[i].order.Before(all[j].order) })
	out := make([]SessionView, len(all))
	for i, o := range all {
		out[i] = o.view
	}
	return out
}
