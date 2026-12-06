package board

import (
	"strings"
	"testing"
	"time"
)

// staleClock makes p's log and its wait share one clock that a test moves.
func staleClock(p *Project) *time.Time {
	now := time.Date(2026, 9, 30, 12, 0, 0, 0, time.UTC)
	p.Log.Now = func() time.Time { return now }
	p.now = func() time.Time { return now }
	return &now
}

func staleTask(t *testing.T, p *Project, status string) string {
	t.Helper()
	task := mustCreate(t, p, "work")
	forceStatus(t, p, task.ID, status)
	return task.ID
}

func waitOnce(t *testing.T, p *Project, after int) WaitResult {
	t.Helper()
	res, err := p.Wait(human, WaitOptions{After: after, AfterSet: true, Poll: fastPoll, Timeout: 200 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func TestWaitReportsAStaleTaskOncePerSilence(t *testing.T) {
	t.Parallel()
	p := personal(t)
	now := staleClock(p)
	id := staleTask(t, p, "in-progress")
	injectEvent(t, p, "developer", TypeSessionStarted, id, SessionStarted{SessionID: "s1"})
	*now = now.Add(5 * time.Minute)
	injectEvent(t, p, "developer", TypeSessionStopped, id, SessionStopped{SessionID: "s1"})
	after := lastSeqNow(t, p)

	*now = now.Add(19 * time.Minute)
	if res := waitOnce(t, p, after); len(res.Stale) != 0 {
		t.Fatalf("stale after 19m of silence: %+v", res.Stale)
	}

	*now = now.Add(6 * time.Minute)
	res := waitOnce(t, p, after)
	if !res.Matched || len(res.Stale) != 1 {
		t.Fatalf("want one stale task at once, got %+v", res)
	}
	want := "stale: " + id + " in in-progress, silent 25m, developer idle since 12:05Z"
	if got := res.Stale[0].String(); got != want {
		t.Errorf("line = %q, want %q", got, want)
	}

	if res := waitOnce(t, p, after); len(res.Stale) != 0 {
		t.Fatalf("second wait repeated the report: %+v", res.Stale)
	}

	injectEvent(t, p, "coordinator", TypeTaskNoted, id, TaskNoted{Text: "still there?"})
	after = lastSeqNow(t, p)
	*now = now.Add(21 * time.Minute)
	if res := waitOnce(t, p, after); len(res.Stale) != 1 {
		t.Fatalf("a new event then more silence must report again, got %+v", res.Stale)
	}
}

func TestResetCursorForgetsReportedStale(t *testing.T) {
	t.Parallel()
	p := personal(t)
	now := staleClock(p)
	id := staleTask(t, p, "in-progress")
	after := lastSeqNow(t, p)
	*now = now.Add(30 * time.Minute)
	if res := waitOnce(t, p, after); len(res.Stale) != 1 {
		t.Fatalf("a task with no session must be stale: %+v", res.Stale)
	}
	if res := waitOnce(t, p, after); len(res.Stale) != 0 {
		t.Fatalf("repeated: %+v", res.Stale)
	}
	if err := p.ResetCursor(human, 0, true); err != nil {
		t.Fatal(err)
	}
	res := waitOnce(t, p, after)
	if len(res.Stale) != 1 || !strings.Contains(res.Stale[0].String(), "developer has no session") {
		t.Fatalf("after --reset-cursor: %+v (task %s)", res.Stale, id)
	}
}

func TestStaleSkipsASessionMidTurnAndAHumanOwner(t *testing.T) {
	t.Parallel()
	p := personal(t)
	now := staleClock(p)
	id := staleTask(t, p, "in-progress")
	injectEvent(t, p, "developer", TypeSessionStarted, id, SessionStarted{SessionID: "s1"})
	reviewID := staleTask(t, p, "review")
	*now = now.Add(48 * time.Hour)

	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	if stale, _ := mustStale(t, p, s, *now); len(stale) != 0 {
		t.Fatalf("a mid-turn session and a human owner are never stale: %+v (review task %s)", stale, reviewID)
	}
}

func TestStaleAfterOverridesTheDefault(t *testing.T) {
	t.Parallel()
	p := personal(t)
	now := staleClock(p)
	staleTask(t, p, "in-progress")
	d := time.Hour
	a := p.Profile.Agents["developer"]
	a.StaleAfter = &d
	p.Profile.Agents["developer"] = a
	*now = now.Add(30 * time.Minute)
	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	stale, next := mustStale(t, p, s, *now)
	if len(stale) != 0 || !next.Equal(now.Add(30*time.Minute)) {
		t.Fatalf("stale = %+v, next = %v; want none, due in 30m", stale, next)
	}
}
