package board

import (
	"errors"
	"testing"
)

func askedTwice(t *testing.T) (p *Project, b *fakeBackend, id string, first int) {
	t.Helper()
	p = personal(t)
	b = &fakeBackend{name: "fake", startRef: "workspace:1"}
	p.spawnBackend = b
	task := mustCreate(t, p, "work")
	mustMove(t, p, coordinator, task.ID, "in-progress")
	mustAsk(t, p, developer, task.ID, "which colour?")
	first = openQuestion(t, p, task.ID)
	if _, err := p.AnswerTask(human, Answer{ID: task.ID, Text: "green"}); err != nil {
		t.Fatal(err)
	}
	mustAsk(t, p, developer, task.ID, "which size?")
	return p, b, task.ID, first
}

func openQuestion(t *testing.T, p *Project, id string) int {
	t.Helper()
	open := p.Questions(stateTask(t, p, id))
	if len(open) == 0 {
		t.Fatalf("%s has no open question", id)
	}
	return open[0].Seq
}

func stateTask(t *testing.T, p *Project, id string) *Task {
	t.Helper()
	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	task, err := s.Task(id)
	if err != nil {
		t.Fatal(err)
	}
	return task
}

func TestAnswerRefusesAClosedQuestionAndWritesNothing(t *testing.T) {
	t.Parallel()
	p, b, id, first := askedTwice(t)
	before := len(stateTask(t, p, id).events)
	b.startCalled = false

	_, err := p.AnswerTask(human, Answer{ID: id, Text: "blue", Question: first})
	if !errors.Is(err, ErrQuestionClosed) || err.Error() != "that question was already answered; the task now asks another" {
		t.Errorf("err = %v", err)
	}
	if after := len(stateTask(t, p, id).events); after != before || b.startCalled {
		t.Errorf("events %d -> %d, spawned = %v; want nothing done", before, after, b.startCalled)
	}
}

func TestAnswerRefusesAClosedQuestionOfATaskThatWaitsNoMore(t *testing.T) {
	t.Parallel()
	p, _, id, first := askedTwice(t)
	if _, err := p.AnswerTask(human, Answer{ID: id, Text: "large"}); err != nil {
		t.Fatal(err)
	}

	_, err := p.AnswerTask(human, Answer{ID: id, Text: "blue", Question: first})
	if !errors.Is(err, ErrQuestionClosed) || err.Error() != "that question was already answered" {
		t.Errorf("err = %v", err)
	}
}

func TestAnswerAcceptsTheOpenQuestion(t *testing.T) {
	t.Parallel()
	p, _, id, _ := askedTwice(t)
	answered, err := p.AnswerTask(human, Answer{ID: id, Text: "large", Question: openQuestion(t, p, id)})
	if err != nil {
		t.Fatal(err)
	}
	if answered.Status != "in-progress" || len(p.Questions(answered)) != 0 {
		t.Errorf("answered task = %+v", answered)
	}
}

func mustState(t *testing.T, p *Project) *State {
	t.Helper()
	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func eventTypes(task *Task) []string {
	var out []string
	for _, e := range task.events {
		out = append(out, e.ShortType())
	}
	return out
}

func countType(t *Task, typ string) int {
	n := 0
	for _, e := range t.events {
		if e.ShortType() == typ {
			n++
		}
	}
	return n
}
