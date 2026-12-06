package board

import (
	"strconv"
	"strings"
	"testing"

	"github.com/ditrytus/acs/internal/harness"
)

// watchProfile has one watching agent type (coordinator, project-scope) and
// one that does not (developer, task-scope), so a test can tell the two
// apart.
const watchProfile = `
profile: watch
agents:
  coordinator: {model: opus, scope: project, watch: true}
  developer: {model: sonnet}
task_types: {feature: w}
workflows:
  w:
    statuses:
      new:         {category: todo,   owner: coordinator}
      in-progress: {category: active, owner: developer}
      done:        {category: done,   final: true}
    transitions:
      - {from: new, to: in-progress, restrict: coordinator}
      - {from: in-progress, to: done, restrict: developer}
`

func watchProject(t *testing.T) *Project {
	t.Helper()
	return newYamlProject(t, watchProfile)
}

// fakeHookEnv builds the environment of a session that [fakeHarness]
// recognizes, for the watch tests: they need control over the raw Stop hook
// stdin (stop_hook_active, no_refusal_support) that [fullHookEnv]'s
// claude-code environment does not give.
func fakeHookEnv(p *Project, task, agent, session string) map[string]string {
	return map[string]string{
		"ACS_BOARD":           p.Root,
		"ACS_TASK":            task,
		"ACS_AGENT":           agent,
		fakeHarnessSessionVar: session,
	}
}

// stopStdin builds a Stop hook payload for [fakeHarness]. stopHookActive is
// carried through to [fakeHarness.RefuseStop]'s own continuation report,
// but [Project.stopGuard] no longer uses it to decide whether to refuse
// again: that now comes from its own [RefusalRecord], advanced by moving
// sessionID's agent type's cursor between calls (see
// [advanceCoordinatorCursor]).
func stopStdin(t *testing.T, sessionID string, stopHookActive, noRefusalSupport bool) string {
	t.Helper()
	return `{"session_id":"` + sessionID + `","stop_hook_active":` + strconv.FormatBool(stopHookActive) +
		`,"no_refusal_support":` + strconv.FormatBool(noRefusalSupport) + `}`
}

// advanceCoordinatorCursor stands in for the coordinator running `acs wait`
// between two Stop hooks: it adds one event to the log, from a different
// actor, and moves the coordinator's own stored [WaitCursor] to the new end
// of the log, the same way [Project.Wait]'s own caller does when a wait
// returns, matched or not.
func advanceCoordinatorCursor(t *testing.T, p *Project, title string) {
	t.Helper()
	mustCreate(t, p, title)
	events, err := p.Log.ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if err := p.WriteCursor("coordinator", lastSeq(events)); err != nil {
		t.Fatal(err)
	}
}

func TestStopWithALiveWaitRecordsNormally(t *testing.T) {
	t.Parallel()
	p := watchProject(t)
	env := fakeHookEnv(p, "", "coordinator", "s-watch-1")
	stop, err := p.RecordWait(Actor{Name: "coordinator", Session: "s-watch-1"})
	if err != nil {
		t.Fatal(err)
	}
	defer stop()

	output, err := Hook(hookEnv(env), harness.HookStop, []byte(stopStdin(t, "s-watch-1", false, false)))
	if err != nil {
		t.Fatal(err)
	}
	if output != nil {
		t.Errorf("output = %q, want nil: a live wait must not be refused", output)
	}
	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	last := s.events[len(s.events)-1]
	if last.ShortType() != TypeSessionStopped {
		t.Fatalf("last event type = %q, want %q", last.ShortType(), TypeSessionStopped)
	}
	for _, e := range s.events {
		if e.ShortType() == TypeSessionUnwatched {
			t.Error("a live wait must never record session.unwatched")
		}
	}
}

func TestStopWithNoLiveWaitRefusesWithTheArmCommand(t *testing.T) {
	t.Parallel()
	p := watchProject(t)
	env := fakeHookEnv(p, "", "coordinator", "s-watch-2")

	events, err := p.Log.ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	lastBefore := lastSeq(events)

	output, err := Hook(hookEnv(env), harness.HookStop, []byte(stopStdin(t, "s-watch-2", false, false)))
	if err != nil {
		t.Fatal(err)
	}
	// No sequence number: a stored cursor, not this hook, tells the next
	// plain `acs wait` where to continue. No cursor is stored yet, so
	// there is nothing to count either.
	want := fakeStopRefusalOutput + "Arm your wait before you end the turn: acs wait"
	if string(output) != want {
		t.Errorf("output = %q, want %q", output, want)
	}

	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	if lastSeq(s.events) != lastBefore {
		t.Error("a refused stop must not record anything: the turn does not really end")
	}
}

func TestStopWithNoLiveWaitIncludesPollWhenTheProfileHasTriggers(t *testing.T) {
	t.Parallel()
	const withTriggers = watchProfile + `
triggers:
  merged: {probe: triggers/merged.sh}
`
	p := newYamlProject(t, withTriggers)
	env := fakeHookEnv(p, "", "coordinator", "s-watch-poll")

	output, err := Hook(hookEnv(env), harness.HookStop, []byte(stopStdin(t, "s-watch-poll", false, false)))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(output), "--poll 60s") {
		t.Errorf("output = %q, want it to suggest --poll 60s when the profile has triggers", output)
	}
}

// TestStopWithNoLiveWaitNamesTheCountOfPendingEvents covers the refusal text
// once the coordinator already has a stored cursor and events landed after
// it: the reason must tell the session how many, and that a plain `acs
// wait` returns with them at once, instead of the plain arm command.
func TestStopWithNoLiveWaitNamesTheCountOfPendingEvents(t *testing.T) {
	t.Parallel()
	p := watchProject(t)
	env := fakeHookEnv(p, "", "coordinator", "s-watch-pending")

	events, err := p.Log.ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if err := p.WriteCursor("coordinator", lastSeq(events)); err != nil {
		t.Fatal(err)
	}
	task := mustCreate(t, p, "work")                    // one event past the stored cursor
	mustMove(t, p, coordinator, task.ID, "in-progress") // a second one

	output, err := Hook(hookEnv(env), harness.HookStop, []byte(stopStdin(t, "s-watch-pending", false, false)))
	if err != nil {
		t.Fatal(err)
	}
	want := fakeStopRefusalOutput + "2 events wait for you. Run: acs wait. It returns at once with them. " +
		"Handle them, then run it again, and end your turn only when it keeps running."
	if string(output) != want {
		t.Errorf("output = %q, want %q", output, want)
	}
}

// TestStopContinuationAfterProgressIsRefusedAgain covers the story ACS-77
// exists for: a coordinator that ran `acs wait`, and consumed real events,
// between two Stop hooks that both still find no live wait — because the
// wait itself returned at once, having matched something already pending.
// stopGuard must refuse it again, not give up.
func TestStopContinuationAfterProgressIsRefusedAgain(t *testing.T) {
	t.Parallel()
	p := watchProject(t)
	env := fakeHookEnv(p, "", "coordinator", "s-watch-progress")

	first, err := Hook(hookEnv(env), harness.HookStop, []byte(stopStdin(t, "s-watch-progress", false, false)))
	if err != nil {
		t.Fatal(err)
	}
	if first == nil {
		t.Fatal("the first stop with no live wait must be refused")
	}

	advanceCoordinatorCursor(t, p, "work")

	second, err := Hook(hookEnv(env), harness.HookStop, []byte(stopStdin(t, "s-watch-progress", true, false)))
	if err != nil {
		t.Fatal(err)
	}
	if second == nil {
		t.Error("a continuation after progress must be refused again, not given up on")
	}

	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range s.events {
		if e.ShortType() == TypeSessionUnwatched {
			t.Error("progress since the last refusal must not record session.unwatched")
		}
	}
}

// TestStopContinuationWithNoProgressGivesUpAndRecordsUnwatched covers the
// real lapse: a second Stop hook, still with no live wait, whose stored
// cursor did not move since the first refusal. This is what
// [Project.RecordUnwatched] exists for.
func TestStopContinuationWithNoProgressGivesUpAndRecordsUnwatched(t *testing.T) {
	t.Parallel()
	p := watchProject(t)
	env := fakeHookEnv(p, "", "coordinator", "s-watch-3")

	first, err := Hook(hookEnv(env), harness.HookStop, []byte(stopStdin(t, "s-watch-3", false, false)))
	if err != nil {
		t.Fatal(err)
	}
	if first == nil {
		t.Fatal("the first stop with no live wait must be refused")
	}

	output, err := Hook(hookEnv(env), harness.HookStop, []byte(stopStdin(t, "s-watch-3", true, false)))
	if err != nil {
		t.Fatal(err)
	}
	if output != nil {
		t.Errorf("output = %q, want nil: no progress since the last refusal must not be refused again", output)
	}

	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	var sawStopped, sawUnwatched bool
	for _, e := range s.events {
		switch e.ShortType() {
		case TypeSessionStopped:
			sawStopped = true
		case TypeSessionUnwatched:
			sawUnwatched = true
			if e.Actor != "coordinator" || e.ActorSession != "s-watch-3" {
				t.Errorf("session.unwatched actor/session = %s/%s, want coordinator/s-watch-3", e.Actor, e.ActorSession)
			}
		}
	}
	if !sawStopped {
		t.Error("giving up must still record the ordinary stop")
	}
	if !sawUnwatched {
		t.Error("a lapse with no progress must record session.unwatched")
	}
}

// TestStopRefusalCeilingGivesUpAfterTooManyInARow covers
// [maxConsecutiveRefusals]: even a session that keeps making progress
// cannot be refused forever, in case a defect elsewhere turns "keeps
// making progress" into its own kind of loop.
func TestStopRefusalCeilingGivesUpAfterTooManyInARow(t *testing.T) {
	t.Parallel()
	p := watchProject(t)
	env := fakeHookEnv(p, "", "coordinator", "s-watch-ceiling")

	for i := range maxConsecutiveRefusals {
		output, err := Hook(hookEnv(env), harness.HookStop, []byte(stopStdin(t, "s-watch-ceiling", i > 0, false)))
		if err != nil {
			t.Fatal(err)
		}
		if output == nil {
			t.Fatalf("refusal %d of %d must still be refused", i+1, maxConsecutiveRefusals)
		}
		advanceCoordinatorCursor(t, p, "work")
	}

	output, err := Hook(hookEnv(env), harness.HookStop, []byte(stopStdin(t, "s-watch-ceiling", true, false)))
	if err != nil {
		t.Fatal(err)
	}
	if output != nil {
		t.Error("output != nil, want the ceiling to give up even with progress still being made")
	}

	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	var sawUnwatched bool
	for _, e := range s.events {
		if e.ShortType() == TypeSessionUnwatched {
			sawUnwatched = true
		}
	}
	if !sawUnwatched {
		t.Error("the ceiling must still record session.unwatched")
	}
}

// TestAHarnessThatCannotRefuseGoesStraightToUnwatched covers
// [harness.ErrStopRefusalNotSupported]: the engine must not try to refuse
// again or error out, it must let the turn end and flag the human.
func TestAHarnessThatCannotRefuseGoesStraightToUnwatched(t *testing.T) {
	t.Parallel()
	p := watchProject(t)
	env := fakeHookEnv(p, "", "coordinator", "s-watch-4")

	output, err := Hook(hookEnv(env), harness.HookStop, []byte(stopStdin(t, "s-watch-4", false, true)))
	if err != nil {
		t.Fatal(err)
	}
	if output != nil {
		t.Errorf("output = %q, want nil: nothing to print when the harness cannot refuse", output)
	}
	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	var sawUnwatched bool
	for _, e := range s.events {
		if e.ShortType() == TypeSessionUnwatched {
			sawUnwatched = true
		}
	}
	if !sawUnwatched {
		t.Error("a harness that cannot refuse must still record session.unwatched")
	}
}

func TestStopForAnAgentTypeThatDoesNotWatchIsUnaffected(t *testing.T) {
	t.Parallel()
	p := watchProject(t)
	task := mustCreate(t, p, "work")
	mustMove(t, p, coordinator, task.ID, "in-progress")
	env := fakeHookEnv(p, task.ID, "developer", "s-watch-5")

	output, err := Hook(hookEnv(env), harness.HookStop, []byte(stopStdin(t, "s-watch-5", false, false)))
	if err != nil {
		t.Fatal(err)
	}
	if output != nil {
		t.Errorf("output = %q, want nil: developer does not watch", output)
	}
	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	tt, err := s.Task(task.ID)
	if err != nil {
		t.Fatal(err)
	}
	last := tt.events[len(tt.events)-1]
	if last.ShortType() != TypeSessionStopped {
		t.Fatalf("last task event = %+v, want a plain session.stopped", last)
	}
}

func TestNeedsYouShowsAnUnwatchedLineUntilALaterWaitClearsIt(t *testing.T) {
	t.Parallel()
	p := watchProject(t)
	env := fakeHookEnv(p, "", "coordinator", sessionOf(t))

	if _, err := Hook(hookEnv(env), harness.HookStop, []byte(stopStdin(t, sessionOf(t), false, false))); err != nil {
		t.Fatal(err)
	}
	if _, err := Hook(hookEnv(env), harness.HookStop, []byte(stopStdin(t, sessionOf(t), true, false))); err != nil {
		t.Fatal(err)
	}

	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	needs := mustNeedsYou(t, p, s)
	if !strings.Contains(needs, "### Unwatched") || !strings.Contains(needs, "The coordinator runs with no wait armed since") {
		t.Errorf("Needs you has no unwatched line:\n%s", needs)
	}

	stop, err := p.RecordWait(Actor{Name: "coordinator", Session: "s-watch-7"})
	if err != nil {
		t.Fatal(err)
	}
	defer stop()

	s, err = p.State()
	if err != nil {
		t.Fatal(err)
	}
	needs = mustNeedsYou(t, p, s)
	if strings.Contains(needs, "### Unwatched") {
		t.Errorf("a live wait for the same agent type must clear the line, even from a different session:\n%s", needs)
	}
}
