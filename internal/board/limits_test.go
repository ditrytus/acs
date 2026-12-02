package board

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ditrytus/acs/internal/profile"
)

const namedLimitProfile = `
profile: named
task_types: {feature: delivery, chore: ops}
agents:
  coordinator: {model: opus}
  developer:   {model: sonnet, limit: 2}
triggers:
  conflict: {probe: conflict.sh}
limits:
  in-flight:
    max: 2
    statuses:
      delivery: [building, checking]
      ops:      [rollout]
workflows:
  delivery:
    statuses:
      new:               {category: todo,   owner: coordinator}
      building:          {category: active, owner: developer}
      checking:          {category: active, owner: human}
      review:            {category: active, owner: human}
      awaiting-task:     {category: frozen, interrupt: task}
      awaiting-decision: {category: frozen, interrupt: decision}
      done:              {category: done,   final: true}
    transitions:
      start:    {from: new,      to: building, restrict: [coordinator, human]}
      check:    {from: building, to: checking, restrict: [developer, human]}
      redo:     {from: checking, to: building, restrict: [coordinator, human]}
      present:  {from: checking, to: review,   restrict: [developer, coordinator, human]}
      offer:    {from: building, to: review,   restrict: [developer, human]}
      finish:   {from: review,   to: done,     restrict: [coordinator, human]}
      conflict: {from: review,   to: building, on: conflict, validate: [{blockers: done}]}
  ops:
    statuses:
      new:     {category: todo,   owner: coordinator}
      rollout: {category: active, owner: developer}
      done:    {category: done,   final: true}
    transitions:
      start: {from: new, to: rollout, restrict: [coordinator, human]}
`

func namedLimitProject(t *testing.T) *Project {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "profile.yaml")
	if err := os.WriteFile(path, []byte(namedLimitProfile), 0o644); err != nil {
		t.Fatal(err)
	}
	pollScript(t, dir, "conflict.sh", "exit 0")
	if err := os.MkdirAll(filepath.Join(dir, "agents"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "agents", "developer.md"), []byte("developer prose\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	p := newProject(t, path)
	p.spawnBackend = NewNoneBackend()
	return p
}

func mustStatus(t *testing.T, p *Project, id, want string) {
	t.Helper()
	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	if got := s.Tasks[id].Status; got != want {
		t.Fatalf("%s is in %s, want %s", id, got, want)
	}
}

func TestNamedLimitCountsEveryWorkflowOfItsSet(t *testing.T) {
	t.Parallel()
	p := namedLimitProject(t)
	a := mustCreate(t, p, "a")
	b := mustCreateType(t, p, "b", "chore")
	c := mustCreate(t, p, "c")
	mustMove(t, p, coordinator, a.ID, "building")
	mustMove(t, p, developer, a.ID, "checking")
	mustMove(t, p, coordinator, b.ID, "rollout")

	_, err := p.MoveTask(coordinator, Move{ID: c.ID, To: "building"})
	want := fmt.Sprintf("limit in-flight is full (2 of 2): %s, %s", a.ID, b.ID)
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("err = %v, want it to contain %q", err, want)
	}
}

func TestMoveIsCheckedByTheAgentLimitAndTheNamedLimit(t *testing.T) {
	t.Parallel()
	p := namedLimitProject(t)
	a, b, c := mustCreate(t, p, "a"), mustCreate(t, p, "b"), mustCreate(t, p, "c")
	mustMove(t, p, coordinator, a.ID, "building")
	mustMove(t, p, coordinator, b.ID, "building")

	_, err := p.MoveTask(coordinator, Move{ID: c.ID, To: "building"})
	for _, want := range []string{
		fmt.Sprintf("developer is at its limit (2 of 2): %s, %s", a.ID, b.ID),
		fmt.Sprintf("limit in-flight is full (2 of 2): %s, %s", a.ID, b.ID),
	} {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("err = %v, want it to contain %q", err, want)
		}
	}
}

func TestPollLeavesOutOnlyARefusalThatIsNothingButALimit(t *testing.T) {
	t.Parallel()
	p := namedLimitProject(t)
	blocker := mustCreate(t, p, "blocker")
	alsoBlocked := mustCreate(t, p, "also blocked", blocker.ID)
	onlyFull := mustCreate(t, p, "only full")
	for _, id := range []string{alsoBlocked.ID, onlyFull.ID} {
		mustMove(t, p, human, id, "building")
		mustMove(t, p, human, id, "review")
	}
	for _, title := range []string{"holder", "other holder"} {
		mustMove(t, p, human, mustCreate(t, p, title).ID, "building")
	}

	res, err := p.Poll()
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Moved) != 0 {
		t.Fatalf("Moved = %+v, want none", res.Moved)
	}
	if len(res.Errors) != 1 || !strings.Contains(res.Errors[0].Error(), alsoBlocked.ID+": ") ||
		!strings.Contains(res.Errors[0].Error(), "blocker "+blocker.ID+" is not done") {
		t.Fatalf("Errors = %v, want the one of %s, which names its blocker", res.Errors, alsoBlocked.ID)
	}
}

func TestTwoReturnsDoNotShareOneFreeSlot(t *testing.T) {
	t.Parallel()
	p := namedLimitProject(t)
	blocker := mustCreate(t, p, "blocker")
	mustMove(t, p, human, blocker.ID, "building")
	mustMove(t, p, human, blocker.ID, "review")
	var waiting []string
	for _, title := range []string{"first", "second"} {
		w := mustCreate(t, p, title)
		mustMove(t, p, human, w.ID, "building")
		if _, err := p.AskTask(developer, Ask{ID: w.ID, Text: "wait", BlockedBy: blocker.ID}); err != nil {
			t.Fatal(err)
		}
		waiting = append(waiting, w.ID)
	}
	other := mustCreate(t, p, "other")
	mustMove(t, p, coordinator, other.ID, "building")

	mustMove(t, p, coordinator, blocker.ID, "done")

	mustStatus(t, p, waiting[0], "building")
	mustStatus(t, p, waiting[1], "awaiting-task")
}

func TestPollReportsARefusalOfAnAgentLimitAlone(t *testing.T) {
	t.Parallel()
	p := namedLimitProject(t)
	task := mustCreate(t, p, "work")
	mustMove(t, p, human, task.ID, "building")
	mustMove(t, p, human, task.ID, "review")
	for _, title := range []string{"holder", "other holder"} {
		mustMove(t, p, human, mustCreate(t, p, title).ID, "building")
	}
	p.Profile.Limits = nil

	res, err := p.Poll()
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Errors) != 1 || !strings.Contains(res.Errors[0].Error(), "developer is at its limit (2 of 2)") {
		t.Fatalf("Errors = %v, want the refusal of the agent limit", res.Errors)
	}
}

func TestDeferredReturnTextNamesWhatItWaitsFor(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name    string
		holders int
		change  func(*profile.Profile)
		want    string
	}{
		{"both limits full", 2, func(*profile.Profile) {},
			"returns to building when a developer slot frees and the limit in-flight frees"},
		{"the agent limit alone", 2, func(p *profile.Profile) { p.Limits = nil },
			"returns to building when a developer slot frees"},
		{"only the named limit is full", 2, func(p *profile.Profile) { setAgentLimit(p, 3) },
			"returns to building when the limit in-flight frees"},
		{"room in each", 0, func(*profile.Profile) {},
			"returns to building when a developer slot frees and the limit in-flight frees"},
		{"no limit holds the status", 2, func(p *profile.Profile) {
			p.Limits = nil
			a := p.Agents["developer"]
			a.Limit = nil
			p.Agents["developer"] = a
		}, "returns to building at the next acs poll"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			p := namedLimitProject(t)
			waiting := mustCreate(t, p, "waiting")
			mustMove(t, p, human, waiting.ID, "building")
			mustAsk(t, p, developer, waiting.ID, "which?")
			for range c.holders {
				mustMove(t, p, human, mustCreate(t, p, "holder").ID, "building")
			}
			s := mustState(t, p)
			deferred := *s.Tasks[waiting.ID]
			deferred.Deferred = &DeferredReturn{}
			c.change(p.Profile)

			if got := p.ReturnDeferredText(s, &deferred); got != c.want {
				t.Errorf("text = %q, want %q", got, c.want)
			}
		})
	}
}

func setAgentLimit(p *profile.Profile, limit int) {
	a := p.Agents["developer"]
	a.Limit = &limit
	p.Agents["developer"] = a
}
