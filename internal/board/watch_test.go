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

func stopStdin(t *testing.T, sessionID string, stopHookActive, noRefusalSupport bool) string {
	t.Helper()
	return `{"session_id":"` + sessionID + `","stop_hook_active":` + strconv.FormatBool(stopHookActive) +
		`,"no_refusal_support":` + strconv.FormatBool(noRefusalSupport) + `}`
}

func TestStopWithALiveWaitRecordsNormally(t *testing.T) {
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
	last := s.Events[len(s.Events)-1]
	if last.ShortType() != TypeSessionStopped {
		t.Fatalf("last event type = %q, want %q", last.ShortType(), TypeSessionStopped)
	}
	for _, e := range s.Events {
		if e.ShortType() == TypeSessionUnwatched {
			t.Error("a live wait must never record session.unwatched")
		}
	}
}

func TestStopWithNoLiveWaitRefusesWithTheArmCommand(t *testing.T) {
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
	// plain `acs wait` where to continue.
	want := fakeStopRefusalOutput + "Arm your wait before you end the turn: acs wait"
	if string(output) != want {
		t.Errorf("output = %q, want %q", output, want)
	}

	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	if lastSeq(s.Events) != lastBefore {
		t.Error("a refused stop must not record anything: the turn does not really end")
	}
}

func TestStopWithNoLiveWaitIncludesPollWhenTheProfileHasTriggers(t *testing.T) {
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

func TestStopContinuationWithNoWaitRecordsUnwatchedAndNoRefusal(t *testing.T) {
	p := watchProject(t)
	env := fakeHookEnv(p, "", "coordinator", "s-watch-3")

	output, err := Hook(hookEnv(env), harness.HookStop, []byte(stopStdin(t, "s-watch-3", true, false)))
	if err != nil {
		t.Fatal(err)
	}
	if output != nil {
		t.Errorf("output = %q, want nil: a continuation must not be refused again", output)
	}

	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	var sawStopped, sawUnwatched bool
	for _, e := range s.Events {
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
		t.Error("a continuation must still record the ordinary stop")
	}
	if !sawUnwatched {
		t.Error("a continuation with no live wait must record session.unwatched")
	}
}

// TestAHarnessThatCannotRefuseGoesStraightToUnwatched covers
// [harness.ErrStopRefusalNotSupported]: the engine must not try to refuse
// again or error out, it must let the turn end and flag the human.
func TestAHarnessThatCannotRefuseGoesStraightToUnwatched(t *testing.T) {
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
	for _, e := range s.Events {
		if e.ShortType() == TypeSessionUnwatched {
			sawUnwatched = true
		}
	}
	if !sawUnwatched {
		t.Error("a harness that cannot refuse must still record session.unwatched")
	}
}

func TestStopForAnAgentTypeThatDoesNotWatchIsUnaffected(t *testing.T) {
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
	last := tt.Events[len(tt.Events)-1]
	if last.ShortType() != TypeSessionStopped {
		t.Fatalf("last task event = %+v, want a plain session.stopped", last)
	}
}

func TestNeedsYouShowsAnUnwatchedLineUntilALaterWaitClearsIt(t *testing.T) {
	p := watchProject(t)
	env := fakeHookEnv(p, "", "coordinator", "s-watch-6")

	if _, err := Hook(hookEnv(env), harness.HookStop, []byte(stopStdin(t, "s-watch-6", true, false))); err != nil {
		t.Fatal(err)
	}

	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	needs := p.needsYou(s)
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
	needs = p.needsYou(s)
	if strings.Contains(needs, "### Unwatched") {
		t.Errorf("a live wait for the same agent type must clear the line, even from a different session:\n%s", needs)
	}
}
