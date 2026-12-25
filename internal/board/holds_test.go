package board

import (
	"strings"
	"testing"

	"github.com/ditrytus/acs/internal/profile"
)

// stopProject is a project whose type of items "stop" has the holds, with a
// task in in-progress that has one open item of the type.
func stopProject(t *testing.T, holds ...profile.Hold) (p *Project, id string, item int) {
	t.Helper()
	p = personal(t)
	stop := remarkType(profile.ActorHuman)
	stop.Holds = holds
	p.Profile.Items["stop"] = stop
	task := mustCreate(t, p, "work")
	mustMove(t, p, coordinator, task.ID, "in-progress")
	item, err := p.OpenItem(developer, task.ID, task.ID, "stop", map[string]string{"text": "wait here"}, false)
	if err != nil {
		t.Fatal(err)
	}
	return p, task.ID, item
}

var (
	leaveCurrent = profile.Hold{Leave: &profile.StatusSet{Current: true}}
	handOver     = Move{To: "review"}
)

// tryMove does the move m of the task id as a.
func tryMove(p *Project, a Actor, id string, m Move) error {
	m.ID = id
	_, err := p.MoveTask(a, m)
	return err
}

func TestWhatAHoldRefuses(t *testing.T) {
	t.Parallel()
	set := func(s profile.StatusSet) *profile.StatusSet { return &s }
	for _, tc := range []struct {
		name string
		hold profile.Hold
		held bool
	}{
		{"leave the current status", leaveCurrent, true},
		{"leave a listed status", profile.Hold{Leave: set(profile.StatusSet{Statuses: []string{"in-progress"}})}, true},
		{"leave another status", profile.Hold{Leave: set(profile.StatusSet{Statuses: []string{"new"}})}, false},
		{"leave a category", profile.Hold{Leave: set(profile.StatusSet{Category: profile.CategoryActive})}, true},
		{"enter a listed status", profile.Hold{Enter: set(profile.StatusSet{Statuses: []string{"review"}})}, true},
		{"enter the set it is in", profile.Hold{Enter: set(profile.StatusSet{Category: profile.CategoryActive})}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			p, id, _ := stopProject(t, tc.hold)
			err := tryMove(p, developer, id, handOver)
			switch {
			case tc.held && (err == nil || !strings.Contains(err.Error(), "held by the open item stop #")):
				t.Errorf("move = %v, want a refusal that names the item", err)
			case !tc.held && err != nil:
				t.Errorf("move = %v, want it to pass", err)
			}
		})
	}
}

func TestAHeldMoveIsInTheOptionsAndPassesWithForce(t *testing.T) {
	t.Parallel()
	p, id, _ := stopProject(t, leaveCurrent)
	for _, a := range []Actor{developer, human} {
		s, err := p.State()
		if err != nil {
			t.Fatal(err)
		}
		for _, o := range p.Options(s, s.Tasks[id], a) {
			held := strings.Contains(strings.Join(o.Blocked, "\n"), "held by the open item stop")
			// The ask and the answer move a task away and back, so no item
			// holds them.
			if held != (o.Verb == "") {
				t.Errorf("%s: option %s %s: held = %v", a.Name, o.Verb, o.Transition.To, held)
			}
		}
	}
	if err := tryMove(p, human, id, handOver); err == nil {
		t.Error("a plain move of the human must be refused")
	}
	if err := tryMove(p, human, id, Move{To: "review", Force: true}); err != nil {
		t.Errorf("the force of the human: %v", err)
	}
}

func TestAMoveThatIgnoresHoldsPasses(t *testing.T) {
	t.Parallel()
	p, id, _ := stopProject(t, leaveCurrent)
	w := p.Profile.Workflows["delivery"]
	tr := w.Transitions.ByName["hand-over"]
	tr.IgnoresHolds, tr.Actions = true, nil
	w.Transitions.ByName["hand-over"] = tr
	if err := tryMove(p, developer, id, handOver); err != nil {
		t.Error(err)
	}
}

// An open item holds what its type says at the time of the move.
func TestAHoldThatTheTypeLosesAppliesNoMore(t *testing.T) {
	t.Parallel()
	p, id, item := stopProject(t, leaveCurrent)
	p.Profile.Items["stop"].Holds = nil
	if err := tryMove(p, human, id, handOver); err != nil {
		t.Fatal(err)
	}
	if !taskState(t, p, id).Item(item).Open() {
		t.Error("the item must stay open")
	}
}

func TestAMoveIntoADoneStatusWithdrawsTheOpenItems(t *testing.T) {
	t.Parallel()
	p, id, item := stopProject(t, leaveCurrent)
	if err := p.AssumeTask(developer, id, id, "a default"); err != nil {
		t.Fatal(err)
	}
	if err := tryMove(p, human, id, Move{To: "dropped", Force: true}); err != nil {
		t.Fatal(err)
	}
	task := taskState(t, p, id)
	if open := task.OpenItems(); len(open) != 0 {
		t.Errorf("open items = %d, want none", len(open))
	}
	if got := p.ItemState(task.Item(item)); got != "withdrawn" {
		t.Errorf("state = %q, want withdrawn", got)
	}
}

func TestOnlyATypeThatSaysSoLetsTheOpenerChooseTheHold(t *testing.T) {
	t.Parallel()
	p, id, _ := stopProject(t, leaveCurrent)
	if _, err := p.OpenItem(developer, id, id, "stop", map[string]string{"text": "x"}, true); err == nil {
		t.Error("a type without the key hold must refuse the choice")
	}
}

// An item can open after a move did its checks, while a validator or an action
// of the move runs.
func TestAnItemThatOpensDuringAMoveHoldsIt(t *testing.T) {
	t.Parallel()
	p, id, item := stopProject(t, leaveCurrent)
	before, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	before.Tasks[id].Items = nil
	err = tryMove(p, developer, id, Move{To: "review", read: func() (*State, error) { return before, nil }})
	if err == nil || !strings.Contains(err.Error(), "held by the open item stop #") {
		t.Errorf("move = %v, want a refusal that names item #%d", err, item)
	}
	if got := taskState(t, p, id).Status; got != "in-progress" {
		t.Errorf("status = %s, want in-progress", got)
	}
}
