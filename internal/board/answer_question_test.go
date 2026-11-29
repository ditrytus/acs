package board

import (
	"errors"
	"testing"

	"github.com/ditrytus/acs/internal/eventlog"
)

func askedTwice(t *testing.T) (p *Project, b *fakeBackend, id string, first int) {
	t.Helper()
	p = personal(t)
	b = &fakeBackend{name: "fake", startRef: "workspace:1"}
	p.spawnBackend = b
	task := mustCreate(t, p, "work")
	mustMove(t, p, coordinator, task.ID, "in-progress")
	mustAsk(t, p, developer, task.ID, "which colour?")
	first = stateTask(t, p, task.ID).AskSequence()
	if _, err := p.AnswerTask(human, task.ID, "green"); err != nil {
		t.Fatal(err)
	}
	mustAsk(t, p, developer, task.ID, "which size?")
	return p, b, task.ID, first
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
	p, b, id, first := askedTwice(t)
	before := len(stateTask(t, p, id).Events)
	b.startCalled = false

	_, err := p.AnswerTask(human, id, "blue", Question(first))
	if !errors.Is(err, ErrQuestionClosed) || err.Error() != "that question was already answered; the task now asks another" {
		t.Errorf("err = %v", err)
	}
	if after := len(stateTask(t, p, id).Events); after != before || b.startCalled {
		t.Errorf("events %d -> %d, spawned = %v; want nothing done", before, after, b.startCalled)
	}
}

func TestAnswerRefusesAClosedQuestionOfATaskThatWaitsNoMore(t *testing.T) {
	p, _, id, first := askedTwice(t)
	if _, err := p.AnswerTask(human, id, "large"); err != nil {
		t.Fatal(err)
	}

	_, err := p.AnswerTask(human, id, "blue", Question(first))
	if !errors.Is(err, ErrQuestionClosed) || err.Error() != "that question was already answered" {
		t.Errorf("err = %v", err)
	}
}

func TestAnswerAcceptsTheOpenQuestion(t *testing.T) {
	p, _, id, _ := askedTwice(t)
	answered, err := p.AnswerTask(human, id, "large", Question(stateTask(t, p, id).AskSequence()))
	if err != nil {
		t.Fatal(err)
	}
	if answered.Status != "in-progress" || answered.LastNote != "large" {
		t.Errorf("answered task = %+v", answered)
	}
}

func TestAnswerRefusesAQuestionThatClosesWhileItsSpawnRuns(t *testing.T) {
	p := personal(t)
	b := &fakeBackend{name: "fake", startRef: "workspace:1"}
	p.spawnBackend = b
	task := mustCreate(t, p, "work")
	mustMove(t, p, coordinator, task.ID, "in-progress")
	mustAsk(t, p, developer, task.ID, "which colour?")
	first := stateTask(t, p, task.ID).AskSequence()
	b.onStart = func(SpawnPlan) {
		b.onStart = nil
		// AnswerTask here would wait for the lock that this spawn holds.
		if _, err := p.transact(func(*State) ([]eventlog.Event, error) {
			e, err := p.event(human, TypeTaskAnswered, task.ID, TaskAnswered{From: "awaiting-decision", To: "in-progress", Answer: "green"})
			return []eventlog.Event{e}, err
		}); err != nil {
			t.Error(err)
		}
		mustAsk(t, p, developer, task.ID, "which size?")
	}

	_, err := p.AnswerTask(human, task.ID, "blue", Question(first))
	if !errors.Is(err, ErrQuestionClosed) {
		t.Errorf("err = %v, want ErrQuestionClosed", err)
	}
	if got := stateTask(t, p, task.ID); got.LastNote != "which size?" {
		t.Errorf("last note = %q, want the second question still open", got.LastNote)
	}
}
