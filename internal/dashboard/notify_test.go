package dashboard

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ditrytus/acs/internal/board"
	"github.com/ditrytus/acs/internal/eventlog"
	"github.com/ditrytus/acs/internal/harness"
)

// TestEventViewsNotifyDecision covers the notify decision of D23/ACS-75
// against [fixture]'s own events, by sequence number (see
// testdata/events.golden.json): a task.moved into "review" (owner: human)
// notifies with the task as its title; a task.asked that opens a decision
// interrupt notifies with the question as its text; a session.waiting
// notifies with the wait message as its text; and a item.opened — "not on
// assumptions" — never notifies at all. This is the one decision a human
// cannot try by hand in a headless browser, so it is covered here instead
// (see the task's own acceptance criteria).
func TestEventViewsNotifyDecision(t *testing.T) {
	p, _, _ := fixture(t)
	st, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	views, err := eventViews(p, st, 0)
	if err != nil {
		t.Fatal(err)
	}
	bySeq := map[int]eventView{}
	for _, v := range views {
		bySeq[v.Sequence] = v
	}

	cases := []struct {
		seq                    int
		wantNotify             bool
		wantTitleHas, wantText string
	}{
		{seq: 5, wantNotify: true, wantTitleHas: "prep task"},                 // task.moved D-1 -> review (human)
		{seq: 11, wantNotify: true, wantText: "Claude needs your permission"}, // session.waiting
		{seq: 15, wantNotify: false},                                          // item.opened: never
		{seq: 20, wantNotify: true, wantText: "Use library A or library B?"},  // task.asked (decision)
	}
	for _, c := range cases {
		v, ok := bySeq[c.seq]
		if !ok {
			t.Fatalf("no event #%d in the fixture", c.seq)
		}
		if v.Notify != c.wantNotify {
			t.Errorf("event #%d (%s): notify = %v, want %v", c.seq, v.Type, v.Notify, c.wantNotify)
			continue
		}
		if !c.wantNotify {
			if v.NotifyTitle != "" || v.NotifyText != "" {
				t.Errorf("event #%d must carry no title or text when it does not notify: %+v", c.seq, v)
			}
			continue
		}
		if c.wantTitleHas != "" && !strings.Contains(v.NotifyTitle, c.wantTitleHas) {
			t.Errorf("event #%d: notify_title = %q, want it to contain %q", c.seq, v.NotifyTitle, c.wantTitleHas)
		}
		if c.wantText != "" && v.NotifyText != c.wantText {
			t.Errorf("event #%d: notify_text = %q, want %q", c.seq, v.NotifyText, c.wantText)
		}
	}
}

// watchProfileYAML has one watching agent type, for
// [TestEventViewsNotifyOnUnwatched]: no other test needs watch: true, so it
// stays out of [fixtureProfileYAML].
const watchProfileYAML = `
profile: watch
agents:
  coordinator: {model: opus, scope: project, watch: true}
  developer:   {model: sonnet}
task_types: {feature: delivery}
workflows:
  delivery:
    statuses:
      new:         {category: todo,   owner: coordinator}
      in-progress: {category: active, owner: developer}
      done:        {category: done,   final: true}
    transitions:
      start: {from: new, to: in-progress, restrict: [coordinator, human]}
      finish: {from: in-progress, to: done, restrict: [developer, human]}
`

func watchProject(t *testing.T) *board.Project {
	t.Helper()
	path := filepath.Join(t.TempDir(), "profile.yaml")
	if err := os.WriteFile(path, []byte(watchProfileYAML), 0o644); err != nil {
		t.Fatal(err)
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		t.Fatal(err)
	}
	cfg := board.Config{Name: "watchtest", Prefix: "W", Profile: abs, Checkpoint: board.CheckpointOff, Fixture: true}
	p, err := board.Init(t.TempDir(), cfg, func(string) string { return "" })
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// appendRawEvent appends one event directly, standing in for a real engine
// call the way [fixture]'s own worktree.create example does: some event
// shapes (a session.unwatched with no live wait, a check.ran with a chosen
// output tail) are easier to build directly than to drive through the real
// commands that produce them.
func appendRawEvent(t *testing.T, p *board.Project, typ, subject, actor string, data any) {
	t.Helper()
	if _, err := p.Log.Transact(func(events []eventlog.Event) ([]eventlog.Event, error) {
		e, err := eventlog.New(typ, subject, data)
		if err != nil {
			return nil, err
		}
		e.Actor = actor
		return []eventlog.Event{e}, nil
	}); err != nil {
		t.Fatal(err)
	}
}

// TestEventViewsNotifyOnUnwatched covers the fourth trigger of D23/ACS-75:
// "a watching role with no wait armed" is a session.unwatched event from an
// agent type the profile marks watch: true. An agent type without watch:
// true must not notify, even for the same event type.
func TestEventViewsNotifyOnUnwatched(t *testing.T) {
	p := watchProject(t)
	appendRawEvent(t, p, board.TypeSessionUnwatched, "", "coordinator", board.SessionUnwatched{SessionID: "s-1"})
	appendRawEvent(t, p, board.TypeSessionUnwatched, "", "developer", board.SessionUnwatched{SessionID: "s-2"})

	st, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	views, err := eventViews(p, st, 0)
	if err != nil {
		t.Fatal(err)
	}

	var coordinatorNotified, developerNotified bool
	for _, v := range views {
		if v.Type != board.TypeSessionUnwatched {
			continue
		}
		switch v.Actor {
		case "coordinator":
			coordinatorNotified = v.Notify
			if v.NotifyTitle != "coordinator" {
				t.Errorf("notify_title = %q, want the agent type name", v.NotifyTitle)
			}
		case "developer":
			developerNotified = v.Notify
		}
	}
	if !coordinatorNotified {
		t.Error("a watching agent type's own session.unwatched must notify")
	}
	if developerNotified {
		t.Error("a non-watching agent type's own session.unwatched must not notify")
	}
}

// TestEventOutputCarriesTails checks that a check.ran event's own output,
// and a failed action.ran event's own error tail, reach the
// "output" field of the event, which the summary line never carries in full.
func TestEventOutputCarriesTails(t *testing.T) {
	p, _, id := fixture(t)
	appendRawEvent(t, p, board.TypeCheckRan, id, "human", board.CheckRan{
		Command: "make check", Pass: false, ExitCode: 1, Duration: "1s",
		Output: "line one\nline two",
	})
	appendRawEvent(t, p, board.TypeActionRan, id, "coordinator", board.ActionRan{
		Action: "worktree.create", Pass: false, Duration: "5ms", Error: "exit status 1",
	})

	st, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	views, err := eventViews(p, st, len(mustEvents(t, st))-2)
	if err != nil {
		t.Fatal(err)
	}
	if len(views) != 2 {
		t.Fatalf("got %d events, want 2", len(views))
	}
	if views[0].Type != board.TypeCheckRan || views[0].Output != "line one\nline two" {
		t.Errorf("check.ran output = %q, want the check's own output", views[0].Output)
	}
	if views[1].Type != board.TypeActionRan || views[1].Output != "exit status 1" {
		t.Errorf("action.ran output = %q, want the action's own error", views[1].Output)
	}
}

func TestEventViewsNotifyNamesWhatTheSessionWaitsFor(t *testing.T) {
	p, _, parserID := fixture(t)
	appendRawEvent(t, p, board.TypeSessionWaiting, parserID, "developer",
		board.SessionWaiting{SessionID: "s-9", Tool: "Bash", Kind: harness.WaitPermission})

	st, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	views, err := eventViews(p, st, 0)
	if err != nil {
		t.Fatal(err)
	}
	last := views[len(views)-1]
	if want := "developer waits for a permission to use Bash"; !last.Notify || last.NotifyText != want {
		t.Errorf("notify = %v, text = %q, want %q", last.Notify, last.NotifyText, want)
	}
}

func TestEventViewsNotifyOnAQuestionItem(t *testing.T) {
	p, _, parserID := fixture(t)
	appendRawEvent(t, p, board.TypeItemOpened, parserID, "developer",
		board.ItemOpened{Type: "question", Args: map[string]string{"text": "Which port?"}})

	st, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	views, err := eventViews(p, st, 0)
	if err != nil {
		t.Fatal(err)
	}
	if last := views[len(views)-1]; !last.Notify || last.NotifyText != "Which port?" {
		t.Errorf("the question = notify %v %q, want a notification with its text", last.Notify, last.NotifyText)
	}
}
