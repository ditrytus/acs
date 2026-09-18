package board

import (
	"fmt"
	"time"

	"github.com/ditrytus/acs/internal/eventlog"
)

// Short event types. The log adds [eventlog.TypePrefix] to each.
const (
	TypeProjectCreated = "project.created"
	TypeTaskCreated    = "task.created"
	TypeTaskMoved      = "task.moved"
	TypeTaskNoted      = "task.noted"
	TypeTaskAsked      = "task.asked"
	TypeTaskAnswered   = "task.answered"
	TypeApprovalGiven  = "approval.given"
	TypeCheckRan       = "check.ran"
)

// ProjectCreated is the data of a project.created event.
type ProjectCreated struct {
	Name    string `json:"name"`
	Profile string `json:"profile"`
}

// TaskCreated is the data of a task.created event.
type TaskCreated struct {
	ID        string   `json:"id"`
	Title     string   `json:"title"`
	Type      string   `json:"type"`
	Workflow  string   `json:"workflow"`
	Status    string   `json:"status"`
	BlockedBy []string `json:"blocked_by,omitempty"`
	Body      string   `json:"body,omitempty"`
}

// TaskMoved is the data of a task.moved event.
// Override is `true` if the restrict list of the transition does not name
// the human that did it. Forced is `true` if a human skipped the validators.
type TaskMoved struct {
	From     string `json:"from"`
	To       string `json:"to"`
	Note     string `json:"note,omitempty"`
	Override bool   `json:"override,omitempty"`
	Forced   bool   `json:"forced,omitempty"`
}

// TaskNoted is the data of a task.noted event.
type TaskNoted struct {
	Text string `json:"text"`
}

// TaskAsked is the data of a task.asked event. The task goes from the
// active status From to the interrupt status To, of the given Kind.
// Question is the text of a [profile.InterruptDecision]. BlockedBy is the
// task that a [profile.InterruptTask] waits for.
// Override is `true` if the owner of From did not ask, and a human did.
type TaskAsked struct {
	Kind      string `json:"kind"`
	From      string `json:"from"`
	To        string `json:"to"`
	Question  string `json:"question,omitempty"`
	BlockedBy string `json:"blocked_by,omitempty"`
	Override  bool   `json:"override,omitempty"`
}

// TaskAnswered is the data of a task.answered event. The task returns from
// the interrupt status From to the status To that it asked from.
// Auto is `true` if the engine returned the task by itself, because the
// task named in the same [TaskAsked.BlockedBy] got a done status.
// Override is `true` if the coordinator did not answer, and a human did.
type TaskAnswered struct {
	From     string `json:"from"`
	To       string `json:"to"`
	Answer   string `json:"answer,omitempty"`
	Auto     bool   `json:"auto,omitempty"`
	Override bool   `json:"override,omitempty"`
}

// ApprovalGiven is the data of an approval.given event. The event's actor is
// the approval kind that it satisfies: an `approval: human` validator counts
// only the events whose actor is human.
type ApprovalGiven struct {
	Note string `json:"note,omitempty"`
}

// CheckRan is the data of a check.ran event: one run of a check validator's
// command, whether it passed or failed. Output is the tail of the combined
// standard output and standard error: the last 20 lines, 2 KB at most.
type CheckRan struct {
	Command  string `json:"command"`
	Dir      string `json:"dir"`
	Commit   string `json:"commit,omitempty"`
	Pass     bool   `json:"pass"`
	ExitCode int    `json:"exit_code"`
	Duration string `json:"duration"`
	TimedOut bool   `json:"timed_out,omitempty"`
	Output   string `json:"output,omitempty"`
}

// A Task is the current state of one task.
type Task struct {
	ID        string
	Title     string
	Type      string
	Workflow  string
	Status    string
	BlockedBy []string
	Body      string
	Created   time.Time
	Since     time.Time
	SinceSeq  int
	LastNote  string
	ReturnTo  string // the status to return to, while an interrupt status is current
	WaitingOn string // the task that a task interrupt waits for
	Events    []eventlog.Event
}

// ApprovedSince reports whether an approval.given event with actor kind
// exists after the event that put the task in its current status.
func (t *Task) ApprovedSince(kind string) bool {
	for _, e := range t.Events {
		if e.Seq() > t.SinceSeq && e.ShortType() == TypeApprovalGiven && e.Actor == kind {
			return true
		}
	}
	return false
}

// A State is the current state of a project: the fold of its full log.
type State struct {
	Tasks  map[string]*Task
	Order  []string
	Events []eventlog.Event
}

// Task returns the task id, or an error if there is no such task.
func (s *State) Task(id string) (*Task, error) {
	t, ok := s.Tasks[id]
	if !ok {
		return nil, fmt.Errorf("task %s does not exist", id)
	}
	return t, nil
}

// Fold returns the state that the events make, in log order.
func Fold(events []eventlog.Event) (*State, error) {
	s := &State{Tasks: map[string]*Task{}, Events: events}
	for _, e := range events {
		if err := s.apply(e); err != nil {
			return nil, fmt.Errorf("event %s (%s): %w", e.Sequence, e.ShortType(), err)
		}
	}
	return s, nil
}

func (s *State) apply(e eventlog.Event) error {
	switch e.ShortType() {
	case TypeTaskCreated:
		var d TaskCreated
		if err := e.DecodeData(&d); err != nil {
			return err
		}
		if _, dup := s.Tasks[d.ID]; dup {
			return fmt.Errorf("task %s already exists", d.ID)
		}
		s.Tasks[d.ID] = &Task{
			ID: d.ID, Title: d.Title, Type: d.Type, Workflow: d.Workflow,
			Status: d.Status, BlockedBy: d.BlockedBy, Body: d.Body,
			Created: e.Time, Since: e.Time, SinceSeq: e.Seq(), Events: []eventlog.Event{e},
		}
		s.Order = append(s.Order, d.ID)
	case TypeTaskMoved:
		var d TaskMoved
		if err := e.DecodeData(&d); err != nil {
			return err
		}
		t, err := s.Task(e.Subject)
		if err != nil {
			return err
		}
		if t.Status != d.From {
			return fmt.Errorf("task %s is in %s, not %s", t.ID, t.Status, d.From)
		}
		t.Status, t.Since, t.SinceSeq = d.To, e.Time, e.Seq()
		t.Events = append(t.Events, e)
	case TypeTaskNoted:
		var d TaskNoted
		if err := e.DecodeData(&d); err != nil {
			return err
		}
		t, err := s.Task(e.Subject)
		if err != nil {
			return err
		}
		t.LastNote = d.Text
		t.Events = append(t.Events, e)
	case TypeTaskAsked:
		var d TaskAsked
		if err := e.DecodeData(&d); err != nil {
			return err
		}
		t, err := s.Task(e.Subject)
		if err != nil {
			return err
		}
		if t.Status != d.From {
			return fmt.Errorf("task %s is in %s, not %s", t.ID, t.Status, d.From)
		}
		t.Status, t.Since, t.SinceSeq = d.To, e.Time, e.Seq()
		t.ReturnTo, t.WaitingOn = d.From, d.BlockedBy
		if d.Question != "" {
			t.LastNote = d.Question
		}
		t.Events = append(t.Events, e)
	case TypeTaskAnswered:
		var d TaskAnswered
		if err := e.DecodeData(&d); err != nil {
			return err
		}
		t, err := s.Task(e.Subject)
		if err != nil {
			return err
		}
		if t.Status != d.From {
			return fmt.Errorf("task %s is in %s, not %s", t.ID, t.Status, d.From)
		}
		t.Status, t.Since, t.SinceSeq = d.To, e.Time, e.Seq()
		t.ReturnTo, t.WaitingOn = "", ""
		if d.Answer != "" {
			t.LastNote = d.Answer
		}
		t.Events = append(t.Events, e)
	case TypeApprovalGiven:
		var d ApprovalGiven
		if err := e.DecodeData(&d); err != nil {
			return err
		}
		t, err := s.Task(e.Subject)
		if err != nil {
			return err
		}
		t.Events = append(t.Events, e)
	case TypeCheckRan:
		var d CheckRan
		if err := e.DecodeData(&d); err != nil {
			return err
		}
		t, err := s.Task(e.Subject)
		if err != nil {
			return err
		}
		t.Events = append(t.Events, e)
	}
	return nil
}
