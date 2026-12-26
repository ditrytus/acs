package board

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestATaskThatWaitsIsNeverStale(t *testing.T) {
	t.Parallel()
	p := personal(t)
	now := staleClock(p)
	id := staleTask(t, p, "in-progress")
	mustAsk(t, p, developer, id, "which colour?")
	*now = now.Add(48 * time.Hour)

	s := mustState(t, p)
	if stale, next := p.Stale(s, *now); len(stale) != 0 || !next.IsZero() {
		t.Errorf("stale = %v, next = %v; want neither", stale, next)
	}
}

// The developer owns the status, and somebody else asked: the answer goes to
// the asker, and the developer is told that its task goes on.
func TestAnAnswerThatEndsAWaitReachesTheOwnerAndTheAsker(t *testing.T) {
	t.Parallel()
	f := newDeliveryFixture(t)
	f.session(t, "architect", "", "workspace:3", 4242)
	f.session(t, "developer", f.task, "workspace:4", 4242)
	if _, err := f.p.AskTask(Actor{Name: "architect"}, Ask{ID: f.task, Text: "which port?"}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.p.AnswerTask(human, Answer{ID: f.task, Text: "8080"}); err != nil {
		t.Fatal(err)
	}
	for _, ref := range []string{"workspace:3", "workspace:4"} {
		if len(f.typed[ref]) != 1 || !strings.Contains(f.typed[ref][0], "question #") {
			t.Errorf("typed into %s = %q, want one pointer", ref, f.typed[ref])
		}
	}
}

func TestTheWithdrawalOfTheOwnerOwesItNoPointer(t *testing.T) {
	t.Parallel()
	f := newDeliveryFixture(t)
	f.session(t, "developer", f.task, "workspace:4", 4242)
	mustAsk(t, f.p, developer, f.task, "which port?")
	open := f.p.Questions(stateTask(t, f.p, f.task))
	if err := f.p.CloseItems(developer, f.task, f.task, "question", []int{open[0].Seq}, "withdraw", "found it"); err != nil {
		t.Fatal(err)
	}
	if len(f.typed) != 0 {
		t.Errorf("typed = %v, want nothing", f.typed)
	}
}

func TestAnAnswerWithSeveralOpenQuestionsNeedsTheNumber(t *testing.T) {
	t.Parallel()
	p := personal(t)
	id := mustCreate(t, p, "work").ID
	mustMove(t, p, coordinator, id, "in-progress")
	mustAsk(t, p, developer, id, "which colour?")
	mustAsk(t, p, developer, id, "which size?")

	if _, err := p.AnswerTask(human, Answer{ID: id, Text: "blue"}); err == nil || !strings.Contains(err.Error(), "--question N") {
		t.Errorf("err = %v, want a refusal that asks for the number", err)
	}
	open := p.Questions(stateTask(t, p, id))
	task, err := p.AnswerTask(human, Answer{ID: id, Text: "large", Question: open[1].Seq})
	if err != nil {
		t.Fatal(err)
	}
	var held []string
	for _, i := range p.HeldBy(task) {
		held = append(held, i.Text())
	}
	if want := []string{"which colour?"}; !slices.Equal(held, want) {
		t.Errorf("held by %q, want %q", held, want)
	}
}

// The question of a task can close between the read of an answer and its write.
func TestAnAnswerThatLosesARaceSaysThatTheQuestionIsClosed(t *testing.T) {
	t.Parallel()
	p := personal(t)
	id := mustCreate(t, p, "work").ID
	mustMove(t, p, coordinator, id, "in-progress")
	mustAsk(t, p, developer, id, "which colour?")
	first := p.Questions(stateTask(t, p, id))[0].Seq
	if _, err := p.AnswerTask(human, Answer{ID: id, Text: "green"}); err != nil {
		t.Fatal(err)
	}

	// answerQuestion is the part of AnswerTask that runs after its read.
	if _, err := p.answerQuestion(human, Answer{ID: id, Text: "blue", Question: first}); !errors.Is(err, ErrQuestionClosed) {
		t.Errorf("err = %v, want ErrQuestionClosed", err)
	}
}

func TestTheOptionsOfTheCoordinatorLetItAsk(t *testing.T) {
	t.Parallel()
	p := personal(t)
	id := mustCreate(t, p, "work").ID
	mustMove(t, p, coordinator, id, "in-progress")
	s := mustState(t, p)
	for _, o := range p.Options(s, s.Tasks[id], coordinator) {
		if o.Verb == "ask" && len(o.Blocked) > 0 {
			t.Errorf("ask is blocked: %q", o.Blocked)
		}
	}
	if _, err := p.AskTask(coordinator, Ask{ID: id, Text: "why?"}); err != nil {
		t.Fatal(err)
	}
}

func TestNoQuestionIsAskedOnAFinishedTask(t *testing.T) {
	t.Parallel()
	p := personal(t)
	id := mustCreate(t, p, "work").ID
	mustMove(t, p, human, id, "dropped")
	if _, err := p.AskTask(human, Ask{ID: id, Text: "why?"}); err == nil || !strings.Contains(err.Error(), "which is final") {
		t.Errorf("err = %v, want a refusal that says the status is final", err)
	}
}

func TestAnAnswerPastAFullLimitPointsTheDeveloper(t *testing.T) {
	t.Parallel()
	f := newDeliveryFixture(t)
	one := 1
	developerAgent := f.p.Profile.Agents["developer"]
	developerAgent.Limit = &one
	f.p.Profile.Agents["developer"] = developerAgent
	f.session(t, "developer", f.task, "workspace:4", 4242)
	mustAsk(t, f.p, developer, f.task, "which port?")
	other := mustCreate(t, f.p, "other").ID
	mustMove(t, f.p, human, other, "in-progress")

	if _, err := f.p.AnswerTask(coordinator, Answer{ID: f.task, Text: "8080"}); err != nil {
		t.Fatal(err)
	}
	if typed := f.typed["workspace:4"]; len(typed) != 1 || !strings.Contains(typed[0], "question #") {
		t.Errorf("typed = %q, want one pointer to the developer", typed)
	}
	_, agents := f.p.LimitCounts(mustState(t, f.p))
	for _, l := range agents {
		if l.Name == "developer" && l.Count != 2 {
			t.Errorf("the developer limit holds %d of %d, want 2 of 1", l.Count, l.Max)
		}
	}
}

// The question that an answer with no number read can close, and another open,
// before its write.
func TestAnAnswerNeverLandsOnAQuestionThatItDidNotRead(t *testing.T) {
	t.Parallel()
	p := personal(t)
	id := mustCreate(t, p, "work").ID
	mustMove(t, p, coordinator, id, "in-progress")
	mustAsk(t, p, developer, id, "which colour?")
	// The first fold is the read of the answer.
	p.onFold = func() {
		p.onFold = nil
		if _, err := p.AnswerTask(human, Answer{ID: id, Text: "green"}); err != nil {
			t.Error(err)
		}
		mustAsk(t, p, developer, id, "delete the data?")
	}

	if _, err := p.AnswerTask(coordinator, Answer{ID: id, Text: "blue"}); !errors.Is(err, ErrQuestionClosed) {
		t.Errorf("err = %v, want ErrQuestionClosed", err)
	}
	open := p.Questions(stateTask(t, p, id))
	if len(open) != 1 || open[0].Text() != "delete the data?" {
		t.Errorf("open questions = %+v, want the one that the answer did not read", open)
	}
}
