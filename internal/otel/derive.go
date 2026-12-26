// Package otel derives OpenTelemetry traces from the event log of a project,
// and exports them to an OTLP/HTTP endpoint.
//
// Nothing in the engine is instrumented. A task is one trace; the log is the
// only input, and every ID is a pure function of it, so that a replay sends
// the same spans again. See [Derive] for the model.
package otel

import (
	"maps"
	"slices"
	"time"

	"go.opentelemetry.io/otel/attribute"

	"github.com/ditrytus/acs/internal/board"
	"github.com/ditrytus/acs/internal/eventlog"
	"github.com/ditrytus/acs/internal/profile"
	"github.com/ditrytus/acs/internal/traceid"
)

// Link names for the relations between tasks.
const (
	LinkBlocks    = "blocks"
	LinkStackedOn = "stacked-on"
	LinkAfter     = "after"
)

// A Span is one closed span of a trace.
type Span struct {
	TraceID [16]byte
	SpanID  [8]byte
	// ParentID is the zero ID for the root span.
	ParentID [8]byte
	Name     string
	Start    time.Time
	End      time.Time
	// EndSeq is the sequence of the event that closed the span. The exporter
	// sends a span once the log holds this event.
	EndSeq int
	Attrs  []attribute.KeyValue
	Events []SpanEvent
	Links  []SpanLink
}

// A SpanEvent is a point in time inside a span.
type SpanEvent struct {
	Name  string
	Time  time.Time
	Attrs []attribute.KeyValue
}

// A SpanLink points from a span to the trace of another task.
type SpanLink struct {
	TraceID [16]byte
	// SpanID is the root span of the other task, zero when the log does not
	// hold the task.
	SpanID [8]byte
	Attrs  []attribute.KeyValue
}

// Derive folds the events of the project p into the spans that are closed in
// them, ordered by the sequence of the event that closed each.
//
// A task is one trace. Its root span runs from the task's creation to the
// move into a final status. Each stay in a status is a child of the root,
// from the move into the status to the move out of it. An interrupt (a
// question or a wait on another task) is a child of the stay in which it
// happens. A session of an agent, from its spawn to its close or end, is a
// child of the stay in which it was spawned, and each turn of the session is
// a child of the session. Notes, assumptions, edits and similar events are
// events of the stay in which they land; a task's blockers, base and
// predecessors are links to the traces of those tasks.
//
// A span whose closing event is not in the log yet is not in the result.
// Events of the project itself, such as a project session, have no trace.
func Derive(p *board.Project, events []eventlog.Event) []Span {
	spans, _ := DeriveAll(p, events)
	return spans
}

// DeriveAll is [Derive] plus one [LogRecord] for each event whose subject is
// a task, in log order. A record names the span the event falls in: the open
// turn or session for an event of a session, the open interrupt for the
// answer to it, else the open stay, and the root span once the task is
// final.
func DeriveAll(p *board.Project, events []eventlog.Event) ([]Span, []LogRecord) {
	d := derive(p, events)
	return d.out, d.logs
}

func derive(p *board.Project, events []eventlog.Event) *deriver {
	d := &deriver{p: p, tasks: map[string]*taskTrace{}}
	for _, e := range events {
		if e.Subject == "" {
			continue
		}
		t := d.tasks[e.Subject]
		if t == nil {
			if e.ShortType() != board.TypeTaskCreated {
				continue
			}
			t = &taskTrace{d: d, id: e.Subject, trace: traceid.Trace(p.Config.Name, e.Subject)}
			d.tasks[e.Subject] = t
		}
		before, inBefore := t.spanBefore(e)
		t.apply(e)
		if !inBefore {
			before = t.spanAfter(e)
		}
		d.logs = append(d.logs, newLogRecord(e, t.trace, before))
	}
	slices.SortStableFunc(d.out, func(a, b Span) int { return a.EndSeq - b.EndSeq })
	return d
}

// An unknownWorkflow is a task whose workflow the profile does not have.
type unknownWorkflow struct{ task, workflow string }

type deriver struct {
	p     *board.Project
	tasks map[string]*taskTrace
	out   []Span
	logs  []LogRecord
	// unknown holds, in log order, the tasks whose workflow the profile
	// does not have.
	unknown []unknownWorkflow
}

// open is a span that has begun and not ended.
type open struct {
	id     [8]byte
	parent [8]byte
	name   string
	start  time.Time
	seq    int
	attrs  []attribute.KeyValue
	events []SpanEvent
	links  []SpanLink
}

type taskTrace struct {
	d     *deriver
	id    string
	trace [16]byte
	stays int // the stays opened so far; the ordinal of the current one

	typ, workflow, title string
	priority             *int
	labels               map[string]string
	rootStart            time.Time
	rootID               [8]byte
	rootLinks            []SpanLink
	closed               bool

	stay      *open
	interrupt *open
	// waits are the open waits for an item, by the id of the item.
	waits map[int]*open
	// asked is the id of the open question of a log of an earlier version, 0
	// with none: its answer does not name it.
	asked    int
	sessions []*session

	// spawned holds the sessions that opened since the last event that is
	// not part of the same transaction. A move that spawns the session of
	// its new owner records the spawn before the move, so the move gives
	// those sessions their stay.
	spawned []*session
}

type session struct {
	open
	agent     string
	harnessID string
	backend   string
	ref       string
	resumed   bool
	turn      *open
}

// workflowNow returns the workflow of the profile for the task. The profile
// can have it under a new name, with the name in the log listed in was.
func (t *taskTrace) workflowNow() (*profile.Workflow, bool) {
	name, ok := t.d.p.Profile.CurrentWorkflow(t.workflow)
	if !ok {
		return nil, false
	}
	return t.d.p.Profile.Workflows[name], true
}

// status returns the zero status for a workflow or a status that the profile
// does not have.
func (t *taskTrace) status(name string) profile.Status {
	w, ok := t.workflowNow()
	if !ok {
		return profile.Status{}
	}
	return w.Statuses[name]
}

func (t *taskTrace) apply(e eventlog.Event) {
	if t.closed {
		t.applySession(e)
		return
	}
	switch e.ShortType() {
	case board.TypeSessionSpawned, board.TypeActionRan, board.TypeCheckRan, board.TypeApprovalGiven, board.TypeSessionClosed, board.TypeItemClosed:
	case board.TypeTaskMoved:
	default:
		t.spawned = nil
	}
	switch e.ShortType() {
	case board.TypeTaskCreated:
		var c board.TaskCreated
		_ = e.DecodeData(&c)
		t.typ, t.workflow, t.title, t.priority = c.Type, c.Workflow, c.Title, c.Priority
		t.rootStart, t.rootID = e.Time, traceid.Span(t.trace, traceid.KindRoot, e.Seq())
		if _, ok := t.workflowNow(); !ok {
			t.d.unknown = append(t.d.unknown, unknownWorkflow{task: t.id, workflow: t.workflow})
		}
		t.openStay(e, c.Status)
		for _, b := range c.BlockedBy {
			t.link(LinkBlocks, b)
		}
		for _, a := range c.After {
			t.link(LinkAfter, a)
		}
		if c.StackedOn != "" {
			t.link(LinkStackedOn, c.StackedOn)
		}
	case board.TypeTaskMoved:
		var m board.TaskMoved
		_ = e.DecodeData(&m)
		t.move(e, m.To, m.Transition)
		t.adoptSpawned(m.To)
	case board.TypeTaskAsked:
		var a board.TaskAsked
		_ = e.DecodeData(&a)
		t.ask(e, a)
	case board.TypeTaskAnswered:
		var a board.TaskAnswered
		_ = e.DecodeData(&a)
		t.answer(e, a)
	case board.TypeTaskNoted:
		var n board.TaskNoted
		_ = e.DecodeData(&n)
		t.stayEvent(e, attribute.String("acs.note", n.Text))
	case board.TypeItemOpened:
		var d board.ItemOpened
		_ = e.DecodeData(&d)
		t.stayEvent(e, attribute.String("acs.item.type", d.Type), attribute.String("acs.item.text", board.EventBlock(e)))
		t.waitOpen(e, d)
	case board.TypeItemDelivered:
		var d board.ItemDelivered
		_ = e.DecodeData(&d)
		t.stayEvent(e, attribute.Int("acs.item", d.Item), attribute.String("acs.item.role", d.Role), attribute.String("acs.item.result", d.Result))
	case board.TypeItemClosed:
		var d board.ItemClosed
		_ = e.DecodeData(&d)
		t.stayEvent(e, attribute.Int("acs.item", d.Item), attribute.String("acs.item.outcome", d.Outcome), attribute.String("acs.note", d.Note))
		t.waitClose(e, d)
	case board.TypeTaskAssumed:
		var a board.TaskAssumed
		_ = e.DecodeData(&a)
		t.stayEvent(e, attribute.String("acs.assumption", a.Text))
	case board.TypeTaskAssumptionAcked:
		var a board.TaskAssumptionAcked
		_ = e.DecodeData(&a)
		t.stayEvent(e, attribute.IntSlice("acs.assumption", a.Sequences))
	case board.TypeTaskAssumptionRejected:
		var a board.TaskAssumptionRejected
		_ = e.DecodeData(&a)
		t.stayEvent(e, attribute.Int("acs.assumption", a.Sequence), attribute.String("acs.note", a.Note))
	case board.TypeTaskAssumptionWithdrawn:
		var a board.TaskAssumptionWithdrawn
		_ = e.DecodeData(&a)
		t.stayEvent(e, attribute.Int("acs.assumption", a.Sequence), attribute.String("acs.note", a.Note))
	case board.TypeTaskLabeled:
		var l board.TaskLabeled
		_ = e.DecodeData(&l)
		t.labels = l.Labels
		t.stayEvent(e)
	case board.TypeTaskEdited:
		t.edit(e)
	case board.TypeTaskLinked:
		var l board.TaskLinked
		_ = e.DecodeData(&l)
		t.stayEvent(e, attribute.String("acs.link.kind", l.Kind), attribute.String("acs.link.url", l.URL))
	case board.TypeSessionPromptAcked:
		var a board.SessionPromptAcked
		_ = e.DecodeData(&a)
		t.stayEvent(e, attribute.String("acs.agent", a.Agent))
	default:
		t.applySession(e)
	}
}

// applySession folds the events of sessions. A session or a turn can close
// after the task reached a final status, so these events count then too.
func (t *taskTrace) applySession(e eventlog.Event) {
	switch e.ShortType() {
	case board.TypeSessionSpawned:
		t.spawn(e)
	case board.TypeSessionClosed:
		t.sessionClosed(e)
	case board.TypeSessionStarted:
		var s board.SessionStarted
		_ = e.DecodeData(&s)
		t.sessionStarted(e, s.SessionID)
	case board.TypeSessionTurnStarted:
		var s board.SessionTurnStarted
		_ = e.DecodeData(&s)
		t.turnStarted(e, s.SessionID)
	case board.TypeSessionStopped:
		var s board.SessionStopped
		_ = e.DecodeData(&s)
		t.turnEnded(e, s.SessionID)
	case board.TypeSessionWaiting:
		var s board.SessionWaiting
		_ = e.DecodeData(&s)
		t.turnEnded(e, s.SessionID)
	case board.TypeSessionEnded:
		var s board.SessionEnded
		_ = e.DecodeData(&s)
		t.sessionEnded(e, s)
	}
}

func (t *taskTrace) link(relation, other string) {
	var root [8]byte
	if o := t.d.tasks[other]; o != nil {
		root = o.rootID
	}
	l := SpanLink{TraceID: traceid.Trace(t.d.p.Config.Name, other), SpanID: root, Attrs: []attribute.KeyValue{
		attribute.String("acs.link", relation),
		attribute.String("acs.link.task", other),
	}}
	t.rootLinks = append(t.rootLinks, l)
	if t.stay != nil {
		t.stay.links = append(t.stay.links, l)
	}
}

func (t *taskTrace) edit(e eventlog.Event) {
	var ed board.TaskEdited
	_ = e.DecodeData(&ed)
	if ed.Title != nil {
		t.title = ed.Title.To
	}
	if ed.Priority != nil {
		t.priority = ed.Priority.To
	}
	if ed.BlockedBy != nil {
		t.linkAdded(LinkBlocks, ed.BlockedBy.From, ed.BlockedBy.To)
	}
	if ed.After != nil {
		t.linkAdded(LinkAfter, ed.After.From, ed.After.To)
	}
	if ed.StackedOn != nil && ed.StackedOn.To != "" && ed.StackedOn.To != ed.StackedOn.From {
		t.link(LinkStackedOn, ed.StackedOn.To)
	}
	t.stayEvent(e)
}

func (t *taskTrace) linkAdded(relation string, from, to []string) {
	for _, id := range to {
		if !slices.Contains(from, id) {
			t.link(relation, id)
		}
	}
}

func (t *taskTrace) openStay(e eventlog.Event, status string) {
	t.stays++
	st := t.status(status)
	t.stay = &open{
		id:     traceid.Span(t.trace, traceid.KindStay, t.stays),
		parent: t.rootID,
		name:   status,
		start:  e.Time,
		seq:    e.Seq(),
		attrs: []attribute.KeyValue{
			attribute.String("acs.status", status),
			attribute.String("acs.status.category", st.Category),
			attribute.String("acs.status.owner", st.Owner),
			attribute.String("acs.actor", e.Actor),
			attribute.Int("acs.event.start_seq", e.Seq()),
		},
		links: slices.Clone(t.rootLinks),
	}
}

func (t *taskTrace) closeStay(e eventlog.Event, transition string) {
	if t.stay == nil {
		return
	}
	s := t.stay
	s.attrs = append(s.attrs, attribute.String("acs.transition", transition), attribute.Int("acs.event.end_seq", e.Seq()))
	t.emit(s, e)
	t.stay = nil
}

func (t *taskTrace) emit(o *open, end eventlog.Event) {
	t.d.out = append(t.d.out, Span{
		TraceID: t.trace, SpanID: o.id, ParentID: o.parent, Name: o.name,
		Start: o.start, End: end.Time, EndSeq: end.Seq(),
		Attrs: append(t.taskAttrs(), o.attrs...), Events: o.events, Links: o.links,
	})
}

// taskAttrs returns the attributes that name the task on every span of its trace.
func (t *taskTrace) taskAttrs() []attribute.KeyValue {
	return []attribute.KeyValue{
		attribute.String("acs.task.id", t.id),
		attribute.String("acs.task.type", t.typ),
		attribute.String("acs.task.workflow", t.workflow),
	}
}

// closeInterrupt ends each wait of the stay: the wait on a task, and then the
// waits for items in the order of their ids.
func (t *taskTrace) closeInterrupt(e eventlog.Event) {
	if t.interrupt != nil {
		t.emit(t.interrupt, e)
		t.interrupt = nil
	}
	for _, item := range slices.Sorted(maps.Keys(t.waits)) {
		t.closeWait(e, item)
	}
}

// closeWait ends the wait for the item with the id item.
func (t *taskTrace) closeWait(e eventlog.Event, item int) {
	if w := t.waits[item]; w != nil {
		t.emit(w, e)
		delete(t.waits, item)
	}
}

// openWait opens the span of the wait for the item with the id of e.
func (t *taskTrace) openWait(e eventlog.Event, name string, attrs []attribute.KeyValue) {
	if t.waits == nil {
		t.waits = map[int]*open{}
	}
	t.waits[e.Seq()] = &open{
		id:     traceid.Span(t.trace, traceid.KindInterrupt, e.Seq()),
		parent: t.stay.id,
		name:   name,
		start:  e.Time,
		seq:    e.Seq(),
		attrs:  attrs,
	}
}

// waitOpen opens the span of the wait that the item of e starts, when its type
// keeps a task in its status.
func (t *taskTrace) waitOpen(e eventlog.Event, d board.ItemOpened) {
	if t.stay == nil || !t.d.p.Profile.Items[d.Type].Keeps(d.Hold) {
		return
	}
	text := "acs.item.text"
	if question, _ := t.d.p.Profile.QuestionType(); d.Type == question {
		text = "acs.question"
	}
	t.openWait(e, d.Type, []attribute.KeyValue{
		attribute.String("acs.actor", e.Actor),
		attribute.Int("acs.event.start_seq", e.Seq()),
		attribute.String(text, d.Args[profile.ItemTextArg]),
	})
}

func (t *taskTrace) waitClose(e eventlog.Event, d board.ItemClosed) {
	w := t.waits[d.Item]
	if w == nil {
		return
	}
	if _, answer := t.d.p.Profile.QuestionType(); d.Outcome == answer {
		w.attrs = append(w.attrs, attribute.String("acs.answer", d.Note), attribute.String("acs.answer.actor", e.Actor))
	}
	w.attrs = append(w.attrs, attribute.Int("acs.event.end_seq", e.Seq()))
	t.closeWait(e, d.Item)
}

// move records a change of the stay: the move into status to.
func (t *taskTrace) move(e eventlog.Event, to, transition string) {
	t.closeInterrupt(e)
	if t.stay != nil && !board.OpensStay(t.stay.name, to, transition) {
		return
	}
	t.closeStay(e, transition)
	if t.status(to).Final {
		t.finalStay(e, to)
		t.closeRoot(e, to)
		return
	}
	t.openStay(e, to)
}

// finalStay emits the point span of the move into the final status to. A
// TraceQL metric buckets a span on its start, so this span counts the finish,
// and its acs.task.lead_time_ms the lead time, on the day they happen.
func (t *taskTrace) finalStay(e eventlog.Event, to string) {
	t.openStay(e, to)
	s := t.stay
	s.attrs = append(s.attrs,
		attribute.Int("acs.event.end_seq", e.Seq()),
		attribute.Int64("acs.task.lead_time_ms", e.Time.Sub(t.rootStart).Milliseconds()),
	)
	t.emit(s, e)
	t.stay = nil
}

func (t *taskTrace) closeRoot(e eventlog.Event, final string) {
	attrs := append(t.taskAttrs(),
		attribute.String("acs.task.title", t.title),
		attribute.String("acs.task.final_status", final),
	)
	if t.priority != nil {
		attrs = append(attrs, attribute.Int("acs.task.priority", *t.priority))
	}
	for _, name := range slices.Sorted(mapKeys(t.labels)) {
		attrs = append(attrs, attribute.String("acs.task.label."+name, t.labels[name]))
	}
	t.d.out = append(t.d.out, Span{
		TraceID: t.trace, SpanID: t.rootID, Name: t.id,
		Start: t.rootStart, End: e.Time, EndSeq: e.Seq(),
		Attrs: attrs, Links: t.rootLinks,
	})
	t.closed = true
}

func mapKeys(m map[string]string) func(yield func(string) bool) {
	return func(yield func(string) bool) {
		for k := range m {
			if !yield(k) {
				return
			}
		}
	}
}

func (t *taskTrace) ask(e eventlog.Event, a board.TaskAsked) {
	if t.stay == nil || t.stay.name != a.From {
		t.closeInterrupt(e)
		t.closeStay(e, "")
		t.openStay(e, a.From)
	}
	decision := a.Kind == profile.InterruptDecision
	if !decision {
		t.closeInterrupt(e)
	}
	attrs := []attribute.KeyValue{
		attribute.String("acs.status", a.To),
		attribute.String("acs.actor", e.Actor),
		attribute.Int("acs.event.start_seq", e.Seq()),
	}
	if a.Question != "" {
		attrs = append(attrs, attribute.String("acs.question", a.Question))
	}
	if a.BlockedBy != "" {
		attrs = append(attrs, attribute.String("acs.blocked_by", a.BlockedBy))
	}
	if decision {
		t.asked = e.Seq()
		t.openWait(e, a.To, attrs)
		return
	}
	t.interrupt = &open{
		id:     traceid.Span(t.trace, traceid.KindInterrupt, e.Seq()),
		parent: t.stay.id,
		name:   a.To,
		start:  e.Time,
		seq:    e.Seq(),
		attrs:  attrs,
	}
}

func (t *taskTrace) answer(e eventlog.Event, a board.TaskAnswered) {
	i, asked := t.interrupt, 0
	if i == nil {
		asked = t.asked
		i = t.waits[asked]
	}
	if i != nil {
		if a.Answer != "" {
			i.attrs = append(i.attrs, attribute.String("acs.answer", a.Answer))
		}
		i.attrs = append(i.attrs,
			attribute.String("acs.answer.actor", e.Actor),
			attribute.Int("acs.event.end_seq", e.Seq()),
		)
		if asked != 0 {
			t.closeWait(e, asked)
		} else {
			t.closeInterrupt(e)
		}
	}
	if t.stay != nil && t.stay.name != a.To {
		t.closeStay(e, "answer")
		t.openStay(e, a.To)
	}
}

func (t *taskTrace) stayEvent(e eventlog.Event, attrs ...attribute.KeyValue) {
	if t.stay == nil {
		return
	}
	attrs = append(attrs, attribute.String("acs.actor", e.Actor), attribute.Int("acs.event.seq", e.Seq()))
	t.stay.events = append(t.stay.events, SpanEvent{Name: e.ShortType(), Time: e.Time, Attrs: attrs})
}

func (t *taskTrace) spawn(e eventlog.Event) {
	if t.stay == nil {
		return
	}
	var d board.SessionSpawned
	_ = e.DecodeData(&d)
	s := &session{agent: d.Agent, backend: d.Backend, ref: d.Ref, resumed: d.Resumed}
	if d.Resumed {
		s.harnessID = d.SessionID
	}
	s.open = open{
		id:     traceid.Span(t.trace, traceid.KindSession, e.Seq()),
		parent: t.stay.id,
		name:   d.Agent,
		start:  e.Time,
		seq:    e.Seq(),
	}
	t.sessions = append(t.sessions, s)
	t.spawned = append(t.spawned, s)
}

// adoptSpawned makes the stay that a move opened the parent of the sessions
// that the move spawned for the owner of status.
func (t *taskTrace) adoptSpawned(status string) {
	if t.stay != nil {
		for _, s := range t.spawned {
			if s.agent == t.status(status).Owner && slices.Contains(t.sessions, s) {
				s.parent = t.stay.id
			}
		}
	}
	t.spawned = nil
}

// openSession returns the open session of agent that the harness session ID
// names, or else the latest open one of the agent.
func (t *taskTrace) openSession(agent, harnessID string) *session {
	var latest *session
	for _, s := range t.sessions {
		if s.agent != agent {
			continue
		}
		if harnessID != "" && s.harnessID == harnessID {
			return s
		}
		latest = s
	}
	return latest
}

func (t *taskTrace) unnamedSession(agent string) *session {
	for i := len(t.sessions) - 1; i >= 0; i-- {
		if s := t.sessions[i]; s.agent == agent && s.harnessID == "" {
			return s
		}
	}
	return nil
}

func (t *taskTrace) sessionStarted(e eventlog.Event, harnessID string) {
	if s := t.unnamedSession(e.Actor); s != nil {
		s.harnessID = harnessID
	}
}

func (t *taskTrace) sessionClosed(e eventlog.Event) {
	var c board.SessionClosed
	_ = e.DecodeData(&c)
	for i, s := range t.sessions {
		if s.backend == c.Backend && s.ref == c.Ref {
			t.endSession(i, e, "closed")
			return
		}
	}
}

func (t *taskTrace) sessionEnded(e eventlog.Event, d board.SessionEnded) {
	s := t.openSession(e.Actor, d.SessionID)
	if s == nil {
		return
	}
	reason := d.Reason
	if reason == "" {
		reason = "unknown"
	}
	t.endSession(slices.Index(t.sessions, s), e, "ended:"+reason)
}

// endSession ends the open turn of session i, and the session itself, and
// forgets the session.
func (t *taskTrace) endSession(i int, e eventlog.Event, how string) {
	s := t.sessions[i]
	t.endTurn(s, e)
	s.attrs = append(s.attrs,
		attribute.String("acs.agent", s.agent),
		attribute.String("acs.session.id", s.harnessID),
		attribute.Bool("acs.session.resumed", s.resumed),
		attribute.String("acs.session.end", how),
	)
	t.emit(&s.open, e)
	t.sessions = slices.Delete(t.sessions, i, i+1)
}

func (t *taskTrace) turnStarted(e eventlog.Event, harnessID string) {
	s := t.openSession(e.Actor, harnessID)
	if s == nil {
		return
	}
	t.endTurn(s, e)
	s.turn = &open{
		id:     traceid.Span(t.trace, traceid.KindTurn, e.Seq()),
		parent: s.id,
		name:   "turn",
		start:  e.Time,
		seq:    e.Seq(),
		attrs: []attribute.KeyValue{
			attribute.String("acs.agent", s.agent),
			attribute.Int("acs.event.start_seq", e.Seq()),
		},
	}
}

func (t *taskTrace) turnEnded(e eventlog.Event, harnessID string) {
	if s := t.openSession(e.Actor, harnessID); s != nil {
		t.endTurn(s, e)
	}
}

func (t *taskTrace) endTurn(s *session, e eventlog.Event) {
	if s.turn == nil {
		return
	}
	s.turn.attrs = append(s.turn.attrs, attribute.Int("acs.event.end_seq", e.Seq()))
	t.emit(s.turn, e)
	s.turn = nil
}
