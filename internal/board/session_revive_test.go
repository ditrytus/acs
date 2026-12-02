package board

import (
	"context"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ditrytus/acs/internal/harness"
)

// placerBackend is a [fakeBackend] that is also a [Placer].
type placerBackend struct {
	fakeBackend
	titled []PlacedRef
}

func (f *placerBackend) Titled(context.Context, Place) ([]PlacedRef, error) {
	return f.titled, nil
}

// A reviveScope is one place that a session lives: a task's or the project's.
// The same decision serves both, so every case runs on both.
type reviveScope struct {
	name    string
	project func(t *testing.T) *Project
	actor   Actor
	// seed records a session.spawned event at workspace:9, returns the
	// subject of the events, and the command for the scope: acs spawn for a
	// task, acs start for the project.
	seed func(t *testing.T, p *Project) (subject string, run func(b Backend) (SpawnResult, error))
}

var reviveBase = time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC)

func reviveScopes() []reviveScope {
	return []reviveScope{
		{
			name:    "task",
			project: spawnProject,
			actor:   developer,
			seed: func(t *testing.T, p *Project) (string, func(Backend) (SpawnResult, error)) {
				task := spawnableTask(t, p, "in-progress")
				mustRawEvent(t, p, coordinator, reviveBase, TypeSessionSpawned, task.ID, SessionSpawned{Agent: "developer", Name: "acs-test-" + task.ID + "-developer", Backend: "fake", Ref: "workspace:9"})
				p.Log.Now = func() time.Time { return reviveBase.Add(time.Minute) }
				return task.ID, func(b Backend) (SpawnResult, error) {
					return p.Spawn(context.Background(), developer, b, task, t.TempDir(), "", false)
				}
			},
		},
		{
			name:    "project",
			project: startProject,
			actor:   coordinator,
			seed: func(t *testing.T, p *Project) (string, func(Backend) (SpawnResult, error)) {
				mustRawEvent(t, p, human, reviveBase, TypeSessionSpawned, "", SessionSpawned{Agent: "coordinator", Name: "acs-test-coordinator", Backend: "fake", Ref: "workspace:9"})
				p.Log.Now = func() time.Time { return reviveBase.Add(time.Minute) }
				return "", func(b Backend) (SpawnResult, error) {
					return p.Start(context.Background(), human, b, "coordinator", "", false)
				}
			},
		},
	}
}

// sessionStarted records the session.started event of session s-dev, a
// second after the spawn, from the harness process pid (none when 0).
func (sc reviveScope) sessionStarted(t *testing.T, p *Project, subject string, pid int, procStart time.Time) {
	t.Helper()
	mustRawEvent(t, p, sc.actor, reviveBase.Add(time.Second), TypeSessionStarted, subject, SessionStarted{SessionID: "s-dev", PID: pid, PIDStarted: procStart})
	p.Log.Now = func() time.Time { return reviveBase.Add(time.Minute) }
}

func spawnedEvents(t *testing.T, p *Project, subject string) []SessionSpawned {
	t.Helper()
	events, err := p.Log.ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	var out []SessionSpawned
	for _, e := range events {
		if e.ShortType() == TypeSessionSpawned && e.Subject == subject {
			var d SessionSpawned
			if err := e.DecodeData(&d); err != nil {
				t.Fatal(err)
			}
			out = append(out, d)
		}
	}
	return out
}

func TestADeadSessionIsResumedInANewWindow(t *testing.T) {
	t.Parallel()
	procStart := reviveBase.Add(-time.Minute)
	for _, sc := range reviveScopes() {
		t.Run(sc.name+"/process gone", func(t *testing.T) {
			p := sc.project(t)
			p.processStartTimeFunc = fakeProcessTable(map[int]time.Time{})
			subject, run := sc.seed(t, p)
			sc.sessionStarted(t, p, subject, 4242, procStart)
			b := &fakeBackend{name: "fake", startRef: "workspace:30", closeResult: CloseClosed}
			b.onStart = reportSessionStart(t, p, sc.actor, subject)

			res, err := run(b)
			if err != nil {
				t.Fatal(err)
			}
			if !res.Resumed || res.SessionID != "s-dev" || res.Ref != "workspace:30" || res.Reused {
				t.Fatalf("result = %+v, want a resumed session of s-dev in workspace:30", res)
			}
			if want := []string{"close:workspace:9", "start"}; !slices.Equal(b.calls, want) {
				t.Errorf("calls = %v, want %v: the old window closes before the new one opens", b.calls, want)
			}
			if b.startPlan.ResumeSessionID != "s-dev" || !strings.HasPrefix(b.startPlan.Message, restoredMessage) {
				t.Errorf("plan = %+v, want a resume of s-dev with the restored message", b.startPlan)
			}
			script, err := os.ReadFile(b.startPlan.ScriptFile)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(script), "--resume 's-dev'") {
				t.Errorf("script = %q, want the resume argv", script)
			}
			spawned := spawnedEvents(t, p, subject)
			if last := spawned[len(spawned)-1]; !last.Resumed || last.SessionID != "s-dev" {
				t.Errorf("session.spawned = %+v, want resumed: true and the session ID", last)
			}
			if subject != "" {
				s, err := p.State()
				if err != nil {
					t.Fatal(err)
				}
				if sessions := s.Tasks[subject].Sessions; sessions[len(sessions)-1].ResumedFrom != "s-dev" {
					t.Errorf("Sessions = %+v, want the last one resumed from s-dev", sessions)
				}
			}
		})

		for _, reason := range []string{"other", "prompt_input_exit"} {
			t.Run(sc.name+"/ended with "+reason, func(t *testing.T) {
				p := sc.project(t)
				subject, run := sc.seed(t, p)
				sc.sessionStarted(t, p, subject, 0, time.Time{})
				mustRawEvent(t, p, sc.actor, reviveBase.Add(30*time.Second), TypeSessionEnded, subject, SessionEnded{SessionID: "s-dev", Reason: reason})
				p.Log.Now = func() time.Time { return reviveBase.Add(time.Minute) }
				b := &fakeBackend{name: "fake", startRef: "workspace:30", closeResult: CloseClosed}
				b.onStart = reportSessionStart(t, p, sc.actor, subject)

				res, err := run(b)
				if err != nil {
					t.Fatal(err)
				}
				if !res.Resumed || b.startPlan.ResumeSessionID != "s-dev" {
					t.Errorf("result = %+v, plan = %+v, want a resume of s-dev", res, b.startPlan)
				}
			})
		}

		t.Run(sc.name+"/closed by acs", func(t *testing.T) {
			p := sc.project(t)
			subject, run := sc.seed(t, p)
			sc.sessionStarted(t, p, subject, 0, time.Time{})
			injectEvent(t, p, "system", TypeSessionClosed, subject, SessionClosed{Backend: "fake", Ref: "workspace:9", Result: CloseClosed})
			b := &fakeBackend{name: "fake", startRef: "workspace:30", closeResult: CloseClosed}

			res, err := run(b)
			if err != nil {
				t.Fatal(err)
			}
			if res.Resumed || b.startPlan.ResumeSessionID != "" || slices.Contains(b.calls, "close:workspace:9") || !b.startCalled {
				t.Errorf("result = %+v, calls = %v, want a fresh session and no close", res, b.calls)
			}
		})

		t.Run(sc.name+"/no session ID", func(t *testing.T) {
			p := sc.project(t)
			_, run := sc.seed(t, p)
			p.Log.Now = func() time.Time { return reviveBase.Add(time.Hour) }
			b := &fakeBackend{name: "fake", startRef: "workspace:30", closeResult: CloseClosed}

			res, err := run(b)
			if err != nil {
				t.Fatal(err)
			}
			if res.Resumed || b.startPlan.ResumeSessionID != "" || res.Note == "" || !slices.Contains(b.calls, "close:workspace:9") {
				t.Errorf("result = %+v, calls = %v, want a fresh session with a note, after the close", res, b.calls)
			}
		})

		t.Run(sc.name+"/process alive", func(t *testing.T) {
			p := sc.project(t)
			p.processStartTimeFunc = fakeProcessTable(map[int]time.Time{4242: procStart})
			subject, run := sc.seed(t, p)
			sc.sessionStarted(t, p, subject, 4242, procStart)
			b := &fakeBackend{name: "fake", startRef: "workspace:30", findRef: "workspace:9", findFound: true, closeResult: CloseClosed}

			res, err := run(b)
			if sc.name == "project" {
				if err == nil || !strings.Contains(err.Error(), "already has a live session") {
					t.Errorf("err = %v, want acs start to refuse", err)
				}
			} else if err != nil || !res.Reused || res.Ref != "workspace:9" {
				t.Errorf("result = %+v, err = %v, want acs spawn to find the session", res, err)
			}
			if b.startCalled || b.closeCalled {
				t.Errorf("calls = %v, want no start and no close of a live session", b.calls)
			}
		})
	}
}

// TestTheDecisionFindsTheLastSessionOfAProjectAgent has the shape of the log
// of the restart of 2026-10-05: more hook sessions than spawn records, and the
// last hook session, which no spawn record precedes, alive. Pairing the nth
// spawn record with the nth hook session read an older, ended session.
func TestTheDecisionFindsTheLastSessionOfAProjectAgent(t *testing.T) {
	t.Parallel()
	p := startProject(t)
	procStart := reviveBase.Add(-time.Hour)
	p.processStartTimeFunc = fakeProcessTable(map[int]time.Time{777: procStart})
	for i := range 7 {
		at := reviveBase.Add(time.Duration(i) * time.Hour)
		id := "s-" + string(rune('a'+i))
		mustRawEvent(t, p, human, at, TypeSessionSpawned, "", SessionSpawned{Agent: "coordinator", Name: "acs-test-coordinator", Backend: "fake", Ref: "workspace:" + id})
		mustRawEvent(t, p, coordinator, at.Add(time.Second), TypeSessionStarted, "", SessionStarted{SessionID: id})
		mustRawEvent(t, p, coordinator, at.Add(time.Minute), TypeSessionEnded, "", SessionEnded{SessionID: id, Reason: "other"})
	}
	last := reviveBase.Add(8 * time.Hour)
	mustRawEvent(t, p, coordinator, last, TypeSessionStarted, "", SessionStarted{SessionID: "s-h", PID: 777, PIDStarted: procStart})
	p.Log.Now = func() time.Time { return last.Add(time.Minute) }

	b := &fakeBackend{name: "fake", startRef: "workspace:new", closeResult: CloseClosed}
	_, err := p.Start(context.Background(), human, b, "coordinator", "", false)
	if err == nil || !strings.Contains(err.Error(), "already has a live session") {
		t.Fatalf("Start err = %v, want a refusal over the live session", err)
	}
	if b.startCalled || b.closeCalled {
		t.Errorf("calls = %v, want none", b.calls)
	}
}

// TestASessionResumedOutsideAcsRecordsItsProcess proves that a SessionStart
// hook with no ACS_HARNESS_PID finds the harness among its own ancestors, so
// that the session, which cmux or a human brought back, counts as alive.
func TestASessionResumedOutsideAcsRecordsItsProcess(t *testing.T) {
	t.Parallel()
	p := startProject(t)
	procStart := reviveBase.Add(-time.Hour)
	p.processStartTimeFunc = fakeProcessTable(map[int]time.Time{555: procStart})
	p.getenv = func(string) string { return "" }
	p.ancestorsFunc = func() ([]harness.Process, error) {
		return []harness.Process{{PID: 900, Args: "sh -c hook"}, {PID: 555, Args: "claude --resume abc"}, {PID: 1, Args: "login"}}, nil
	}
	if err := p.RecordHook(coordinator, "", harness.HookSessionStart, harness.HookData{SessionID: "s-hand"}); err != nil {
		t.Fatal(err)
	}
	events, err := p.Log.ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	var d SessionStarted
	if err := events[len(events)-1].DecodeData(&d); err != nil {
		t.Fatal(err)
	}
	if d.PID != 555 || !d.PIDStarted.Equal(procStart) {
		t.Fatalf("session.started = %+v, want the process 555", d)
	}
	if got := p.decide(projectEvents(events), "coordinator"); got.Kind != sessionAlive {
		t.Errorf("decision = %+v, want alive", got)
	}

	p.processStartTimeFunc = fakeProcessTable(map[int]time.Time{})
	if got := p.decide(projectEvents(events), "coordinator"); got.Kind != sessionDead || got.SessionID != "s-hand" {
		t.Errorf("decision = %+v, want dead once the process is gone", got)
	}
}

// TestEveryWindowOfADeadSessionIsClosedAndOneOpensAtTheFirstPlace proves
// that after a restart, when one title names two workspaces, both close, and
// the new one starts where the first one was.
func TestEveryWindowOfADeadSessionIsClosedAndOneOpensAtTheFirstPlace(t *testing.T) {
	t.Parallel()
	for _, sc := range reviveScopes() {
		t.Run(sc.name, func(t *testing.T) {
			p := sc.project(t)
			p.processStartTimeFunc = fakeProcessTable(map[int]time.Time{})
			subject, run := sc.seed(t, p)
			sc.sessionStarted(t, p, subject, 4242, reviveBase.Add(-time.Minute))
			b := &placerBackend{titled: []PlacedRef{{Ref: "workspace:3", Position: 4}, {Ref: "workspace:7", Position: 6}}}
			b.name, b.startRef, b.closeResult = "fake", "workspace:30", CloseClosed
			b.onStart = reportSessionStart(t, p, sc.actor, subject)

			if _, err := run(b); err != nil {
				t.Fatal(err)
			}
			if want := []string{"close:workspace:3", "close:workspace:7", "close:workspace:9", "start"}; !slices.Equal(b.calls, want) {
				t.Errorf("calls = %v, want %v", b.calls, want)
			}
			if b.startPlan.Position != 4 {
				t.Errorf("Position = %d, want the first window's place, 4", b.startPlan.Position)
			}
			if n := len(b.startPlans); n != 1 {
				t.Errorf("Start was called %d times, want 1", n)
			}
		})
	}
}

// TestAResumeThatNeverStartsFallsBackToAFreshSession proves that a resumed
// window that sends no session.started is closed, a fresh session starts,
// and the task says so.
func TestAResumeThatNeverStartsFallsBackToAFreshSession(t *testing.T) {
	t.Parallel()
	for _, sc := range reviveScopes() {
		t.Run(sc.name, func(t *testing.T) {
			p := sc.project(t)
			p.processStartTimeFunc = fakeProcessTable(map[int]time.Time{})
			subject, run := sc.seed(t, p)
			sc.sessionStarted(t, p, subject, 4242, reviveBase.Add(-time.Minute))
			b := &fakeBackend{name: "fake", startRef: "workspace:30", closeResult: CloseClosed}

			res, err := run(b)
			if err != nil {
				t.Fatal(err)
			}
			if res.Resumed || res.Note != "could not be resumed; started fresh" {
				t.Errorf("result = %+v, want a fresh session with the note", res)
			}
			if want := []string{"close:workspace:9", "start", "close:workspace:30", "start"}; !slices.Equal(b.calls, want) {
				t.Errorf("calls = %v, want %v", b.calls, want)
			}
			if len(b.startPlans) != 2 || b.startPlans[0].ResumeSessionID != "s-dev" || b.startPlans[1].ResumeSessionID != "" {
				t.Errorf("plans = %+v, want a resume and then a fresh start", b.startPlans)
			}
			if subject == "" {
				return
			}
			s, err := p.State()
			if err != nil {
				t.Fatal(err)
			}
			var noted bool
			for _, e := range s.Tasks[subject].Events {
				if e.ShortType() == TypeTaskNoted && strings.Contains(string(e.Data), "could not be resumed; started fresh") {
					noted = true
				}
			}
			if !noted {
				t.Error("the task has no note about the failed resume")
			}
		})
	}
}
