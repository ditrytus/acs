package dashboard

import (
	"cmp"
	"encoding/json"
	"html"
	"maps"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/ditrytus/acs/internal/board"
	"github.com/ditrytus/acs/internal/harness"
	"github.com/ditrytus/acs/internal/profile"
	"github.com/ditrytus/acs/internal/version"
)

// An agentView is one agent type of `GET /api/project`.
type agentView struct {
	Name  string `json:"name"`
	Scope string `json:"scope"`
	Limit *int   `json:"limit,omitempty"`
	Count int    `json:"count"`
}

// A taskTypeView is one entry of `GET /api/project`'s task_types: one task
// type and the workflow it creates a task into.
type taskTypeView struct {
	Type     string `json:"type"`
	Workflow string `json:"workflow"`
}

// A projectSessionView is one entry of `GET /api/project`'s sessions: a
// project-scope agent type's own recorded session. It carries
// what the header needs to show the role and to jump to its window. Its
// fields about what the session does are those of [board.SessionView], with
// the same names; unlike a task's session, it has no session ID, no hook
// message and no prompt staleness.
type projectSessionView struct {
	Agent      string     `json:"agent"`
	Name       string     `json:"name,omitempty"`
	Backend    string     `json:"backend,omitempty"`
	Ref        string     `json:"ref,omitempty"`
	Started    *time.Time `json:"started,omitempty"`
	State      string     `json:"state"`
	StateSince time.Time  `json:"state_since"`
	// Waits is [board.SessionView.Waits].
	Waits string `json:"waits,omitempty"`
	// TurnOrigin is [board.SessionView.TurnOrigin].
	TurnOrigin harness.TurnOrigin `json:"turn_origin"`
	// Background is [board.SessionView.Background].
	Background board.SessionBackground `json:"background"`
	// LastActivity, LastTool, InTool and InToolSince are the session's
	// heartbeat, as in [board.SessionView].
	LastActivity time.Time `json:"last_activity,omitzero"`
	LastTool     string    `json:"last_tool,omitempty"`
	InTool       string    `json:"in_tool,omitempty"`
	InToolSince  time.Time `json:"in_tool_since,omitzero"`
	// Subagent is [board.SessionView.Subagent].
	Subagent *board.SubagentView `json:"subagent,omitempty"`
	// ProcessGone and ProcessGoneSince are as in [board.SessionView].
	ProcessGone      bool      `json:"process_gone,omitempty"`
	ProcessGoneSince time.Time `json:"process_gone_since,omitzero"`
	CanFocus         bool      `json:"can_focus,omitempty"`
}

// newProjectSessionView narrows v, [board.Project.ProjectSessions]'s own
// full [board.SessionView], to [projectSessionView]'s smaller shape.
func newProjectSessionView(v board.SessionView) projectSessionView {
	return projectSessionView{
		Agent: v.Agent, Name: v.Name, Backend: v.Backend, Ref: v.Ref,
		Started: v.Started, State: v.State, StateSince: v.StateSince, Waits: v.Waits, Background: v.Background,
		TurnOrigin:   v.TurnOrigin,
		LastActivity: v.LastActivity, LastTool: v.LastTool, InTool: v.InTool, InToolSince: v.InToolSince, Subagent: v.Subagent,
		ProcessGone: v.ProcessGone, ProcessGoneSince: v.ProcessGoneSince, CanFocus: v.CanFocus,
	}
}

// A projectView is the response of `GET /api/project`. Started is this
// [Server]'s own start time — a later one, once [Server.WatchExecutable]
// restarts the process. RestartWaits names the writes from the page that a
// restart on a new binary waits for, and is empty while no restart waits.
// Version is the running binary's own [version.Version];
// AdoptedVersion is the project's own [board.State.AdoptedVersion], "" for
// a project with no adoption record at all. Relay says whether the relay runs.
// Emoji is the project's own
// [board.Config.Emoji], "" when it declares none.
type projectView struct {
	Name         string         `json:"name"`
	Emoji        string         `json:"emoji,omitempty"`
	Prefix       string         `json:"prefix"`
	Root         string         `json:"root"`
	Started      time.Time      `json:"started"`
	ProfileChain []string       `json:"profile_chain,omitempty"`
	Agents       []agentView    `json:"agents,omitempty"`
	TaskTypes    []taskTypeView `json:"task_types,omitempty"`
	// CardTypes are the types of items that "Needs you" shows as cards.
	CardTypes      []string             `json:"card_types,omitempty"`
	Limits         []board.LimitCount   `json:"limits,omitempty"`
	Sessions       []projectSessionView `json:"sessions,omitempty"`
	Version        string               `json:"version"`
	AdoptedVersion string               `json:"adopted_version"`
	RestartWaits   []string             `json:"restart_waits,omitempty"`
	// SavedStateOff is the line of "Needs you" about a saved state that is
	// switched off, empty while it is not.
	SavedStateOff string    `json:"saved_state_off,omitempty"`
	Relay         relayView `json:"relay"`
}

// projectView builds the response of `GET /api/project` from the current
// state st: the project's own fields, its profile's extends chain (root
// first — every profile has at least the built-in root and its own path,
// see [profile.Profile.Chain]), each agent type with its scope, its
// limit and how many tasks count against it now
// ([board.Project.AgentCounts]), how full each named limit is
// ([board.Project.LimitCounts]), its project-scope sessions
// ([board.Project.ProjectSessions]), this [Server]'s own start time, and the
// running binary's own version beside the version this project adopted
// ([board.State.AdoptedVersion]).
func (s *Server) projectView(st *board.State) (projectView, error) {
	p := s.hub.project()
	adopted := st.AdoptedVersion()
	v := projectView{
		Name: p.Config.Name, Emoji: p.Config.Emoji, Prefix: p.Config.Prefix, Root: p.Root, Started: s.started,
		Version: version.Version, AdoptedVersion: adopted, RestartWaits: s.writes.waitsFor(),
		SavedStateOff: p.SavedStateOffLine(),
	}
	// A record that cannot be read is logged by [hub.relayChanged].
	v.Relay, _ = relayOf(p)
	if chain := p.Profile.Chain(); len(chain) > 1 {
		v.ProfileChain = chain
	}
	v.Limits, _ = p.LimitCounts(st)
	counts := p.AgentCounts(st)
	names := make([]string, 0, len(p.Profile.Agents))
	for name := range p.Profile.Agents {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		a := p.Profile.Agents[name]
		scope := a.Scope
		if scope == "" {
			scope = profile.ScopeTask
		}
		v.Agents = append(v.Agents, agentView{Name: name, Scope: scope, Limit: a.Limit, Count: counts[name]})
	}
	for _, typ := range p.Profile.TaskTypeNames() {
		v.TaskTypes = append(v.TaskTypes, taskTypeView{Type: typ, Workflow: p.Profile.TaskTypes[typ]})
	}
	for _, typ := range slices.Sorted(maps.Keys(p.Profile.Items)) {
		// The page draws the items of the question type as its questions.
		if question, _ := p.Profile.QuestionType(); p.Profile.Items[typ].MayCard() && typ != question {
			v.CardTypes = append(v.CardTypes, typ)
		}
	}
	sessions, err := p.ProjectSessions(st)
	if err != nil {
		return projectView{}, err
	}
	s.hub.markGone(sessions)
	for _, sess := range sessions {
		v.Sessions = append(v.Sessions, newProjectSessionView(sess))
	}
	return v, nil
}

// A statusView is one status of a [workflowView].
type statusView struct {
	Name      string `json:"name"`
	Category  string `json:"category"`
	Owner     string `json:"owner,omitempty"`
	OwnerKind string `json:"owner_kind"`
	Interrupt string `json:"interrupt,omitempty"`
	Initial   bool   `json:"initial,omitempty"`
	Final     bool   `json:"final,omitempty"`
	Needs     string `json:"needs,omitempty"`
}

// A transitionView is one transition of a [workflowView]: the profile's own
// declaration, not a task's live options (compare [board.TransitionView],
// which the task endpoints use).
type transitionView struct {
	Name       string   `json:"name,omitempty"`
	From       string   `json:"from"`
	To         string   `json:"to"`
	Restrict   []string `json:"restrict,omitempty"`
	Trigger    string   `json:"trigger,omitempty"`
	Order      *int     `json:"order,omitempty"`
	Validators []string `json:"validators,omitempty"`
	Actions    []string `json:"actions,omitempty"`

	// NoteMandatory is true for a transition the page does not send until
	// the human types a note: see [noteMandatoryTransitions]. A task
	// endpoint's own [board.TransitionView] carries no such field; the page
	// looks this one up by workflow and transition name.
	NoteMandatory bool `json:"note_mandatory,omitempty"`
}

// A workflowCountsView is one workflow's own live counts of
// `GET /api/workflows` (ACS-112): Active, its own tasks whose current
// status category is active; NeedsYou, its own "Needs you" items — see
// [board.WorkflowCounts]. The page renders these numbers and computes
// nothing; a label filter never changes them, since they are the
// workflow's own, not the view's.
type workflowCountsView struct {
	Active   int `json:"active"`
	NeedsYou int `json:"needs_you"`
}

// A workflowView is one workflow of `GET /api/workflows`.
type workflowView struct {
	Name        string           `json:"name"`
	Initial     string           `json:"initial"`
	Statuses    []statusView     `json:"statuses"`
	Transitions []transitionView `json:"transitions"`

	// Layers is a layered graph of the path (todo, active
	// and done statuses): left to right, each layer top to bottom in the
	// profile's own declared order. Shelf is the frozen, non-interrupt
	// statuses that sit below the path instead. See [layoutWorkflow].
	Layers [][]string `json:"layers"`
	Shelf  []string   `json:"shelf,omitempty"`

	// Counts is this workflow's own live counts.
	Counts workflowCountsView `json:"counts"`
}

// workflowsView builds the response of `GET /api/workflows`: every workflow
// of the merged profile, sorted by name, with its statuses in the profile's
// own declared order, its transitions in the profile's own order, and its
// live counts from state st ([board.Project.WorkflowCounts]).
func workflowsView(p *board.Project, st *board.State) ([]workflowView, error) {
	names := make([]string, 0, len(p.Profile.Workflows))
	for name := range p.Profile.Workflows {
		names = append(names, name)
	}
	sort.Strings(names)

	counts, err := p.WorkflowCounts(st)
	if err != nil {
		return nil, err
	}
	out := make([]workflowView, 0, len(names))
	for _, name := range names {
		w := p.Profile.Workflows[name]
		wv := workflowView{Name: name, Initial: w.Initial}
		wv.Counts = workflowCountsView{Active: counts[name].Active, NeedsYou: counts[name].NeedsYou}
		for _, sname := range w.Order {
			st := w.Statuses[sname]
			wv.Statuses = append(wv.Statuses, statusView{
				Name:      sname,
				Category:  st.Category,
				Owner:     st.Owner,
				OwnerKind: ownerKind(p.Profile, st.Owner),
				Interrupt: st.Interrupt,
				Initial:   sname == w.Initial,
				Final:     st.Final,
				Needs:     st.Needs,
			})
		}
		mandatory := noteMandatoryTransitions(w)
		for _, tr := range w.AllTransitions() {
			wv.Transitions = append(wv.Transitions, transitionView{
				Name:          tr.Name,
				From:          tr.From,
				To:            tr.To,
				Restrict:      []string(tr.Restrict),
				Trigger:       tr.On,
				Order:         tr.Order,
				Validators:    validatorWords(tr.Validate),
				Actions:       tr.Actions,
				NoteMandatory: mandatory[tr.Name],
			})
		}
		wv.Layers, wv.Shelf = layoutWorkflow(w)
		out = append(out, wv)
	}
	return out, nil
}

// ownerKind classifies a status's owner, for [statusView.OwnerKind]: "none"
// for a status with no owner, "human", "project-role" for an agent type
// that serves the whole project ([profile.ScopeProject]), or "agent" for a
// task-scope agent type.
func ownerKind(p *profile.Profile, owner string) string {
	switch owner {
	case "":
		return "none"
	case profile.ActorHuman:
		return "human"
	default:
		if a, ok := p.Agents[owner]; ok && a.Scope == profile.ScopeProject {
			return "project-role"
		}
		return "agent"
	}
}

// validatorWords renders each of vs as one short word, for
// [transitionView.Validators]: "blockers: done", "approval: human", "check:
// make check".
func validatorWords(vs []profile.Validator) []string {
	out := make([]string, 0, len(vs))
	for _, v := range vs {
		switch v.Kind() {
		case "approval":
			out = append(out, "approval: "+v.Approval)
		case "blockers":
			out = append(out, "blockers: "+v.Blockers)
		case "check":
			out = append(out, "check: "+v.Check)
		case "repo-check":
			out = append(out, "repo-check: "+v.RepoCheck)
		case "stacked_on":
			out = append(out, "stacked_on: "+v.StackedOn)
		case "after":
			out = append(out, "after: "+v.After)
		}
	}
	return out
}

// A taskListItem is one entry of `GET /api/tasks`: a [board.TaskView] with
// no actor, its body and its history cut (the same shape `acs list` gives
// without `--full`), plus the facts that view leaves out because they only
// make sense across the whole board: whether the task waits in an
// interrupt, how many open items of each type it has, and its open question with
// the id of that question's item.
type taskListItem struct {
	board.TaskView
	ReturnTo         string            `json:"return_to,omitempty"`
	OpenItems        []board.ItemCount `json:"open_items,omitempty"`
	OpenQuestion     string            `json:"open_question,omitempty"`
	QuestionSequence int               `json:"question_sequence,omitempty"`

	// Column is the status under which the task stands in the Layers or the
	// Shelf of its workflow: Status, or ReturnTo for a task that waits in an
	// interrupt, because neither list names an interrupt status.
	Column string `json:"column"`

	// FailedMove is [newFailedMoveView] of the task.
	FailedMove *failedMoveView `json:"failed_move,omitempty"`

	// OpenableLinks is [openableLinks] of the task's links.
	OpenableLinks []string `json:"openable_links,omitempty"`

	// OpenableWorkdir is [Server.openableWorkdir] of the task.
	OpenableWorkdir []string `json:"openable_workdir,omitempty"`

	// Moves is [openMoves] of the task.
	Moves []moveView `json:"moves,omitempty"`

	// ShortcutsListed says that the task's status lists its shortcuts, an
	// empty list included.
	ShortcutsListed bool `json:"shortcuts_listed,omitempty"`
}

// A failedMoveView is the triggered move of a task whose action failed, in the
// list answer: see [board.Task.FailedMove].
type failedMoveView struct {
	On     string `json:"on"`
	To     string `json:"to"`
	Action string `json:"action"`
	Output string `json:"output"`
}

// newFailedMoveView returns the failed move of t, or nil when it has none.
func newFailedMoveView(t *board.Task) *failedMoveView {
	f := t.FailedMove()
	if f == nil {
		return nil
	}
	return &failedMoveView{On: f.On, To: f.To, Action: f.Action, Output: f.Output}
}

// listsShortcuts reports whether status of w has a list of shortcuts.
func listsShortcuts(w *profile.Workflow, status string) bool {
	return w != nil && w.Statuses[status].Shortcuts != nil
}

// A moveView is one move of a task for the human, in the list answer.
type moveView struct {
	Name string `json:"name"`
	To   string `json:"to"`
	// NoteMandatory is [transitionView.NoteMandatory].
	NoteMandatory bool `json:"note_mandatory,omitempty"`
	// Shortcut is the place of the move among the shortcuts of a row, from 1,
	// or 0 for a move that a row does not offer.
	Shortcut int `json:"shortcut,omitempty"`
}

// defaultShortcuts is how many moves a row offers for a status that lists no
// shortcuts.
const defaultShortcuts = 2

// humanMoves returns the transitions of w out of status whose restrict names
// the human, in the profile's order. A move can still be refused: the answer
// does not run the validators.
func humanMoves(w *profile.Workflow, status string) []moveView {
	if w == nil {
		return nil
	}
	mandatory := noteMandatoryTransitions(w)
	var moves []moveView
	for _, tr := range w.From(status) {
		if tr.On != "" || !slices.Contains(tr.Restrict, profile.ActorHuman) {
			continue
		}
		moves = append(moves, moveView{Name: tr.Name, To: tr.To, NoteMandatory: mandatory[tr.Name]})
	}
	numberShortcuts(moves, w.Statuses[status].Shortcuts)
	return moves
}

// openMoves is [humanMoves] of the status of t without the moves that an open
// item holds. Each move keeps the number of its shortcut.
func openMoves(p *board.Project, t *board.Task) []moveView {
	w := p.Profile.Workflows[t.Workflow]
	return slices.DeleteFunc(humanMoves(w, t.Status), func(m moveView) bool {
		return p.Held(t, w.Transitions.ByName[m.Name])
	})
}

// numberShortcuts sets [moveView.Shortcut] on the moves that listed names, in
// its order. A nil listed numbers the first [defaultShortcuts] moves.
func numberShortcuts(moves []moveView, listed []string) {
	if listed == nil {
		for _, m := range moves[:min(len(moves), defaultShortcuts)] {
			listed = append(listed, m.Name)
		}
	}
	place := 0
	for _, name := range listed {
		i := slices.IndexFunc(moves, func(m moveView) bool { return m.Name == name })
		if i >= 0 && moves[i].Shortcut == 0 {
			place++
			moves[i].Shortcut = place
		}
	}
}

// A taskChanges is the response of `GET /api/tasks?since=N`. Full says that
// Tasks is the whole list, which replaces what the client has. Else Tasks
// holds the entries that changed since N, and Gone the IDs of the changed
// tasks that the query's filters leave out.
type taskChanges struct {
	Full  bool           `json:"full"`
	Tasks []taskListItem `json:"tasks"`
	Gone  []string       `json:"gone"`
}

// A taskDetailView is the response of `GET /api/tasks/{id}` and of every
// write endpoint that returns a task: a [board.TaskView] plus its body
// rendered as safe HTML for the detail, split at its own leading "For the
// human" section, if it has one (see [humanHeaderAndRest], [renderMarkdown]),
// and every other free-text field the detail shows, each beside
// its own rendered "_html" twin: the last note and each history
// entry's own summary. History shadows [board.TaskView.History] with its
// own rendered copy, [historyEntryView]. The page never renders Markdown,
// or looks for a link in plain text, itself.
type taskDetailView struct {
	board.TaskView
	// QuestionSequence is the id of the item of the open question.
	QuestionSequence int `json:"question_sequence,omitempty"`
	// OpenableLinks is [openableLinks] of the task's links.
	OpenableLinks []string `json:"openable_links,omitempty"`
	// OpenableWorkdir is [Server.openableWorkdir] of the task.
	OpenableWorkdir []string           `json:"openable_workdir,omitempty"`
	BodyHumanHTML   string             `json:"body_human_html,omitempty"`
	BodyHTML        string             `json:"body_html,omitempty"`
	LastNoteHTML    string             `json:"last_note_html,omitempty"`
	History         []historyEntryView `json:"history,omitempty"`
	Notes           []taskNoteView     `json:"notes,omitempty"`

	ClosedItems []closedItemView `json:"closed_items,omitempty"`
}

// A closedItemView is one item of the task that was closed with a note, such as
// a withdrawn assumption, for the detail.
type closedItemView struct {
	Sequence   int    `json:"sequence"`
	Type       string `json:"type"`
	Actor      string `json:"actor"`
	TextHTML   string `json:"text_html"`
	State      string `json:"state"`
	ClosedBy   string `json:"closed_by"`
	ReasonHTML string `json:"reason_html"`
}

// A historyEntryView is one [board.HistoryEntry], with its own summary
// rendered as safe HTML beside its plain text. LineHTML is
// [board.HistoryEntry.Line], rendered the same way.
type historyEntryView struct {
	board.HistoryEntry
	SummaryHTML string `json:"summary_html,omitempty"`
	BlockHTML   string `json:"block_html,omitempty"`
	LineHTML    string `json:"line_html,omitempty"`
}

// newTaskDetailView wraps v as the response body of a task endpoint, its
// own free-text fields rendered through l (see [linkify], [renderMarkdown]).
func newTaskDetailView(p *board.Project, v board.TaskView, t *board.Task, l linker) (taskDetailView, error) {
	header, rest := humanHeaderAndRest(v.Body)
	_, question := openQuestion(p, t)
	notes, err := taskNoteViews(p, t, l)
	if err != nil {
		return taskDetailView{}, err
	}
	d := taskDetailView{
		TaskView:         v,
		QuestionSequence: question,
		OpenableLinks:    openableLinks(t.Links),
		BodyHTML:         renderMarkdown(rest, l),
		LastNoteHTML:     renderMarkdown(v.LastNote, l),
		History:          historyEntryViews(v.History, l),
		Notes:            notes,
	}
	if header != "" {
		d.BodyHumanHTML = renderMarkdown(header, l)
	}
	questionType, _ := p.Profile.QuestionType()
	for _, i := range t.Items {
		if i.Note != "" && i.Type != questionType {
			d.ClosedItems = append(d.ClosedItems, closedItemView{
				Sequence:   i.Seq,
				Type:       i.Type,
				Actor:      i.Actor,
				TextHTML:   renderMarkdown(i.Text(), l),
				State:      p.ItemState(i),
				ClosedBy:   i.ClosedBy,
				ReasonHTML: renderMarkdown(i.Note, l),
			})
		}
	}
	return d, nil
}

// historyEntryViews renders each of entries' own summary through l.
func historyEntryViews(entries []board.HistoryEntry, l linker) []historyEntryView {
	out := make([]historyEntryView, 0, len(entries))
	for _, e := range entries {
		lead, blockHTML := summaryHTML(e.Summary, e.Block, l)
		out = append(out, historyEntryView{HistoryEntry: e, SummaryHTML: lead, BlockHTML: blockHTML, LineHTML: summaryLine(e.Line, l)})
	}
	return out
}

// summaryHTML renders an event's one-line summary and the block of free text
// that goes under it. A block that is one plain line stays in the line,
// exactly as [summaryLine] renders the whole summary; a block of more than one
// line, or with any markup, leaves the line — which then ends at the words
// before it — and renders as a block through [renderMarkdown]. The history of
// a task and the events both use this one rule.
func summaryHTML(summary, block string, l linker) (lineHTML, blockHTML string) {
	if block == "" {
		return summaryLine(summary, l), ""
	}
	blockHTML = renderMarkdown(block, l)
	// The two renderers escape quotes in different forms.
	if html.UnescapeString(blockHTML) == html.UnescapeString("<p>"+linkify(strings.TrimSpace(block), l)+"</p>\n") {
		return summaryLine(summary, l), ""
	}
	return summaryLine(board.Lead(summary, block), l), blockHTML
}

// summaryBold matches a task link between "**", the one bold markup the engine
// writes in a summary. It cannot match inside a tag, since [linkify] escapes
// every "<" of its source.
var summaryBold = regexp.MustCompile(`\*\*(<a href="#task=[^"]*" class="task-link">[^<]*</a>)\*\*`)

// summaryLine renders one line of a summary: [linkify], then a task ID's bold.
// Any other "**" is free text, such as a command or a glob, and stays as
// written, so [renderInline] does not fit here.
func summaryLine(summary string, l linker) string {
	return summaryBold.ReplaceAllString(linkify(summary, l), "<strong>$1</strong>")
}

// taskColumn returns the status name a taskListItem belongs under: status,
// unless returnTo names one, for a task that waits in an interrupt.
func taskColumn(status, returnTo string) string {
	if returnTo != "" {
		return returnTo
	}
	return status
}

// openQuestion returns the text and the id of the first open question of t,
// empty and 0 with none.
func openQuestion(p *board.Project, t *board.Task) (string, int) {
	if open := p.Questions(t); len(open) > 0 {
		return open[0].Text(), open[0].Seq
	}
	return "", 0
}

// An eventView is one event of `GET /api/events` and one frame of `GET
// /api/stream`.
type eventView struct {
	Sequence int       `json:"sequence"`
	Time     time.Time `json:"time"`
	Task     string    `json:"task,omitempty"`
	Actor    string    `json:"actor,omitempty"`
	Type     string    `json:"type"`
	Summary  string    `json:"summary"`

	// SummaryHTML is Summary rendered as safe HTML.
	SummaryHTML string `json:"summary_html,omitempty"`

	// BlockHTML is the event's free text rendered as a block, for the event
	// that carries more than one line or any markup (see [summaryHTML]).
	BlockHTML string `json:"block_html,omitempty"`

	// Output is a check.ran event's own command output, or a failed
	// action.ran event's own error tail, which Summary never carries in full.
	// See [eventOutput].
	Output string `json:"output,omitempty"`

	// Notify, NotifyTitle and NotifyText are [eventNotify]'s own decision:
	// whether the human is to be told of this event, and in what words.
	Notify      bool   `json:"notify,omitempty"`
	NotifyTitle string `json:"notify_title,omitempty"`
	NotifyText  string `json:"notify_text,omitempty"`
}

// eventViews returns one [eventView] for each event of st.Events from index
// from onward, in log order. Reading through the index, rather than taking
// a slice of events as a parameter, keeps this package from ever having to
// name the log's own event type.
func eventViews(p *board.Project, st *board.State, from int) ([]eventView, error) {
	events, err := st.Events()
	if err != nil {
		return nil, err
	}
	if from >= len(events) {
		return nil, nil
	}
	l := newLinker(p, st)
	out := make([]eventView, 0, len(events)-from)
	for _, e := range events[from:] {
		summary := board.Describe(e)
		lead, blockHTML := summaryHTML(summary, board.EventBlock(e), l)
		v := eventView{
			Sequence:    e.Seq(),
			Time:        e.Time,
			Task:        e.Subject,
			Actor:       e.Actor,
			Type:        e.ShortType(),
			Summary:     summary,
			SummaryHTML: lead,
			BlockHTML:   blockHTML,
			Output:      eventOutput(e.ShortType(), e.DecodeData),
		}
		v.Notify, v.NotifyTitle, v.NotifyText = eventNotify(p, st, e.ShortType(), e.Subject, e.Actor, e.DecodeData)
		out = append(out, v)
	}
	return out, nil
}

// eventOutput returns a check.ran event's own command output, or a failed
// action.ran event's own error tail — both already cut to a tail by the
// engine ([board.CheckRan.Output], [board.ActionRan.Error]) — "" for every
// other event type, or one decode fails to read. decode is the event's own
// [eventlog.Event.DecodeData], passed as a plain function value so this
// package never has to name that type (see [TestPackageDoesNotImportEventlog]).
func eventOutput(typ string, decode func(any) error) string {
	switch typ {
	case board.TypeCheckRan:
		var d board.CheckRan
		if decode(&d) == nil {
			return d.Output
		}
	case board.TypeActionRan:
		var d board.ActionRan
		if decode(&d) == nil {
			return d.Error
		}
	}
	return ""
}

// eventNotify decides whether the human is to be told of one event, and in
// what words. typ, subject and
// actor are the event's own fields; decode reads its own data, the same
// way [eventOutput] does. p and st resolve the profile fact a decision
// needs: the status a task.moved event's own new status is, and whether an
// agent type marked watch: true.
//
// It notifies on these events, and on nothing else:
//
//   - task.moved, when its own new status is one a human owns: the title
//     is the task, the text is that status's own needs line.
//   - task.asked, when it opens a new decision interrupt: the title is the
//     task, the text is the question.
//   - item.opened, of the type that acs ask opens: the title is the task, the
//     text is the question.
//   - session.waiting: the title is the task, the text is the session's own
//     wait message.
//   - session.unwatched, for an agent type the profile marks watch: true:
//     the title is the agent type, the text says it has no wait armed.
func eventNotify(p *board.Project, st *board.State, typ, subject, actor string, decode func(any) error) (notify bool, title, text string) {
	switch typ {
	case board.TypeTaskMoved:
		var d board.TaskMoved
		if decode(&d) != nil {
			return false, "", ""
		}
		t := st.Tasks[subject]
		if t == nil {
			return false, "", ""
		}
		status := p.Profile.Workflows[t.Workflow].Statuses[d.To]
		if status.Owner != profile.ActorHuman {
			return false, "", ""
		}
		return true, taskLabel(t), status.Needs

	case board.TypeTaskAsked:
		var d board.TaskAsked
		if decode(&d) != nil || d.Kind != profile.InterruptDecision {
			return false, "", ""
		}
		t := st.Tasks[subject]
		if t == nil {
			return false, "", ""
		}
		return true, taskLabel(t), d.Question

	case board.TypeItemOpened:
		var d board.ItemOpened
		question, _ := p.Profile.QuestionType()
		t := st.Tasks[subject]
		if decode(&d) != nil || d.Type != question || t == nil {
			return false, "", ""
		}
		return true, taskLabel(t), d.Args["text"]

	case board.TypeSessionWaiting:
		var d board.SessionWaiting
		if decode(&d) != nil {
			return false, "", ""
		}
		t := st.Tasks[subject]
		if t == nil {
			return false, "", ""
		}
		text := cmp.Or(d.Message, actor+" "+cmp.Or(d.Waits(), "waits for input"))
		return true, taskLabel(t), text

	case board.TypeSessionUnwatched:
		if !p.Profile.Agents[actor].Watch {
			return false, "", ""
		}
		return true, actor, "no wait armed: it reacts to nothing"
	}
	return false, "", ""
}

// taskLabel is the title [eventNotify] gives the notice of a task's event.
func taskLabel(t *board.Task) string {
	return t.ID + " — " + t.Title
}

// A needsYouView is the response of `GET /api/needs-you`: [board.NeedsYouView]
// with a rendered "_html" twin beside each field of free text.
type needsYouView struct {
	Waiting   []waitingView          `json:"waiting,omitempty"`
	Unwatched []board.UnwatchedView  `json:"unwatched,omitempty"`
	Silent    []board.SilentView     `json:"silent,omitempty"`
	Needs     []needsTaskView        `json:"needs,omitempty"`
	Failed    []board.FailedMoveView `json:"failed_moves,omitempty"`
	Questions []questionItemView     `json:"questions,omitempty"`
	Items     []cardItemView         `json:"items,omitempty"`
	// SavedStateOff is [board.NeedsYouView.SavedStateOff].
	SavedStateOff string `json:"saved_state_off,omitempty"`
}

// A waitingView is one [board.WaitingView], with its own wait message
// rendered as safe HTML beside its plain text.
type waitingView struct {
	board.WaitingView
	MessageHTML string `json:"message_html,omitempty"`
}

// A needsTaskView is one [board.NeedsTaskView], with its own needs line and
// excerpt each rendered as safe HTML beside their plain text.
type needsTaskView struct {
	board.NeedsTaskView
	NeedsHTML   string `json:"needs_html,omitempty"`
	ExcerptHTML string `json:"excerpt_html,omitempty"`
}

// A questionItemView is one [board.QuestionView], with its own question
// rendered as safe HTML beside its plain text.
type questionItemView struct {
	board.QuestionView
	QuestionHTML string `json:"question_html,omitempty"`
}

// A cardItemView is one [board.ItemView], with its own text rendered as safe
// HTML beside its plain text.
type cardItemView struct {
	board.ItemView
	TextHTML string `json:"text_html,omitempty"`
}

// newNeedsYouView wraps v as the response body of `GET /api/needs-you`, its
// own free-text fields rendered through l (see [renderMarkdown]).
func newNeedsYouView(v board.NeedsYouView, l linker) needsYouView {
	out := needsYouView{Unwatched: v.Unwatched, Silent: v.Silent, Failed: v.Failed, SavedStateOff: v.SavedStateOff}
	for _, w := range v.Waiting {
		out.Waiting = append(out.Waiting, waitingView{WaitingView: w, MessageHTML: renderMarkdown(w.Message, l)})
	}
	for _, n := range v.Needs {
		out.Needs = append(out.Needs, needsTaskView{
			NeedsTaskView: n,
			NeedsHTML:     renderMarkdown(n.Needs, l),
			ExcerptHTML:   renderMarkdown(n.Excerpt, l),
		})
	}
	for _, q := range v.Questions {
		out.Questions = append(out.Questions, questionItemView{QuestionView: q, QuestionHTML: renderMarkdown(q.Question, l)})
	}
	for _, i := range v.Items {
		out.Items = append(out.Items, cardItemView{ItemView: i, TextHTML: renderMarkdown(i.Text, l)})
	}
	return out
}

// sseFrame renders v as one `data: ...` SSE frame, ready to write to a
// stream. A JSON encoding never contains a bare newline, so this framing is
// always correct.
func sseFrame(v eventView) []byte {
	data, err := json.Marshal(v)
	if err != nil {
		return nil
	}
	frame := make([]byte, 0, len(data)+8)
	frame = append(frame, "data: "...)
	frame = append(frame, data...)
	frame = append(frame, '\n', '\n')
	return frame
}
