package board

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/ditrytus/acs/internal/eventlog"
	"github.com/ditrytus/acs/internal/profile"
)

// ErrNotImplemented identifies a profile feature that the engine parses but
// cannot do at this time. The engine refuses the operation. It does not skip
// the feature, because a skipped check looks the same as a correct check.
var ErrNotImplemented = errors.New("not implemented yet")

// State returns the current state of the project.
func (p *Project) State() (*State, error) {
	events, err := p.Log.ReadAll()
	if err != nil {
		return nil, p.explain(err)
	}
	return p.fold(events)
}

// fold returns the state that the events make. It also makes sure that the
// workflow and the status of each task are in the profile, because a profile
// edit can remove them.
func (p *Project) fold(events []eventlog.Event) (*State, error) {
	s, err := Fold(events)
	if err != nil {
		return nil, err
	}
	var errs []error
	for _, id := range s.Order {
		t := s.Tasks[id]
		w := p.Profile.Workflows[t.Workflow]
		if w == nil {
			errs = append(errs, fmt.Errorf("task %s uses workflow %q, which profile %s does not have", t.ID, t.Workflow, p.Profile.Name))
			continue
		}
		if _, ok := w.Statuses[t.Status]; !ok {
			errs = append(errs, fmt.Errorf("task %s is in status %q, which workflow %s does not have", t.ID, t.Status, t.Workflow))
		}
	}
	if len(errs) > 0 {
		return nil, fmt.Errorf("the log does not agree with the profile: %w", errors.Join(errs...))
	}
	return s, nil
}

// explain adds the command that fixes a missing log.
func (p *Project) explain(err error) error {
	if errors.Is(err, eventlog.ErrNoLog) {
		return fmt.Errorf("%w; use acs init to start a project, or acs restore to get its log", err)
	}
	return err
}

// nextID returns the next free task ID: the project prefix and a number that
// is one more than the highest number in use.
func (p *Project) nextID(s *State) string {
	prefix := p.Config.Prefix + "-"
	highest := 0
	for id := range s.Tasks {
		if rest, ok := strings.CutPrefix(id, prefix); ok {
			if n, err := strconv.Atoi(rest); err == nil && n > highest {
				highest = n
			}
		}
	}
	return prefix + strconv.Itoa(highest+1)
}

// A NewTask is the input to [Project.CreateTask].
type NewTask struct {
	ID        string
	Title     string
	Type      string
	BlockedBy []string
	Body      string
}

// CreateTask records a new task in the initial status of its workflow.
// Each actor can make a task. If nt.ID is empty, the task gets the next
// free ID: the project prefix and a number.
func (p *Project) CreateTask(a Actor, nt NewTask) (*Task, error) {
	if strings.TrimSpace(nt.Title) == "" {
		return nil, errors.New("the title is empty")
	}
	if nt.Type == "" {
		names := p.Profile.TaskTypeNames()
		if len(names) != 1 {
			return nil, fmt.Errorf("give a task type (known: %s)", strings.Join(names, ", "))
		}
		nt.Type = names[0]
	}
	w, err := p.Profile.Workflow(nt.Type)
	if err != nil {
		return nil, err
	}
	var id string
	_, err = p.Log.Transact(func(events []eventlog.Event) ([]eventlog.Event, error) {
		s, err := p.fold(events)
		if err != nil {
			return nil, err
		}
		id = nt.ID
		if id == "" {
			id = p.nextID(s)
		}
		if _, dup := s.Tasks[id]; dup {
			return nil, fmt.Errorf("task %s already exists", id)
		}
		for _, b := range nt.BlockedBy {
			if _, err := s.Task(b); err != nil {
				return nil, fmt.Errorf("blocked by: %w", err)
			}
		}
		e, err := p.event(a, TypeTaskCreated, id, TaskCreated{
			ID: id, Title: nt.Title, Type: nt.Type, Workflow: p.Profile.WorkflowName(w),
			Status: w.Initial, BlockedBy: nt.BlockedBy, Body: nt.Body,
		})
		return []eventlog.Event{e}, err
	})
	if err != nil {
		return nil, p.explain(err)
	}
	s, err := p.State()
	if err != nil {
		return nil, err
	}
	return s.Task(id)
}

// A Move is the input to [Project.MoveTask].
type Move struct {
	ID    string
	To    string
	Note  string
	Force bool
}

// MoveTask does the transition of task m.ID to status m.To.
//
// The workflow must have a transition between the two statuses. The actor
// must be in the restrict list of the transition. A human can do each
// declared transition. If the restrict list does not name the human, the
// event records an override. Each validator must find no problem. Only a
// human can set m.Force. It skips the validators and the features that the
// engine does not do at this time.
//
// MoveTask runs each check validator's command, then each action, before it
// takes the log lock, so a long check or action does not stop other agents
// from working. If the task's status changes while a check or an action
// runs, MoveTask refuses the move and writes nothing. If a check or an
// action fails, MoveTask still records how it ran, but refuses the move.
func (p *Project) MoveTask(a Actor, m Move) (*Task, error) {
	if m.Force && !a.IsHuman() {
		return nil, errors.New("only a human can force a transition")
	}
	s, err := p.State()
	if err != nil {
		return nil, p.explain(err)
	}
	t, err := s.Task(m.ID)
	if err != nil {
		return nil, err
	}
	w := p.Profile.Workflows[t.Workflow]
	tr, ok := w.Find(t.Status, m.To)
	if !ok {
		return nil, fmt.Errorf("%s is in %s, and the workflow has no transition to %s (possible: %s)",
			t.ID, t.Status, m.To, strings.Join(targets(w.From(t.Status)), ", "))
	}
	override, err := checkRestrict(a, tr)
	if err != nil {
		return nil, err
	}
	var ran []CheckRan
	var failed *CheckRan
	var actionsRan []ActionRan
	var actionExtras []actionExtra
	var actionFailed *ActionRan
	var actionErr error
	if !m.Force {
		if err := p.checkTransition(s, t, tr, w.Statuses[tr.To]); err != nil {
			return nil, err
		}
		ran, failed = p.runChecks(t, tr)
		if failed == nil {
			actionsRan, actionExtras, actionFailed, actionErr = p.runActions(a, t, tr)
		}
	}
	sinceSeq := t.SinceSeq
	_, err = p.Log.Transact(func(events []eventlog.Event) ([]eventlog.Event, error) {
		s, err := p.fold(events)
		if err != nil {
			return nil, err
		}
		t, err := s.Task(m.ID)
		if err != nil {
			return nil, err
		}
		if t.SinceSeq != sinceSeq {
			return nil, fmt.Errorf("%s moved to %s while a check or an action ran; the move is refused, try again", t.ID, t.Status)
		}
		var added []eventlog.Event
		for _, r := range ran {
			e, err := p.event(a, TypeCheckRan, t.ID, r)
			if err != nil {
				return nil, err
			}
			added = append(added, e)
		}
		for _, ex := range actionExtras {
			e, err := p.event(a, ex.Type, t.ID, ex.Data)
			if err != nil {
				return nil, err
			}
			added = append(added, e)
		}
		for _, r := range actionsRan {
			e, err := p.event(a, TypeActionRan, t.ID, r)
			if err != nil {
				return nil, err
			}
			added = append(added, e)
		}
		if failed != nil || actionFailed != nil {
			return added, nil
		}
		e, err := p.event(a, TypeTaskMoved, t.ID, TaskMoved{
			From: t.Status, To: m.To, Note: m.Note, Override: override, Forced: m.Force,
		})
		if err != nil {
			return nil, err
		}
		added = append(added, e)
		if w.Statuses[m.To].Category == profile.CategoryDone {
			returns, err := p.returnWaitersOn(s, t.ID)
			if err != nil {
				return nil, err
			}
			added = append(added, returns...)
		}
		return added, nil
	})
	if err != nil {
		return nil, p.explain(err)
	}
	if failed != nil {
		return nil, checkFailedError(*failed)
	}
	if actionErr != nil {
		return nil, actionErr
	}
	s, err = p.State()
	if err != nil {
		return nil, err
	}
	return s.Task(m.ID)
}

// returnWaitersOn returns one task.answered event for each task in state s
// that waits on blocker through a [profile.InterruptTask] interrupt. The
// engine returns each task by itself, because blocker is done.
func (p *Project) returnWaitersOn(s *State, blocker string) ([]eventlog.Event, error) {
	sys := Actor{Name: profile.ActorSystem}
	var out []eventlog.Event
	for _, id := range s.Order {
		t := s.Tasks[id]
		if t.WaitingOn != blocker {
			continue
		}
		e, err := p.event(sys, TypeTaskAnswered, t.ID, TaskAnswered{
			From: t.Status, To: t.ReturnTo, Auto: true,
		})
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, nil
}

// NoteTask records a note on a task. Each actor can add a note.
func (p *Project) NoteTask(a Actor, id, text string) error {
	if strings.TrimSpace(text) == "" {
		return errors.New("the note is empty")
	}
	_, err := p.Log.Transact(func(events []eventlog.Event) ([]eventlog.Event, error) {
		s, err := p.fold(events)
		if err != nil {
			return nil, err
		}
		if _, err := s.Task(id); err != nil {
			return nil, err
		}
		e, err := p.event(a, TypeTaskNoted, id, TaskNoted{Text: text})
		return []eventlog.Event{e}, err
	})
	return p.explain(err)
}

// An Ask is the input to [Project.AskTask].
// With BlockedBy empty, the task asks about a [profile.InterruptDecision],
// and Text is the question. With BlockedBy set, the task asks about a
// [profile.InterruptTask], and it waits for the task BlockedBy.
// Text is then an optional note.
type Ask struct {
	ID        string
	Text      string
	BlockedBy string
}

// AskTask moves task ak.ID from its current active status to the
// interrupt status of the workflow, of the asked kind. It records the
// question.
//
// The task can ask only from an active status. Only the owner of that
// status can ask. A human can always ask, and then the event records an
// override. [Project.AnswerTask] returns the task to the status that it
// asked from. The engine also does this by itself, when ak.BlockedBy is
// done.
func (p *Project) AskTask(a Actor, ak Ask) (*Task, error) {
	kind := profile.InterruptDecision
	if ak.BlockedBy != "" {
		kind = profile.InterruptTask
	}
	if kind == profile.InterruptDecision && strings.TrimSpace(ak.Text) == "" {
		return nil, errors.New("a decision needs a question")
	}
	_, err := p.Log.Transact(func(events []eventlog.Event) ([]eventlog.Event, error) {
		s, err := p.fold(events)
		if err != nil {
			return nil, err
		}
		t, err := s.Task(ak.ID)
		if err != nil {
			return nil, err
		}
		w := p.Profile.Workflows[t.Workflow]
		from := w.Statuses[t.Status]
		if from.Category != profile.CategoryActive {
			return nil, fmt.Errorf("%s is in %s, which is not active; only an active status can ask", t.ID, t.Status)
		}
		to, ok := w.Interrupt(kind)
		if !ok {
			return nil, fmt.Errorf("workflow %s has no interrupt status of kind %q", p.Profile.WorkflowName(w), kind)
		}
		override, err := checkRestrict(a, profile.Transition{To: to, Restrict: profile.Actors{from.Owner}})
		if err != nil {
			return nil, err
		}
		if kind == profile.InterruptTask {
			if ak.BlockedBy == t.ID {
				return nil, errors.New("a task cannot block on itself")
			}
			if _, err := s.Task(ak.BlockedBy); err != nil {
				return nil, fmt.Errorf("blocked by: %w", err)
			}
			if p.isDone(s, ak.BlockedBy) {
				return nil, fmt.Errorf("blocked by: %s is already done; there is nothing to wait for", ak.BlockedBy)
			}
		}
		e, err := p.event(a, TypeTaskAsked, t.ID, TaskAsked{
			Kind: kind, From: t.Status, To: to, Question: ak.Text, BlockedBy: ak.BlockedBy, Override: override,
		})
		return []eventlog.Event{e}, err
	})
	if err != nil {
		return nil, p.explain(err)
	}
	s, err := p.State()
	if err != nil {
		return nil, err
	}
	return s.Task(ak.ID)
}

// AnswerTask records the answer to the question of task id. It returns the
// task from its interrupt status to the status that it asked from.
//
// The task must wait for an answer. Only the coordinator can answer.
// A human can always answer, and then the event records an override.
func (p *Project) AnswerTask(a Actor, id, text string) (*Task, error) {
	_, err := p.Log.Transact(func(events []eventlog.Event) ([]eventlog.Event, error) {
		s, err := p.fold(events)
		if err != nil {
			return nil, err
		}
		t, err := s.Task(id)
		if err != nil {
			return nil, err
		}
		if t.ReturnTo == "" {
			return nil, fmt.Errorf("%s is not waiting for an answer", t.ID)
		}
		override, err := checkRestrict(a, profile.Transition{To: t.ReturnTo, Restrict: profile.Actors{profile.ActorCoordinator}})
		if err != nil {
			return nil, err
		}
		e, err := p.event(a, TypeTaskAnswered, t.ID, TaskAnswered{
			From: t.Status, To: t.ReturnTo, Answer: text, Override: override,
		})
		return []eventlog.Event{e}, err
	})
	if err != nil {
		return nil, p.explain(err)
	}
	s, err := p.State()
	if err != nil {
		return nil, err
	}
	return s.Task(id)
}

// ApproveTask records an approval.given event for a task, with the actor as
// the approval kind. Each actor can give an approval, but an `approval: kind`
// validator counts only the approvals whose actor is kind.
func (p *Project) ApproveTask(a Actor, id, note string) error {
	_, err := p.Log.Transact(func(events []eventlog.Event) ([]eventlog.Event, error) {
		s, err := p.fold(events)
		if err != nil {
			return nil, err
		}
		if _, err := s.Task(id); err != nil {
			return nil, err
		}
		e, err := p.event(a, TypeApprovalGiven, id, ApprovalGiven{Note: note})
		return []eventlog.Event{e}, err
	})
	return p.explain(err)
}

// An Option is one transition that a task can do from its current status,
// with the causes that stop the actor at this time. Verb names the command
// that does the transition: empty for `acs move`, or "ask" or "answer".
// Info names conditions that neither block nor pass in advance, such as a
// check validator, whose command only runs at the time of the move.
type Option struct {
	Transition profile.Transition
	Blocked    []string
	Info       []string
	Verb       string
}

// Options returns the transitions from the current status of task t, and for
// each one the causes that stop actor a at this time. It also returns the
// [Project.AskTask] and [Project.AnswerTask] options for that status, which
// the workflow does not declare as transitions.
func (p *Project) Options(s *State, t *Task, a Actor) []Option {
	w := p.Profile.Workflows[t.Workflow]
	var out []Option
	for _, tr := range w.From(t.Status) {
		o := Option{Transition: tr}
		if _, err := checkRestrict(a, tr); err != nil {
			o.Blocked = append(o.Blocked, err.Error())
		}
		if err := p.checkTransition(s, t, tr, w.Statuses[tr.To]); err != nil {
			for _, e := range unjoin(err) {
				o.Blocked = append(o.Blocked, e.Error())
			}
		}
		for _, v := range tr.Validate {
			if v.Kind() == "check" {
				o.Info = append(o.Info, fmt.Sprintf("check: %s runs at the time of the move", v.Check))
			}
		}
		if len(tr.Actions) > 0 && allBuilt(tr.Actions) {
			o.Info = append(o.Info, fmt.Sprintf("actions: %s run at the time of the move", strings.Join(tr.Actions, ", ")))
		}
		out = append(out, o)
	}
	return append(out, p.askOptions(w, t, a)...)
}

// askOptions returns the ask option of each interrupt kind for the status
// of t, and the answer option if t waits for one.
func (p *Project) askOptions(w *profile.Workflow, t *Task, a Actor) []Option {
	var out []Option
	if w.Statuses[t.Status].Category == profile.CategoryActive {
		owner := w.Statuses[t.Status].Owner
		for kind, verb := range map[string]string{profile.InterruptDecision: "ask", profile.InterruptTask: "ask --blocked-by"} {
			to, ok := w.Interrupt(kind)
			if !ok {
				continue
			}
			out = append(out, askOption(a, to, owner, verb))
		}
		slices.SortFunc(out, func(x, y Option) int { return strings.Compare(x.Transition.To, y.Transition.To) })
	}
	if t.ReturnTo != "" {
		out = append(out, askOption(a, t.ReturnTo, profile.ActorCoordinator, "answer"))
	}
	return out
}

func askOption(a Actor, to, restrictedTo, verb string) Option {
	tr := profile.Transition{To: to, Restrict: profile.Actors{restrictedTo}}
	o := Option{Transition: tr, Verb: verb}
	if _, err := checkRestrict(a, tr); err != nil {
		o.Blocked = append(o.Blocked, err.Error())
	}
	return o
}

func checkRestrict(a Actor, tr profile.Transition) (override bool, err error) {
	if slices.Contains(tr.Restrict, a.Name) {
		return false, nil
	}
	if a.IsHuman() {
		return true, nil
	}
	if len(tr.Restrict) == 0 {
		return false, fmt.Errorf("the transition to %s fires on %q, which ACS does not observe yet: %w", tr.To, tr.On, ErrNotImplemented)
	}
	return false, fmt.Errorf("only %s can move a task to %s; you are %s", strings.Join(tr.Restrict, " or "), tr.To, a.Name)
}

// checkTransition does a check of each validator of tr, and refuses each
// action of tr that [builtActions] does not know. It refuses the other
// features that the engine does not do at this time.
func (p *Project) checkTransition(s *State, t *Task, tr profile.Transition, to profile.Status) error {
	var errs []error
	for _, v := range tr.Validate {
		switch v.Kind() {
		case "blockers":
			for _, b := range t.BlockedBy {
				if !p.isDone(s, b) {
					errs = append(errs, fmt.Errorf("blocker %s is not done", b))
				}
			}
		case "approval":
			if !t.ApprovedSince(v.Approval) {
				if given, stale, ok := t.StaleApproval(v.Approval); ok {
					errs = append(errs, fmt.Errorf("the approval from %s (#%d) is stale: %s %s on %s after it (#%d); approve again",
						v.Approval, given.Seq(), stale.Actor, contentEventVerbs[stale.ShortType()], t.ID, stale.Seq()))
				} else {
					errs = append(errs, fmt.Errorf("no %s approval since the task entered %s; use acs approve", v.Approval, t.Status))
				}
			}
		case "check":
			// [Project.runChecks] runs it, outside the log lock.
		default:
			errs = append(errs, fmt.Errorf("validator %q: %w", v.Kind(), ErrNotImplemented))
		}
	}
	for _, name := range tr.Actions {
		if _, ok := builtActions[name]; !ok {
			errs = append(errs, fmt.Errorf("action %q: %w", name, ErrNotImplemented))
		}
	}
	if err := p.wipLimit(s, t, to); err != nil {
		errs = append(errs, err)
	}
	if len(to.Holds) > 0 {
		errs = append(errs, fmt.Errorf("status %s holds %s, and leases are %w", tr.To, strings.Join(to.Holds, ", "), ErrNotImplemented))
	}
	if to.Interrupt != "" {
		errs = append(errs, fmt.Errorf("status %s is an interrupt, and interrupts are %w", tr.To, ErrNotImplemented))
	}
	return errors.Join(errs...)
}

func (p *Project) isDone(s *State, id string) bool {
	t, ok := s.Tasks[id]
	if !ok {
		return false
	}
	return p.Profile.Workflows[t.Workflow].Statuses[t.Status].Category == profile.CategoryDone
}

func (p *Project) event(a Actor, t, subject string, data any) (eventlog.Event, error) {
	e, err := eventlog.New(t, subject, data)
	if err != nil {
		return eventlog.Event{}, err
	}
	e.Source = p.Source()
	e.Actor = a.Name
	e.ActorSession = a.Session
	return e, nil
}

func targets(ts []profile.Transition) []string {
	if len(ts) == 0 {
		return []string{"none"}
	}
	out := make([]string, len(ts))
	for i, t := range ts {
		out[i] = t.To
	}
	return out
}

func unjoin(err error) []error {
	if j, ok := err.(interface{ Unwrap() []error }); ok {
		return j.Unwrap()
	}
	return []error{err}
}
