package board

import (
	"strings"
	"testing"
	"time"

	"github.com/ditrytus/acs/internal/harness"
)

// quietHarness is an adapter of a harness that says nothing about background
// work.
type quietHarness struct{ harness.Harness }

func (quietHarness) ParseHook(harness.HookKind, []byte) (harness.HookData, error) {
	return harness.HookData{SessionID: "s1"}, nil
}

// endedTurn makes a stale-clock task whose developer ended its turn with
// stop, 25 minutes before the clock's time.
func endedTurn(t *testing.T, p *Project, stop harness.HookData) (id string, now *time.Time) {
	t.Helper()
	now = staleClock(p)
	id = staleTask(t, p, "in-progress")
	developer := Actor{Name: "developer", Session: "s1"}
	stop.SessionID = "s1"
	for _, h := range []struct {
		kind harness.HookKind
		data harness.HookData
	}{
		{harness.HookSessionStart, harness.HookData{SessionID: "s1"}},
		{harness.HookStop, stop},
	} {
		if err := p.RecordHook(developer, id, h.kind, h.data); err != nil {
			t.Fatal(err)
		}
	}
	*now = now.Add(25 * time.Minute)
	return id, now
}

func commandRuns() harness.HookData {
	return harness.HookData{BackgroundReported: true, Background: []harness.BackgroundWork{{Kind: harness.WorkCommand, Text: "make check"}}}
}

func staleAndBackground(t *testing.T, p *Project, now time.Time) (silent, background []StaleView, needs []SilentView) {
	t.Helper()
	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	silent, _ = mustStale(t, p, s, now)
	return silent, mustBackground(t, p, s, now), mustNeedsYouView(t, p, s).Silent
}

func TestASessionWithBackgroundWorkIsListedApartFromTheSilent(t *testing.T) {
	t.Parallel()
	p := personal(t)
	id, now := endedTurn(t, p, commandRuns())

	silent, background, needs := staleAndBackground(t, p, *now)
	if len(silent) != 0 || len(needs) != 0 {
		t.Errorf("silent = %+v, needs you = %+v; want none", silent, needs)
	}
	want := "background: " + id + ` in in-progress, no event for 25m, developer idle since 12:00Z, a background command runs ("make check")`
	if len(background) != 1 || background[0].String() != want {
		t.Errorf("background = %+v, want the line %q", background, want)
	}
}

func TestASessionWithNoKnownBackgroundWorkIsSilent(t *testing.T) {
	t.Parallel()
	quiet, err := quietHarness{}.ParseHook(harness.HookStop, nil)
	if err != nil {
		t.Fatal(err)
	}
	for name, stop := range map[string]harness.HookData{
		"nothing runs":             {BackgroundReported: true},
		"the harness says nothing": quiet,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := personal(t)
			_, now := endedTurn(t, p, stop)
			silent, background, needs := staleAndBackground(t, p, *now)
			if len(silent) != 1 || len(needs) != 1 || len(background) != 0 {
				t.Errorf("silent = %+v, needs you = %+v, background = %+v; want silent only", silent, needs, background)
			}
		})
	}
}

func TestBackgroundWorkFromBeforeATurnDoesNotCount(t *testing.T) {
	t.Parallel()
	p := personal(t)
	id, now := endedTurn(t, p, commandRuns())
	injectEvent(t, p, "developer", TypeSessionPromptQueued, id, SessionPromptQueued{SessionID: "s1"})
	*now = now.Add(25 * time.Minute)

	silent, background, _ := staleAndBackground(t, p, *now)
	if len(silent) != 1 || len(background) != 0 {
		t.Errorf("silent = %+v, background = %+v; want silent only", silent, background)
	}
}

func TestWaitDoesNotEndOnBackgroundWorkAndListsItWhenItEnds(t *testing.T) {
	t.Parallel()
	p := personal(t)
	id, now := endedTurn(t, p, commandRuns())
	after := lastSeqNow(t, p)

	if res := waitOnce(t, p, after); res.Matched {
		t.Fatalf("the wait ended: %+v", res)
	}

	other := staleTask(t, p, "in-progress")
	*now = now.Add(25 * time.Minute)
	res := waitOnce(t, p, lastSeqNow(t, p))
	if len(res.Stale) != 1 || res.Stale[0].Task != other || len(res.Background) != 1 || res.Background[0].Task != id {
		t.Errorf("stale = %+v, background = %+v; want %s silent and %s apart", res.Stale, res.Background, other, id)
	}
}

func TestTheLineOfAStopNamesTheWorkThatItLeaves(t *testing.T) {
	t.Parallel()
	p := personal(t)
	id, _ := endedTurn(t, p, harness.HookData{
		MessageTail: "waiting for the check", BackgroundReported: true,
		Background: []harness.BackgroundWork{
			{Kind: harness.WorkMonitor, Text: "tail -f log"},
			{Kind: harness.WorkSubagent},
			{Kind: harness.WorkScheduled, Text: "look"},
			{Kind: harness.WorkOther},
		},
	})
	events, err := p.Log.ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	line := DescribeWait(events[len(events)-1])
	want := "developer finished a turn on **" + id + `**; a monitor runs ("tail -f log"), a background subagent runs, a prompt is scheduled ("look"), background work runs: waiting for the check`
	if !strings.HasSuffix(line, want) {
		t.Errorf("line = %q, want it to end with %q", line, want)
	}
}
