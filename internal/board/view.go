package board

import (
	"cmp"
	"fmt"
	"slices"
	"sort"
	"time"

	"github.com/ditrytus/acs/internal/eventlog"
	"github.com/ditrytus/acs/internal/harness"
	"github.com/ditrytus/acs/internal/profile"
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
	ID         string    `json:"id" yaml:"id"`
	Title      string    `json:"title" yaml:"title"`
	Type       string    `json:"type" yaml:"type"`
	Workflow   string    `json:"workflow" yaml:"workflow"`
	Status     string    `json:"status" yaml:"status"`
	Category   string    `json:"category" yaml:"category"`
	Priority   *int      `json:"priority,omitempty" yaml:"priority,omitempty"`
	Owner      string    `json:"owner,omitempty" yaml:"owner,omitempty"`
	Since      time.Time `json:"since" yaml:"since"`
	Workdir    string    `json:"workdir,omitempty" yaml:"workdir,omitempty"`
	Branch     string    `json:"branch,omitempty" yaml:"branch,omitempty"`
	BranchFrom string    `json:"branch_from,omitempty" yaml:"branch_from,omitempty"`
	BlockedBy  []string  `json:"blocked_by,omitempty" yaml:"blocked_by,omitempty"`
	Blocks     []string  `json:"blocks,omitempty" yaml:"blocks,omitempty"`
	WaitsFor   []string  `json:"waits_for,omitempty" yaml:"waits_for,omitempty"`

	// StackedOn is the ID of the task that this task is stacked on, with
	// that base's branch and status; StackedBy is the tasks stacked on
	// this one.
	StackedOn       string   `json:"stacked_on,omitempty" yaml:"stacked_on,omitempty"`
	StackedOnBranch string   `json:"stacked_on_branch,omitempty" yaml:"stacked_on_branch,omitempty"`
	StackedOnStatus string   `json:"stacked_on_status,omitempty" yaml:"stacked_on_status,omitempty"`
	StackedBy       []string `json:"stacked_by,omitempty" yaml:"stacked_by,omitempty"`

	// After is the tasks that this task finishes after; AwaitedBy is the
	// tasks that list this one in their after list.
	After     []string `json:"after,omitempty" yaml:"after,omitempty"`
	AwaitedBy []string `json:"awaited_by,omitempty" yaml:"awaited_by,omitempty"`

	// Waits lists the open items that keep the task in its status.
	Waits []WaitView `json:"waits,omitempty" yaml:"waits,omitempty"`

	LastNote string `json:"last_note,omitempty" yaml:"last_note,omitempty"`

	// Undelivered is the pointers that the engine owes for items of the task.
	Undelivered []Undelivered `json:"undelivered,omitempty" yaml:"undelivered,omitempty"`

	// Links is the task's outside references, by kind, from acs link.
	Links map[string]string `json:"links,omitempty" yaml:"links,omitempty"`

	// Labels is the task's labels, by name, from acs create/edit --label.
	Labels map[string]string `json:"labels,omitempty" yaml:"labels,omitempty"`

	// Emoji is the task's own [TaskEmoji]: its "emoji" label when valid,
	// else a stable pick by a hash of its ID. Always set; never the label
	// map's own raw, possibly invalid, value.
	Emoji string `json:"emoji" yaml:"emoji"`

	Sessions []SessionView `json:"sessions,omitempty" yaml:"sessions,omitempty"`

	// Stale is set when the task is stale now: see [Project.Stale].
	Stale *TaskStale `json:"stale,omitempty" yaml:"stale,omitempty"`

	Transitions []TransitionView `json:"transitions,omitempty" yaml:"transitions,omitempty"`

	Body    string         `json:"body,omitempty" yaml:"body,omitempty"`
	History []HistoryEntry `json:"history,omitempty" yaml:"history,omitempty"`
}

// A SubagentView is the tool calls of the subagents of one session. InTool and
// InToolSince are the tool call of a subagent that has run longest, empty and
// zero when none runs. LastActivity is the time of the last tool use of a
// subagent, zero when none ended yet.
type SubagentView struct {
	InTool       string    `json:"in_tool,omitempty" yaml:"in_tool,omitempty"`
	InToolSince  time.Time `json:"in_tool_since,omitzero" yaml:"in_tool_since,omitempty"`
	LastActivity time.Time `json:"last_activity,omitzero" yaml:"last_activity,omitempty"`
}

// A SessionView is one session on a task: the fold of a session.spawned/
// session.closed pair ([Session]) and the matching session.started/
// turn-started/stopped/ended/waiting hook events into one entry, matched by
// agent type and by time, and for a resume by session ID (see
// [sessionViewsOf]). State is spawned (a spawn record with no hook event yet),
// started, waiting, stopped, ended, or closed (the entry's spawn record has
// closed; this overrides whatever the hook events show, since a closed backend
// session is final). Message is the hook's own text (the wait message, the last
// assistant message's tail, or the end reason), or the close result (closed,
// gone or cannot-close) once closed. Name, Backend and Ref come from the spawn
// record and stay empty without one; SessionID, Started and Message stay empty
// without a hook event.
//
// Prompt is one of [PromptCurrent], [PromptAcked] or [PromptStale] — empty
// for a session with no [SessionSpawned.PromptHash] at all: one a human
// started by hand, or one a version of acs before the stale-prompt notice
// recorded. [Project.SessionViews] fills it in, by recomposing the prompt
// that a spawn would hand Agent on the task now; [sessionViews] itself,
// which only reads events, sets PromptHash and PromptSince only.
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
	// Waits is the [SessionWaiting.Waits] of a session in state "waiting",
	// empty for a report with no kind and in every other state.
	Waits string `json:"waits,omitempty" yaml:"waits,omitempty"`

	// TurnOrigin is what gave the session the prompt of its current turn, or
	// of its last one when the turn ended. It is [harness.OriginUnknown] when
	// the harness did not say, and for a turn with no recorded prompt.
	TurnOrigin harness.TurnOrigin `json:"turn_origin" yaml:"turn_origin"`

	// Background is the background work that the last stop of the session
	// reported.
	Background SessionBackground `json:"background" yaml:"background"`

	// LastActivity is the time of the session's last tool use, and LastTool
	// the name of that tool: the session's heartbeat ([Project.RecordToolUse]),
	// zero and empty when it has none. A heartbeat newer than the session's
	// last hook event makes State "started" ([Project.applyHeartbeats]).
	LastActivity time.Time `json:"last_activity,omitzero" yaml:"last_activity,omitempty"`
	LastTool     string    `json:"last_tool,omitempty" yaml:"last_tool,omitempty"`

	// InTool is the tool that a "started" session runs now, and InToolSince
	// its start ([Project.RecordToolStart]), empty and zero when it runs none.
	InTool      string    `json:"in_tool,omitempty" yaml:"in_tool,omitempty"`
	InToolSince time.Time `json:"in_tool_since,omitzero" yaml:"in_tool_since,omitempty"`

	// Subagent is what the harness reported about the tool calls of the
	// session's subagents. It is nil when the harness reported no such call,
	// which means "not known": a harness that cannot label such a call counts
	// it as the session's own.
	Subagent *SubagentView `json:"subagent,omitempty" yaml:"subagent,omitempty"`

	// ProcessGone is true for a live session whose recorded process no
	// longer runs, and ProcessGoneSince is when the dashboard first saw
	// that; it is zero outside the dashboard. Both are computed for each
	// view and are not in the log. [Project.TaskView] leaves them unset:
	// see [Project.MarkGoneProcesses].
	ProcessGone      bool      `json:"process_gone,omitempty" yaml:"process_gone,omitempty"`
	ProcessGoneSince time.Time `json:"process_gone_since,omitzero" yaml:"process_gone_since,omitempty"`

	// Process is the harness process that the session recorded at its
	// start.
	Process SessionProcess `json:"-" yaml:"-"`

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
	spawnSeq    int
	// unprompted is true when no recorded prompt started what the session
	// does after its latest stop.
	unprompted bool
}

// SessionBackground is what the last stop of a session said about its
// background work. Known is false when no stop said anything, and Work is
// then empty; a Known record with no Work means that there was none.
// BeforeTurn is true when a turn started after that stop, so the record can
// be old. The record is the report of that moment: acs does not look whether
// the work still runs. The work ends with the process of the session, so a
// session that ended, is closed or lost its process has Known false.
type SessionBackground struct {
	Known      bool                     `json:"known" yaml:"known"`
	BeforeTurn bool                     `json:"before_turn,omitempty" yaml:"before_turn,omitempty"`
	Work       []harness.BackgroundWork `json:"work,omitempty" yaml:"work,omitempty"`
}

// MarkGone records on v that its process no longer runs. since is when that
// was first seen, zero when nobody kept the time.
func (v *SessionView) MarkGone(since time.Time) {
	v.ProcessGone, v.ProcessGoneSince = true, since
	v.Background = SessionBackground{}
}

// Gone reports whether the process of the session is gone: a lookup found it
// so, or the log says that the session ended because of it.
func (v SessionView) Gone() bool {
	return v.ProcessGone || v.State == "ended" && v.Message == reasonGone
}

// The three states [SessionView.Prompt] can name.
const (
	PromptCurrent = "current" // matches its reference; never acknowledged, or acknowledged and unchanged since
	PromptAcked   = "acked"   // matches its reference, which `acs prompt --ack` set
	PromptStale   = "stale"   // does not match its reference
)

// A TaskStale tells that a task is stale: the agent type that owns its
// status has been silent since Since, the time of the task's last event, for
// longer than its stale_after, and its session is in the state Session
// ("idle", "ended", "gone" or "none"). It carries no length of silence: a
// client counts that from Since, so the view stays the same while time
// passes.
type TaskStale struct {
	Since   time.Time `json:"since" yaml:"since"`
	Session string    `json:"session" yaml:"session"`
}

// A TransitionView is one transition open from a task's current status, for
// the actor that asked for the view, with the reasons that stop it now.
// Name is empty for the synthetic ask/answer options, which are not a
// profile-declared transition. Verb is empty for a plain move, or "ask",
// "ask --blocked-by" or "answer".
type TransitionView struct {
	Name     string   `json:"name,omitempty" yaml:"name,omitempty"`
	Verb     string   `json:"verb,omitempty" yaml:"verb,omitempty"`
	To       string   `json:"to,omitempty" yaml:"to,omitempty"`
	Restrict []string `json:"restrict,omitempty" yaml:"restrict,omitempty"`
	On       string   `json:"on,omitempty" yaml:"on,omitempty"`
	Blocked  []string `json:"blocked,omitempty" yaml:"blocked,omitempty"`
	Info     []string `json:"info,omitempty" yaml:"info,omitempty"`
}

// A HistoryEntry is one event of a task's history. Summary is the same text
// that the text format and the board show for the event. Output is a
// check.ran event's own command output, which Summary never carries.
type HistoryEntry struct {
	Sequence int       `json:"sequence" yaml:"sequence"`
	Time     time.Time `json:"time" yaml:"time"`
	Actor    string    `json:"actor" yaml:"actor"`
	Type     string    `json:"type" yaml:"type"`
	Summary  string    `json:"summary" yaml:"summary"`
	Output   string    `json:"output,omitempty" yaml:"output,omitempty"`

	// Block is the free text the event carries as written, with its
	// newlines and markup (see [EventBlock]); Summary holds it flattened. It
	// is for the dashboard and is not part of the JSON or YAML shape.
	Block string `json:"-" yaml:"-"`

	// Line is [DescribeInTask] of the event, for the dashboard.
	Line string `json:"-" yaml:"-"`
}

// TaskView returns the complete, structured view of task t within state s.
// a is the caller's actor, for [Project.Options]; a nil a leaves Transitions
// empty, the same as `acs show` does in text when it cannot detect an actor.
//
// The error is the error of [Task.Events].
func (p *Project) TaskView(s *State, t *Task, a *Actor) (TaskView, error) {
	v, err := p.TaskViewWithoutHistory(s, t, a)
	if err != nil {
		return TaskView{}, err
	}
	events, err := t.Events()
	if err != nil {
		return TaskView{}, err
	}
	v.History = historyViews(events)
	return v, nil
}

// TaskViewWithoutHistory is [Project.TaskView] without History. It leaves
// out the history of t, so it asks for no raw event. A caller that does not
// show the history uses it.
func (p *Project) TaskViewWithoutHistory(s *State, t *Task, a *Actor) (TaskView, error) {
	st := p.Status(t)
	v := TaskView{
		ID:          t.ID,
		Title:       t.Title,
		Type:        t.Type,
		Workflow:    t.Workflow,
		Status:      t.Status,
		Category:    st.Category,
		Priority:    t.Priority,
		Owner:       st.Owner,
		Since:       t.Since,
		Workdir:     t.Workdir,
		Branch:      t.Branch,
		BranchFrom:  t.BranchFrom,
		BlockedBy:   append([]string(nil), t.BlockedBy...),
		Blocks:      s.Blocks(t.ID),
		WaitsFor:    p.openBlockers(s, t),
		StackedOn:   t.StackedOn,
		StackedBy:   s.StackedBy(t.ID),
		After:       append([]string(nil), t.After...),
		AwaitedBy:   s.AwaitedBy(t.ID),
		Waits:       p.WaitViews(t),
		LastNote:    t.LastNote,
		Undelivered: p.Undelivered(t),
		Links:       t.Links,
		Labels:      t.Labels,
		Emoji:       TaskEmoji(t.ID, t.Labels),
		Sessions:    p.SessionViews(t),
		Body:        t.Body,
	}
	if base, ok := s.Tasks[t.StackedOn]; ok {
		v.StackedOnBranch, v.StackedOnStatus = base.Branch, base.Status
	}
	sv, stale := p.staleView(t, p.Log.Now())
	if stale {
		v.Stale = &TaskStale{Since: sv.Since, Session: sv.Session}
	}
	for i := range v.Sessions {
		v.Sessions[i].CanFocus = p.CanFocus(v.Sessions[i].Backend)
	}
	if a != nil {
		v.Transitions = transitionViews(p.Options(s, t, *a))
	}
	return v, nil
}

// ProjectSessions returns s's project-scope sessions (ACS-124): one
// [SessionView] for each project-scope agent type the profile declares that
// [ProjectSessionViews] has a recorded session for, in
// [profile.Profile.ProjectScopeAgentOrder] — the coordinator first — with
// each one's own CanFocus filled the same way [Project.TaskView] fills a
// task's. An agent type the log never recorded a project session for is
// left out entirely, not given an empty entry.
//
// The error is the error of [State.ProjectEvents].
func (p *Project) ProjectSessions(s *State) ([]SessionView, error) {
	views, err := p.shownProjectSessions(s)
	if err != nil {
		return nil, err
	}
	p.applyHeartbeats(views)
	for i := range views {
		views[i].CanFocus = p.CanFocus(views[i].Backend)
	}
	return views, nil
}

// shownProjectSessions returns the entries of [ProjectSessionViews] for the
// project-scope agent types of the profile, in their order.
func (p *Project) shownProjectSessions(s *State) ([]SessionView, error) {
	events, err := s.ProjectEvents()
	if err != nil {
		return nil, err
	}
	byAgent := map[string]SessionView{}
	for _, v := range ProjectSessionViews(events) {
		byAgent[v.Agent] = v
	}
	var out []SessionView
	for _, agent := range p.Profile.ProjectScopeAgentOrder() {
		if v, ok := byAgent[agent]; ok {
			out = append(out, v)
		}
	}
	return out, nil
}

// fillPromptStates sets each session's own [SessionView.Prompt], by
// recomposing the prompt that a spawn would hand its agent on t now, and
// comparing the result's hash to the session's own PromptHash, already resolved by
// [sessionViews] from its spawn record and any session.prompt-acked event.
// A session with no PromptHash at all (promptAgent left empty) is not
// touched: nothing to check, per [Project.CheckStalePrompt]'s own rule.
func (p *Project) fillPromptStates(sessions []SessionView, t *Task) {
	p.fillPromptStatesWith(sessions, t, p.composed)
}

// fillPromptStatesWith is [Project.fillPromptStates] with the prompts that
// compose gives.
func (p *Project) fillPromptStatesWith(sessions []SessionView, t *Task, compose func(string, []profile.StatusRef, *Task) (composedPrompt, error)) {
	for i := range sessions {
		v := &sessions[i]
		if v.promptAgent == "" {
			continue
		}
		spawnStatus := t.spawnStatusAt(v.promptAgent, v.spawnSeq)
		current, err := compose(v.promptAgent, p.taskPromptRefs(t, v.promptAgent, spawnStatus), t)
		if err != nil {
			continue
		}
		switch {
		case current.hash != v.PromptHash:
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
			Block:    EventBlock(e),
			Line:     DescribeInTask(e),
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

// hookSession is one session.started/turn-started/stopped/ended/waiting group: the
// hook-derived half of a [SessionView], before it is matched with a spawn
// record.
type hookSession struct {
	agent, id  string
	firstSeen  time.Time
	started    *time.Time
	state      string
	stateSince time.Time
	message    string
	waits      string // the [SessionWaiting.Waits] of a waiting state
	background SessionBackground
	origin     harness.TurnOrigin // the origin of the latest turn, empty if none is known
	// afterStop is true when a stop followed the latest session.turn-started
	// event. queuedAfterStop is true when a queued prompt followed that stop:
	// the first such prompt started the current turn.
	afterStop, queuedAfterStop bool

	// pid and pidStarted are the harness process that the session's
	// session.started event recorded; both are zero when it recorded none.
	pid        int
	pidStarted time.Time

	// process is the harness process that the latest session.started event
	// recorded, zero when that one recorded none.
	process SessionProcess

	// turned is true when a session.turn-started or session.prompt-queued event
	// followed the latest session.started event: somebody gave the session work
	// since it came up.
	turned bool

	// inTurn is true when the latest hook event of the session shows a turn
	// in flight: a session.turn-started or a session.waiting.
	inTurn bool
}

// hookFold keeps one [hookSession] per agent and session ID, in the order
// each session first appears, and one [sessionTail] per agent and actor
// session, and updates them one event at a time. The zero value is an empty
// fold. [State] keeps one for each task and one for the project, so that a
// caller that needs only this state does not walk the events again.
type hookFold struct {
	order []hookKey
	byKey map[hookKey]*hookSession

	// tails is keyed by the actor and the actor session of an event, because an
	// event that no hook wrote names no session in its data.
	tails map[hookKey]sessionTail
}

// sessionTail is what the latest events of one session left behind.
type sessionTail struct {
	// openTurn is the turn ID of the latest session.turn-started or
	// session.prompt-queued event, empty after a later session.stopped or
	// session.ended.
	openTurn string

	// waitingSince is the time of the latest event of the session when that
	// event is a session.waiting, and zero when it is not.
	waitingSince time.Time
}

// applyTail folds e, of any type, into the tail of its session.
func (f *hookFold) applyTail(e eventlog.Event) {
	if e.ActorSession == "" {
		return
	}
	k := hookKey{e.Actor, e.ActorSession}
	tail := f.tails[k]
	tail.waitingSince = time.Time{}
	switch e.ShortType() {
	case TypeSessionTurnStarted, TypeSessionPromptQueued:
		d, _ := turnData(e)
		tail.openTurn = d.TurnID
	case TypeSessionStopped, TypeSessionEnded:
		tail.openTurn = ""
	case TypeSessionWaiting:
		tail.waitingSince = e.Time
	}
	if f.tails == nil {
		f.tails = map[hookKey]sessionTail{}
	}
	f.tails[k] = tail
}

type hookKey struct{ agent, id string }

// apply folds e into f. Only the tail of a session changes at an event that is
// not a hook event.
func (f *hookFold) apply(e eventlog.Event) {
	f.applyTail(e)
	var (
		id, state, message string
		waits              string
		started            *time.Time
		pid                int
		pidStarted         time.Time
		resets, turn       bool
		origin             harness.TurnOrigin
		stopped            *SessionStopped
	)
	switch e.ShortType() {
	case TypeSessionPromptQueued:
		// A queued prompt is work for the session, but no change of its state.
		var d SessionPromptQueued
		_ = e.DecodeData(&d)
		if hs, ok := f.byKey[hookKey{e.Actor, d.SessionID}]; ok {
			hs.turned = true
			if hs.afterStop {
				if !hs.queuedAfterStop {
					hs.origin, hs.queuedAfterStop = d.Origin, true
				}
				// A prompt queued after the last stop starts a turn,
				// whatever came between the stop and the prompt.
				hs.background.BeforeTurn = hs.background.Known
			}
		}
		return
	case TypeSessionStarted:
		var d SessionStarted
		_ = e.DecodeData(&d)
		id, state = d.SessionID, "started"
		pid, pidStarted = d.PID, d.PIDStarted
		when := e.Time
		started = &when
		resets = true
	case TypeSessionTurnStarted:
		var d SessionTurnStarted
		_ = e.DecodeData(&d)
		id, state, message = d.SessionID, "started", d.Text
		turn, origin = true, d.Origin
	case TypeSessionStopped:
		var d SessionStopped
		_ = e.DecodeData(&d)
		id, state, message = d.SessionID, "stopped", d.MessageTail
		stopped = &d
	case TypeSessionEnded:
		var d SessionEnded
		_ = e.DecodeData(&d)
		id, state, message = d.SessionID, "ended", d.Reason
	case TypeSessionWaiting:
		var d SessionWaiting
		_ = e.DecodeData(&d)
		id, state, message, waits = d.SessionID, "waiting", d.Text(), d.Waits()
	default:
		return
	}
	k := hookKey{e.Actor, id}
	hs, ok := f.byKey[k]
	if !ok {
		if f.byKey == nil {
			f.byKey = map[hookKey]*hookSession{}
		}
		hs = &hookSession{agent: e.Actor, id: id, firstSeen: e.Time}
		f.byKey[k] = hs
		f.order = append(f.order, k)
	}
	if started != nil {
		hs.started = started
	}
	if resets {
		// The background work of a harness process ends with it.
		if pid > 0 && hs.pid > 0 && (pid != hs.pid || !pidStarted.Equal(hs.pidStarted)) {
			hs.background, hs.origin = SessionBackground{}, ""
			hs.afterStop, hs.queuedAfterStop = false, false
		}
		hs.turned = false
		hs.process = sessionProcess(pid, pidStarted)
	}
	if turn {
		hs.turned = true
		hs.background.BeforeTurn = hs.background.Known
		hs.origin = origin
		hs.afterStop, hs.queuedAfterStop = false, false
	}
	if stopped != nil {
		// A second stop with no prompt between ends a turn that no prompt
		// hook reported.
		if hs.afterStop && !hs.queuedAfterStop {
			hs.origin = ""
		}
		hs.afterStop, hs.queuedAfterStop = true, false
	}
	if e.ShortType() == TypeSessionEnded {
		hs.background = SessionBackground{}
	}
	// No hook reports an interrupted turn, so that stop says nothing new.
	if stopped != nil && stopped.Reason != StopInterrupted {
		hs.background = SessionBackground{}
		if stopped.Background != nil {
			hs.background = SessionBackground{Known: true, Work: slices.Clone(*stopped.Background)}
		}
	}
	if pid > 0 {
		hs.pid, hs.pidStarted = pid, pidStarted
	}
	hs.state, hs.stateSince, hs.message, hs.waits = state, e.Time, message, waits
	hs.inTurn = turn || e.ShortType() == TypeSessionWaiting
}

// sessions returns a copy of each session of f, in the order each first
// appears. A caller may change the copies.
func (f *hookFold) sessions() []*hookSession {
	out := make([]*hookSession, 0, len(f.order))
	for _, k := range f.order {
		hs := *f.byKey[k]
		out = append(out, &hs)
	}
	return out
}

// lastWithProcess returns a copy of the last session of agent that recorded a
// harness process, nil if there is none.
func (f *hookFold) lastWithProcess(agent string) *hookSession {
	var last *hookSession
	for _, k := range f.order {
		if hs := f.byKey[k]; hs.agent == agent && hs.pid > 0 {
			last = hs
		}
	}
	if last == nil {
		return nil
	}
	c := *last
	return &c
}

// session returns a copy of the session id of agent, nil when f has none.
func (f *hookFold) session(agent, id string) *hookSession {
	hs, ok := f.byKey[hookKey{agent, id}]
	if !ok {
		return nil
	}
	c := *hs
	return &c
}

// hookSessions folds a task's session.started/turn-started/stopped/ended/waiting events
// into one [hookSession] per agent and session ID, in the order each session
// first appears. [State] keeps the same fold for each task and for the
// project: a caller that needs only the hook state reads it there. A caller
// that also needs the spawn records, or events that the log does not hold
// yet, folds the events with this function.
func hookSessions(events []eventlog.Event) []*hookSession {
	var f hookFold
	for _, e := range events {
		f.apply(e)
	}
	return f.sessions()
}

// spawnRecord is one session.spawned event, with the session.closed event
// that later named the same Backend and Ref, if any: the spawn-side half of
// a [SessionView], before it is matched with a hook session. It mirrors
// [State.apply]'s own fold of the same two event types into [Task.Sessions],
// but keeps the time of each event, which [Session] does not.
type spawnRecord struct {
	Session
	seq       int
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
	var f eventFacts
	for _, e := range events {
		f.applySpawn(e)
	}
	return f.spawnRecords()
}

// sessionViews returns one [SessionView] per session on t, folding
// [hookSessions] (the session.* hook events) and [spawnRecords] (acs spawn's
// own session.spawned/session.closed events) into a single list: no second
// list of sessions. It reads the facts that the fold kept of t, not its raw
// events.
func sessionViews(t *Task) []SessionView {
	return sessionViewsFrom(t.hooks.sessions(), t.facts.spawnRecords())
}

// ProjectSessionViews returns the latest [SessionView] for each
// project-scope agent type that events ever recorded a session.spawned
// event for with no task ([projectEvents]): [Project.Start]'s own history,
// folded the same way [sessionViews] folds one task's. Unlike a task, which
// keeps every session it ever had, only the most recently spawned session
// per agent survives here — a second start replaces the fold's record of
// the first, since a project-scope agent runs at most one session at a
// time (D29). The result is sorted by agent name; [Project.ProjectSessions]
// reorders it with the coordinator first. It drops the events of tasks, so a
// caller can pass every event of the log or only those of the project.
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

// matchHooksToSpawns pairs each of hooks with the spawn record of the same
// agent it belongs to, or nil when none does: the latest spawn whose own
// event time is no later than the hook session's first
// ([hookSession.firstSeen]) — a spawn always causally precedes the session
// it starts, so the two can share an instant under a fixture's own fixed
// clock, but never invert — and not already claimed by a hook session that
// started later. It resolves that by working backward from the most
// recently started hook session, each one claiming the latest
// still-unclaimed eligible spawn, so a spawn a later hook session has
// already claimed is never reused by an earlier one. A spawn record no hook
// claims stands on its own ([sessionViewsOf]'s own "spawned" entry); a hook
// session no spawn precedes gets nil, its own entry with no backend. The
// result is in hooks's own order.
func matchHooksToSpawns(hooks []*hookSession, spawns []*spawnRecord) []*spawnRecord {
	byRecency := make([]int, len(hooks))
	for i := range byRecency {
		byRecency[i] = i
	}
	sort.SliceStable(byRecency, func(a, b int) bool {
		return hooks[byRecency[a]].firstSeen.After(hooks[byRecency[b]].firstSeen)
	})
	matched := make([]*spawnRecord, len(hooks))
	claimed := make(map[*spawnRecord]bool, len(spawns))
	for _, i := range byRecency {
		when := hooks[i].firstSeen
		var best *spawnRecord
		for _, sp := range spawns {
			if claimed[sp] || sp.spawnedAt.After(when) {
				continue
			}
			if best == nil || sp.spawnedAt.After(best.spawnedAt) {
				best = sp
			}
		}
		if best != nil {
			claimed[best] = true
			matched[i] = best
		}
	}
	return matched
}

// pairResumes gives each spawn record of a resume that no hook session
// claimed by time to the hook session that the record names, however long
// before the record that one was first seen. The named hook session must have
// an event at or after the record: until then, the record stands on its own.
// matched is the result of [matchHooksToSpawns] for hooks, and pairResumes
// changes it: a hook session keeps the latest of its records. It returns every
// record that a hook session holds or held, none of which stands on its own.
func pairResumes(hooks []*hookSession, spawns, matched []*spawnRecord) map[*spawnRecord]bool {
	claimed := make(map[*spawnRecord]bool, len(spawns))
	for _, sp := range matched {
		if sp != nil {
			claimed[sp] = true
		}
	}
	byID := make(map[string]int, len(hooks))
	for i, hs := range hooks {
		byID[hs.id] = i
	}
	for _, sp := range spawns {
		i, ok := byID[sp.ResumedFrom]
		if !ok || sp.ResumedFrom == "" || claimed[sp] || hooks[i].stateSince.Before(sp.spawnedAt) {
			continue
		}
		claimed[sp] = true
		if matched[i] == nil || matched[i].seq < sp.seq {
			matched[i] = sp
		}
	}
	return claimed
}

// applySpawn copies sp's own fields onto v, the same way for a hook session
// it pairs with and for a spawn record that stands on its own: Name,
// Backend and Ref, and the prompt reference for [Project.fillPromptStates].
// A closed spawn record always overrides State, StateSince and Message with
// its own close result, since a closed backend session is final regardless
// of what the hook events last showed, or whether the spawn has a hook
// session at all.
func applySpawn(v *SessionView, sp *spawnRecord, agent string) {
	v.Name, v.Backend, v.Ref, v.spawnSeq = sp.Name, sp.Backend, sp.Ref, sp.seq
	if hash, ok := sp.ReferenceHash(); ok {
		v.promptAgent, v.PromptHash, v.promptAcked = agent, hash, sp.AckedHash != ""
		since := sp.ReferenceSince(sp.spawnedAt)
		v.PromptSince = &since
	}
	if sp.Closed {
		v.State, v.StateSince, v.Message, v.Waits = "closed", sp.closedAt, sp.Result, ""
		v.Background = SessionBackground{}
	}
}

// sessionViewsOf is [sessionViews]'s own worker, over a raw event slice
// rather than a [Task], so [ProjectSessionViews] can share it for a
// project-scope agent's own events ([projectEvents]), with no task to hold
// them. The two sources share no session identifier, so they are matched by
// agent type and by time ([matchHooksToSpawns]), and a resume record that no
// hook session claims by time goes to the hook session whose ID it names
// ([pairResumes]). A hook session pairs with
// the latest spawn record of its own agent from before it, on the reasoning
// that a spawn always precedes the session it starts, not with whichever
// spawn record happens to share its position in the two sequences — the
// workflow can spawn a task-scope agent's session at most once at a time,
// but a project-scope one restarts and resumes across a log with no such
// guarantee (a hand resume records a hook session with no spawn of its own
// at all). A surplus on either side (a spawn record no hook session claims,
// or a hook session with no spawn) becomes its own entry. It is
// pure derivation from events that already exist: no new state.
func sessionViewsOf(events []eventlog.Event) []SessionView {
	return sessionViewsFrom(hookSessions(events), spawnRecords(events))
}

// sessionViewsFrom is [sessionViewsOf] over the hook sessions and the spawn
// records that the events gave, which the fold of a task keeps.
func sessionViewsFrom(hooks []*hookSession, spawns []*spawnRecord) []SessionView {
	hooksByAgent := map[string][]*hookSession{}
	for _, hs := range hooks {
		hooksByAgent[hs.agent] = append(hooksByAgent[hs.agent], hs)
	}
	spawnsByAgent := map[string][]*spawnRecord{}
	for _, sp := range spawns {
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
		matched := matchHooksToSpawns(hooks, spawns)
		claimed := pairResumes(hooks, spawns, matched)
		for i, hs := range hooks {
			v := SessionView{Agent: agent, SessionID: hs.id, Started: hs.started, Process: hs.process}
			v.State, v.StateSince, v.Message, v.Waits = hs.state, hs.stateSince, hs.message, hs.waits
			v.Background = hs.background
			v.TurnOrigin = cmp.Or(hs.origin, harness.OriginUnknown)
			v.unprompted = hs.afterStop && !hs.queuedAfterStop
			if v.unprompted && v.State == "waiting" {
				v.TurnOrigin = harness.OriginUnknown
			}
			// An empty list reads the same as a nil one in every output.
			if len(v.Background.Work) == 0 {
				v.Background.Work = nil
			}
			order := hs.firstSeen
			if sp := matched[i]; sp != nil {
				applySpawn(&v, sp, agent)
				// A resumed session sorts at the time of its latest resume, so
				// that [ProjectSessionViews] keeps it over a session that
				// started before that resume.
				if sp.spawnedAt.Before(order) || sp.ResumedFrom == hs.id {
					order = sp.spawnedAt
				}
			}
			all = append(all, ordered{v, order})
		}
		for _, sp := range spawns {
			if claimed[sp] {
				continue
			}
			v := SessionView{Agent: agent, State: "spawned", StateSince: sp.spawnedAt, TurnOrigin: harness.OriginUnknown}
			applySpawn(&v, sp, agent)
			all = append(all, ordered{v, sp.spawnedAt})
		}
	}
	sort.SliceStable(all, func(i, j int) bool { return all[i].order.Before(all[j].order) })
	out := make([]SessionView, len(all))
	for i, o := range all {
		out[i] = o.view
	}
	return out
}

// A WaitView is one open item that keeps a task in its status.
type WaitView struct {
	Item int    `json:"item" yaml:"item"`
	Type string `json:"type" yaml:"type"`
	// Mark is [profile.ItemShow.Mark] of the type.
	Mark string `json:"mark,omitempty" yaml:"mark,omitempty"`
}

// Words is the mark of the item, or "waits" when its type has none.
func (w WaitView) Words() string { return cmp.Or(w.Mark, "waits") }

// String says that the task waits, and for which item.
func (w WaitView) String() string { return fmt.Sprintf("%s (%s #%d)", w.Words(), w.Type, w.Item) }

// WaitViews returns the open items that keep t in its status.
func (p *Project) WaitViews(t *Task) []WaitView {
	var out []WaitView
	for _, i := range p.HeldBy(t) {
		w := WaitView{Item: i.Seq, Type: i.Type}
		if typ := p.Profile.Items[i.Type]; typ != nil {
			w.Mark = typ.Show.Mark
		}
		out = append(out, w)
	}
	return out
}
