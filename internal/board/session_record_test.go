package board

import (
	"slices"
	"testing"
)

// TestPruneSessionRecordsFollowsTheLastStartOrEnd proves that a record is
// stale only when its session did not start again after it ended or after its
// window closed.
func TestPruneSessionRecordsFollowsTheLastStartOrEnd(t *testing.T) {
	t.Parallel()
	start := func(p *Project, t *testing.T, task string) {
		injectEvent(t, p, "developer", TypeSessionStarted, task, SessionStarted{SessionID: sessionOf(t)})
	}
	end := func(p *Project, t *testing.T, task string) {
		injectEvent(t, p, "developer", TypeSessionEnded, task, SessionEnded{SessionID: sessionOf(t)})
	}
	startWithNoTask := func(p *Project, t *testing.T, _ string) {
		start(p, t, "")
	}
	spawn := func(ref string) func(*Project, *testing.T, string) {
		return func(p *Project, t *testing.T, task string) {
			injectEvent(t, p, "coordinator", TypeSessionSpawned, task, SessionSpawned{Agent: "developer", Backend: "cmux", Ref: ref})
		}
	}
	closed := func(ref string) func(*Project, *testing.T, string) {
		return func(p *Project, t *testing.T, task string) {
			injectEvent(t, p, "coordinator", TypeSessionClosed, task, SessionClosed{Backend: "cmux", Ref: ref, Result: CloseClosed})
		}
	}
	type events []func(*Project, *testing.T, string)
	tests := []struct {
		name   string
		events events
		stale  bool
	}{
		{name: "ended", events: events{start, end}, stale: true},
		{name: "ended then started", events: events{start, end, start}},
		{name: "ended, started, ended", events: events{start, end, start, end}, stale: true},
		{name: "window closed", events: events{spawn("w:1"), start, closed("w:1")}, stale: true},
		{name: "resumed after its window closed", events: events{spawn("w:1"), start, closed("w:1"), spawn("w:2"), start}},
		{name: "resumed by hand after its window closed", events: events{spawn("w:1"), start, closed("w:1"), start}},
		{name: "resumed with no task after its window closed", events: events{spawn("w:1"), start, closed("w:1"), startWithNoTask}},
		{
			name:   "window of the resumed session closed",
			events: events{spawn("w:1"), start, closed("w:1"), spawn("w:2"), start, closed("w:2")},
			stale:  true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := personal(t)
			task := mustCreate(t, p, "work")
			for _, event := range tt.events {
				event(p, t, task.ID)
			}
			if err := p.writeSessionRecord(Actor{Name: "developer", Session: sessionOf(t)}, task.ID); err != nil {
				t.Fatal(err)
			}
			s, err := p.State()
			if err != nil {
				t.Fatal(err)
			}

			stale, err := p.PruneSessionRecords(s)
			if err != nil {
				t.Fatal(err)
			}

			var want []string
			if tt.stale {
				want = []string{sessionOf(t) + ".json"}
			}
			if !slices.Equal(stale, want) {
				t.Errorf("stale records = %v, want %v", stale, want)
			}
		})
	}
}
