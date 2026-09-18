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
	LastNote  string
	Events    []eventlog.Event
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
			Created: e.Time, Since: e.Time, Events: []eventlog.Event{e},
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
		t.Status, t.Since = d.To, e.Time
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
	}
	return nil
}
