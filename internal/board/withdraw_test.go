package board

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/ditrytus/acs/internal/eventlog"
	"github.com/ditrytus/acs/internal/profile"
)

var architectActor = Actor{Name: "architect", Session: "s-arch"}

// assumed makes a task with one assumption by the developer and returns the
// task and the assumption's sequence number.
func assumed(t *testing.T, p *Project) (string, int) {
	t.Helper()
	task := mustCreate(t, p, "work")
	if err := assumeTask(p, developer, "", task.ID, "assuming A"); err != nil {
		t.Fatal(err)
	}
	return task.ID, taskState(t, p, task.ID).Items[0].Seq
}

func taskState(t *testing.T, p *Project, id string) *Task {
	t.Helper()
	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	return s.Tasks[id]
}

func TestWithdrawClosesTheAssumptionAndKeepsTheReason(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name    string
		actor   Actor
		session func(id string) string
	}{
		{"the author's session on the task", developer, func(id string) string { return id }},
		{"the author's session for the project", developer, func(string) string { return "" }},
		{"the human", human, func(string) string { return "" }},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			p := personal(t)
			id, seq := assumed(t, p)

			if err := withdrawAssumption(p, c.actor, c.session(id), id, seq, " the plan changed "); err != nil {
				t.Fatal(err)
			}

			got := taskState(t, p, id)
			a := got.Item(seq)
			if a.Outcome != profile.ItemOutcomeWithdraw || a.ClosedBy != c.actor.Name || a.Note != "the plan changed" {
				t.Errorf("assumption = %+v, want withdrawn by %s with the reason", a, c.actor.Name)
			}
			if open := got.OpenItems(); len(open) != 0 {
				t.Errorf("OpenAssumptions = %v, want none", open)
			}
		})
	}
}

func TestWithdrawRefuses(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name    string
		prepare func(t *testing.T, p *Project, id string, seq int)
		actor   Actor
		session string
		seq     int
		note    string
		want    string
	}{
		{name: "another role", actor: architectActor, note: "x",
			want: "only a developer session on T-1 or for the project, or a human, can withdraw assumption"},
		{name: "the author's role on another task", actor: developer, session: "T-9", note: "x",
			want: "only a developer session on T-1"},
		{name: "the coordinator", actor: coordinator, note: "x", want: "only a developer session"},
		{name: "no reason", actor: developer, note: "  ", want: "needs a note that says why"},
		{name: "a sequence that is not an assumption", actor: developer, seq: 999, note: "x",
			want: "T-1 has no assumption #999"},
		{name: "an acknowledged one", actor: developer, note: "x", want: "it was acknowledged",
			prepare: func(t *testing.T, p *Project, id string, seq int) {
				if err := ackTask(p, human, id, []int{seq}); err != nil {
					t.Fatal(err)
				}
			}},
		{name: "a rejected one", actor: developer, note: "x", want: "it was rejected",
			prepare: func(t *testing.T, p *Project, id string, seq int) {
				if err := rejectAssumption(p, human, id, seq, "no"); err != nil {
					t.Fatal(err)
				}
			}},
		{name: "a withdrawn one", actor: human, note: "x", want: "it was withdrawn",
			prepare: func(t *testing.T, p *Project, id string, seq int) {
				if err := withdrawAssumption(p, developer, id, id, seq, "first"); err != nil {
					t.Fatal(err)
				}
			}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			p := personal(t)
			id, seq := assumed(t, p)
			if c.prepare != nil {
				c.prepare(t, p, id, seq)
			}
			if c.seq != 0 {
				seq = c.seq
			}
			before := len(taskState(t, p, id).events)

			err := withdrawAssumption(p, c.actor, c.session, id, seq, c.note)

			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("err = %v, want one with %q", err, c.want)
			}
			if after := len(taskState(t, p, id).events); after != before {
				t.Errorf("a refusal recorded %d events", after-before)
			}
		})
	}
}

func TestOnlyTheHumanWithdrawsTheHumansAssumption(t *testing.T) {
	t.Parallel()
	p := personal(t)
	task := mustCreate(t, p, "work")
	if err := assumeTask(p, human, "", task.ID, "assuming A"); err != nil {
		t.Fatal(err)
	}
	seq := taskState(t, p, task.ID).Items[0].Seq

	err := withdrawAssumption(p, developer, task.ID, task.ID, seq, "x")

	want := fmt.Sprintf("only a human can withdraw assumption #%d; you are developer on %s", seq, task.ID)
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("err = %v, want one with %q", err, want)
	}
}

func TestAWithdrawnAssumptionCannotBeAckedOrRejected(t *testing.T) {
	t.Parallel()
	p := personal(t)
	id, first := assumed(t, p)
	if err := assumeTask(p, developer, "", id, "assuming B"); err != nil {
		t.Fatal(err)
	}
	if err := withdrawAssumption(p, developer, id, id, first, "out of date"); err != nil {
		t.Fatal(err)
	}

	if err := ackTask(p, human, id, []int{first}); err == nil {
		t.Error("a withdrawn assumption was acknowledged")
	}
	if err := rejectAssumption(p, human, id, first, "no"); err == nil {
		t.Error("a withdrawn assumption was rejected")
	}
	if err := ackTask(p, human, id, nil); err != nil {
		t.Fatal(err)
	}

	got := taskState(t, p, id)
	if a := got.Item(first); a.Outcome != profile.ItemOutcomeWithdraw {
		t.Errorf("first = %+v, want withdrawn and not acked", a)
	}
	if second := got.Items[1]; second.Outcome != outcomeAcknowledge {
		t.Errorf("second = %+v, want acked", second)
	}
}

func TestAWithdrawnAssumptionLeavesTheBoard(t *testing.T) {
	t.Parallel()
	p := personal(t)
	id, seq := assumed(t, p)
	if err := withdrawAssumption(p, developer, id, id, seq, "out of date"); err != nil {
		t.Fatal(err)
	}
	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	if out := unwrap(p.RenderState(s)); strings.Contains(out, "### Assumptions") {
		t.Errorf("a withdrawn assumption is still on the board:\n%s", out)
	}
	last := s.Tasks[id].events[len(s.Tasks[id].events)-1]
	if got := Describe(last); !strings.Contains(got, "developer closed item #") || !strings.HasSuffix(got, "out of date") {
		t.Errorf("Describe = %q", got)
	}
}

// TestALogWithNoWithdrawalFoldsAsBefore folds a log that an acs without
// withdrawals wrote. A BOARD.log from an earlier version must continue to
// fold.
func TestALogWithNoWithdrawalFoldsAsBefore(t *testing.T) {
	t.Parallel()
	checkFoldedAssumptions(t, "testdata/assumptions/before-withdraw.log", []Item{
		oldItem(3, "assume A", outcomeAcknowledge, "human", ""),
		oldItem(4, "assume B", outcomeReject, "human", "not B"),
		oldItem(5, "assume C", "", "", ""),
	})
}

// TestTheFirstCloseOfAnAssumptionWins folds the log that a binary without
// withdrawals can write: it shows a withdrawn assumption as open, so it can
// acknowledge or reject it.
func TestTheFirstCloseOfAnAssumptionWins(t *testing.T) {
	t.Parallel()
	checkFoldedAssumptions(t, "testdata/assumptions/closed-twice.log", []Item{
		oldItem(3, "assume A", profile.ItemOutcomeWithdraw, "developer", "A is out of date"),
		oldItem(4, "assume B", profile.ItemOutcomeWithdraw, "developer", "B is out of date"),
		oldItem(5, "assume C", outcomeAcknowledge, "human", ""),
	})
}

// oldItem is the item that an assumption of the developer in an old log folds
// to.
func oldItem(seq int, text, outcome, closedBy, note string) Item {
	return Item{Seq: seq, Type: assumptionType, Actor: "developer", Args: map[string]string{profile.ItemTextArg: text}, Status: "new", Outcome: outcome, ClosedBy: closedBy, Note: note}
}

func checkFoldedAssumptions(t *testing.T, log string, want []Item) {
	t.Helper()
	events, err := eventlog.Open(log).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	s, err := foldWith(map[string]string{profile.LegacyAssumption: assumptionType}, events)
	if err != nil {
		t.Fatal(err)
	}
	got := s.Tasks["T-1"].Items
	if len(got) != len(want) {
		t.Fatalf("items = %v, want %d", got, len(want))
	}
	for i := range want {
		if !reflect.DeepEqual(*got[i], want[i]) {
			t.Errorf("item %d = %+v, want %+v", i, *got[i], want[i])
		}
	}
}

func TestAWithdrawalDoesNotEndTheCoordinatorsWait(t *testing.T) {
	t.Parallel()
	p := personal(t)
	id, seq := assumed(t, p)
	if err := withdrawAssumption(p, developer, id, id, seq, "out of date"); err != nil {
		t.Fatal(err)
	}
	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	events := s.Tasks[id].events
	if last := events[len(events)-1]; unwrap(p.classifyEvent(s, last, profile.ActorCoordinator)) {
		t.Errorf("%s wakes the coordinator", last.ShortType())
	}
}
