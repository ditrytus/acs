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
func (p *Project) MoveTask(a Actor, m Move) (*Task, error) {
	if m.Force && !a.IsHuman() {
		return nil, errors.New("only a human can force a transition")
	}
	_, err := p.Log.Transact(func(events []eventlog.Event) ([]eventlog.Event, error) {
		s, err := p.fold(events)
		if err != nil {
			return nil, err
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
		if !m.Force {
			if err := p.checkTransition(s, t, tr, w.Statuses[tr.To]); err != nil {
				return nil, err
			}
		}
		e, err := p.event(a, TypeTaskMoved, t.ID, TaskMoved{
			From: t.Status, To: m.To, Note: m.Note, Override: override, Forced: m.Force,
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
	return s.Task(m.ID)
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

// An Option is one transition that a task can do from its current status,
// with the causes that stop the actor at this time.
type Option struct {
	Transition profile.Transition
	Blocked    []string
}

// Options returns the transitions from the current status of task t, and for
// each one the causes that stop actor a at this time.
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
		out = append(out, o)
	}
	return out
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

// checkTransition does a check of each validator of tr. It refuses the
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
		default:
			errs = append(errs, fmt.Errorf("validator %q: %w", v.Kind(), ErrNotImplemented))
		}
	}
	if len(tr.Actions) > 0 {
		errs = append(errs, fmt.Errorf("actions %s: %w", strings.Join(tr.Actions, ", "), ErrNotImplemented))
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
