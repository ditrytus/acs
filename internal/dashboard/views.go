package dashboard

import (
	"encoding/json"
	"sort"
	"time"

	"github.com/ditrytus/acs/internal/board"
	"github.com/ditrytus/acs/internal/profile"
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

// A projectView is the response of `GET /api/project`.
type projectView struct {
	Name         string         `json:"name"`
	Prefix       string         `json:"prefix"`
	Root         string         `json:"root"`
	ProfileChain []string       `json:"profile_chain,omitempty"`
	Agents       []agentView    `json:"agents,omitempty"`
	TaskTypes    []taskTypeView `json:"task_types,omitempty"`
}

// projectView builds the response of `GET /api/project` from the current
// state st: the project's own fields, its profile's extends chain (root
// first — every profile has at least the built-in root and its own path,
// see [profile.Profile.Chain]), and each agent type with its scope, its
// limit and how many tasks count against it now
// ([board.Project.AgentCounts]).
func (s *Server) projectView(st *board.State) projectView {
	p := s.proj
	v := projectView{Name: p.Config.Name, Prefix: p.Config.Prefix, Root: p.Root}
	if chain := p.Profile.Chain(); len(chain) > 1 {
		v.ProfileChain = chain
	}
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
	return v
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

// A workflowView is one workflow of `GET /api/workflows`.
type workflowView struct {
	Name        string           `json:"name"`
	Initial     string           `json:"initial"`
	Statuses    []statusView     `json:"statuses"`
	Transitions []transitionView `json:"transitions"`

	// Layers is the picture's own layered graph of the path (todo, active
	// and done statuses): left to right, each layer top to bottom in the
	// profile's own declared order. Shelf is the frozen, non-interrupt
	// statuses that sit below the path instead. See [layoutWorkflow].
	Layers [][]string `json:"layers"`
	Shelf  []string   `json:"shelf,omitempty"`
}

// workflowsView builds the response of `GET /api/workflows`: every workflow
// of the merged profile, sorted by name, with its statuses in the profile's
// own declared order and its transitions in the profile's own order.
func workflowsView(p *board.Project) []workflowView {
	names := make([]string, 0, len(p.Profile.Workflows))
	for name := range p.Profile.Workflows {
		names = append(names, name)
	}
	sort.Strings(names)

	out := make([]workflowView, 0, len(names))
	for _, name := range names {
		w := p.Profile.Workflows[name]
		wv := workflowView{Name: name, Initial: w.Initial}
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
	return out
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
		}
	}
	return out
}

// A taskListItem is one entry of `GET /api/tasks`: a [board.TaskView] with
// no actor, its body and its history cut (the same shape `acs list` gives
// without `--full`), plus the facts that view leaves out because they only
// make sense across the whole board: whether the task waits in an
// interrupt, how many open assumptions it has, and its open question, if
// it is in a decision interrupt.
type taskListItem struct {
	board.TaskView
	ReturnTo        string `json:"return_to,omitempty"`
	OpenAssumptions int    `json:"open_assumptions,omitempty"`
	OpenQuestion    string `json:"open_question,omitempty"`

	// Column is the status the picture draws this task's chip under: Status
	// itself, unless the task waits in an interrupt, when it is ReturnTo
	// instead (see [layoutWorkflow]'s own doc comment on where an interrupt
	// status goes). The page never computes this itself.
	Column string `json:"column"`
}

// A taskDetailView is the response of `GET /api/tasks/{id}` and of every
// write endpoint that returns a task: a [board.TaskView] plus its body
// rendered as safe HTML for the drawer, split at its own leading "For the
// human" section, if it has one (see [humanHeaderAndRest], [renderMarkdown]
// — ACS-74). The page never renders Markdown itself.
type taskDetailView struct {
	board.TaskView
	BodyHumanHTML string `json:"body_human_html,omitempty"`
	BodyHTML      string `json:"body_html,omitempty"`
}

// newTaskDetailView wraps v as the response body of a task endpoint.
func newTaskDetailView(v board.TaskView) taskDetailView {
	header, rest := humanHeaderAndRest(v.Body)
	d := taskDetailView{TaskView: v, BodyHTML: renderMarkdown(rest)}
	if header != "" {
		d.BodyHumanHTML = renderMarkdown(header)
	}
	return d
}

// taskColumn returns the status name a taskListItem belongs under: status,
// unless returnTo names one, for a task that waits in an interrupt.
func taskColumn(status, returnTo string) string {
	if returnTo != "" {
		return returnTo
	}
	return status
}

// openQuestion returns the question of the [board.TaskAsked] event that
// last moved t into a decision interrupt, or "" if t is not waiting there
// now. It reads t's own folded events directly, since a task's question is
// not otherwise part of [board.TaskView].
func openQuestion(t *board.Task) string {
	if t.ReturnTo == "" {
		return ""
	}
	for i := len(t.Events) - 1; i >= 0; i-- {
		e := t.Events[i]
		if e.ShortType() != board.TypeTaskAsked {
			continue
		}
		var d board.TaskAsked
		if err := e.DecodeData(&d); err != nil {
			return ""
		}
		if d.Kind != profile.InterruptDecision {
			return ""
		}
		return d.Question
	}
	return ""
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
}

// eventViews returns one [eventView] for each event of st.Events from index
// from onward, in log order. Reading through the index, rather than taking
// a slice of events as a parameter, keeps this package from ever having to
// name the log's own event type.
func eventViews(st *board.State, from int) []eventView {
	if from >= len(st.Events) {
		return nil
	}
	out := make([]eventView, 0, len(st.Events)-from)
	for _, e := range st.Events[from:] {
		out = append(out, eventView{
			Sequence: e.Seq(),
			Time:     e.Time,
			Task:     e.Subject,
			Actor:    e.Actor,
			Type:     e.ShortType(),
			Summary:  board.Describe(e),
		})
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
