package board

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/ditrytus/acs/internal/harness"
	"github.com/ditrytus/acs/internal/profile"
)

// deadSessionTask returns a task in progress whose log holds a live
// developer session at workspace:9, started with the harness process pid
// (none when pid is 0).
func deadSessionTask(t *testing.T, p *Project, pid int, procStart time.Time) *Task {
	t.Helper()
	task := spawnableTask(t, p, "in-progress")
	at := time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC)
	mustRawEvent(t, p, coordinator, at, TypeSessionSpawned, task.ID, SessionSpawned{Agent: "developer", Name: "acs-test-" + task.ID + "-developer", Backend: "fake", Ref: "workspace:9"})
	mustRawEvent(t, p, developer, at.Add(time.Second), TypeSessionStarted, task.ID, SessionStarted{SessionID: "s-dev", PID: pid, PIDStarted: procStart})
	p.Log.Now = func() time.Time { return at.Add(time.Minute) }
	return task
}

func TestSpawnRestartsASessionWhoseHarnessIsGone(t *testing.T) {
	t.Parallel()
	procStart := time.Date(2026, 1, 1, 8, 59, 0, 0, time.UTC)
	cases := []struct {
		name         string
		table        map[int]time.Time
		pid          int
		wantRestart  bool
		wantStartRun bool
	}{
		{"the pid is gone", map[int]time.Time{}, 4242, true, true},
		{"the pid was reused", map[int]time.Time{4242: procStart.Add(time.Hour)}, 4242, true, true},
		{"the pid is alive", map[int]time.Time{4242: procStart}, 4242, false, false},
		{"no pid was recorded and no process runs for it", map[int]time.Time{}, 0, true, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			p := spawnProject(t)
			p.processStartTimeFunc = fakeProcessTable(c.table)
			p.processTableFunc = func() ([]harness.Process, error) { return nil, nil }
			task := deadSessionTask(t, p, c.pid, procStart)
			b := &fakeBackend{name: "fake", findFound: true, findRef: "workspace:9", startRef: "workspace:30", confirmOK: true, closeResult: CloseClosed}
			b.onStart = reportSessionStart(t, p, developer, task.ID)

			res, err := p.Spawn(context.Background(), developer, b, task, t.TempDir(), "", false)
			if err != nil {
				t.Fatal(err)
			}
			if res.Restarted != c.wantRestart || b.startCalled != c.wantStartRun || b.closeCalled != c.wantRestart {
				t.Fatalf("Restarted = %v, startCalled = %v, closeCalled = %v; want %v", res.Restarted, b.startCalled, b.closeCalled, c.wantRestart)
			}
			if !c.wantRestart {
				if !res.Reused || res.Ref != "workspace:9" {
					t.Errorf("result = %+v, want the found session", res)
				}
				return
			}
			if b.closeRef != "workspace:9" || b.closeTitle != task.ID+" developer" {
				t.Errorf("Close(%q, %q)", b.closeRef, b.closeTitle)
			}
			if res.Reused || res.Ref != "workspace:30" || !res.Resumed || res.SessionID != "s-dev" {
				t.Errorf("result = %+v, want the new session, resumed from s-dev", res)
			}
			s, err := p.State()
			if err != nil {
				t.Fatal(err)
			}
			var ended bool
			for _, e := range s.Tasks[task.ID].events {
				if e.ShortType() == TypeSessionEnded {
					var d SessionEnded
					_ = e.DecodeData(&d)
					ended = d.Reason == "gone"
				}
			}
			if !ended {
				t.Error("no session.ended with reason gone was recorded")
			}
			sessions := s.Tasks[task.ID].Sessions
			if len(sessions) != 2 || !sessions[0].Closed || sessions[1].Ref != "workspace:30" || sessions[1].Closed {
				t.Errorf("Sessions = %+v", sessions)
			}
			if d := decideSession(s.Tasks[task.ID].events, "developer", p.Log.Now(), nil); d.Kind != sessionAlive || d.Ref != "workspace:30" {
				t.Errorf("decideSession = %+v, want the new session alive", d)
			}
		})
	}
}

func TestSpawnRestartsAWorkspaceFoundByTitleWithADeadHarness(t *testing.T) {
	t.Parallel()
	procStart := time.Date(2026, 1, 1, 8, 59, 0, 0, time.UTC)
	p := spawnProject(t)
	p.processStartTimeFunc = fakeProcessTable(map[int]time.Time{})
	task := deadSessionTask(t, p, 4242, procStart)
	mustRawEvent(t, p, developer, time.Date(2026, 1, 1, 9, 0, 30, 0, time.UTC), TypeSessionEnded, task.ID, SessionEnded{SessionID: "s-dev", Reason: "other"})
	p.Log.Now = func() time.Time { return time.Date(2026, 1, 1, 9, 1, 0, 0, time.UTC) }
	b := &fakeBackend{name: "fake", findFound: true, findRef: "workspace:9", startRef: "workspace:31", confirmOK: true, closeResult: CloseClosed}

	res, err := p.Spawn(context.Background(), developer, b, task, t.TempDir(), "", false)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Restarted || !b.closeCalled || !b.startCalled || res.Ref != "workspace:31" {
		t.Errorf("result = %+v, closeCalled = %v, startCalled = %v", res, b.closeCalled, b.startCalled)
	}
}

func TestAgentSpawnActionReportsFoundDeadRestarted(t *testing.T) {
	t.Parallel()
	procStart := time.Date(2026, 1, 1, 8, 59, 0, 0, time.UTC)
	p := spawnProject(t)
	p.processStartTimeFunc = fakeProcessTable(map[int]time.Time{})
	task := deadSessionTask(t, p, 4242, procStart)
	b := &fakeBackend{name: "fake", startRef: "workspace:30", confirmOK: true, closeResult: CloseClosed}
	p.spawnBackend = b

	ran, _, err := p.agentSpawnAction(coordinator, task, profile.Transition{To: "in-progress"})
	if err != nil {
		t.Fatal(err)
	}
	if ran.Spawned != "found dead, restarted" || ran.SpawnRef != "workspace:30" {
		t.Errorf("ActionRan = %+v", ran)
	}
}

func TestLauncherScriptExportsItsOwnPid(t *testing.T) {
	t.Parallel()
	p := spawnProject(t)
	plan, err := p.PlanSpawn(&Task{ID: "T-1", Workflow: "delivery", Status: "in-progress"}, t.TempDir(), "")
	if err != nil {
		t.Fatal(err)
	}
	script, err := launcherScript(plan)
	if err != nil {
		t.Fatal(err)
	}
	i, j := strings.Index(script, "export "+HarnessPIDEnv+"=$$"), strings.Index(script, "exec")
	if i < 0 || j < i {
		t.Errorf("script must export %s=$$ before exec:\n%s", HarnessPIDEnv, script)
	}
}

func TestRecordHookRecordsTheHarnessProcess(t *testing.T) {
	t.Parallel()
	procStart := time.Date(2026, 1, 1, 8, 59, 0, 0, time.UTC)
	p := spawnProject(t)
	p.processStartTimeFunc = fakeProcessTable(map[int]time.Time{4242: procStart})
	p.getenv = func(k string) string {
		if k == HarnessPIDEnv {
			return "4242"
		}
		return ""
	}
	task := spawnableTask(t, p, "in-progress")
	if err := p.RecordHook(developer, task.ID, harness.HookSessionStart, harness.HookData{SessionID: "s-dev"}); err != nil {
		t.Fatal(err)
	}
	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	evs := s.Tasks[task.ID].events
	var d SessionStarted
	if err := evs[len(evs)-1].DecodeData(&d); err != nil {
		t.Fatal(err)
	}
	if d.PID != 4242 || !d.PIDStarted.Equal(procStart) {
		t.Errorf("SessionStarted = %+v", d)
	}
}

func TestSpawnLooksUpASessionByNameWhenNoLiveProcessIsRecorded(t *testing.T) {
	t.Parallel()
	procStart := time.Date(2026, 1, 1, 8, 59, 0, 0, time.UTC)
	cases := []struct {
		name       string
		pid        int
		table      func(taskID string) []harness.Process
		wantReason string
	}{
		{"no pid recorded, the name runs", 0, func(id string) []harness.Process {
			return []harness.Process{{PID: 5, Args: "claude --name acs-test-" + id + "-developer"}}
		}, "found by name"},
		{"the recorded pid is gone, the name runs", 4242, func(id string) []harness.Process {
			return []harness.Process{{PID: 6, Args: "claude --name acs-test-" + id + "-developer"}}
		}, "found by name"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			p := spawnProject(t)
			p.processStartTimeFunc = fakeProcessTable(map[int]time.Time{})
			task := deadSessionTask(t, p, c.pid, procStart)
			p.processTableFunc = func() ([]harness.Process, error) { return c.table(task.ID), nil }
			b := &fakeBackend{name: "fake", findFound: true, findRef: "workspace:9", startRef: "workspace:30", confirmOK: true, closeResult: CloseClosed}

			res, err := p.Spawn(context.Background(), developer, b, task, t.TempDir(), "", false)
			if err != nil {
				t.Fatal(err)
			}
			if !res.Reused || res.Restarted || b.startCalled || b.closeCalled || res.Reason != c.wantReason {
				t.Errorf("result = %+v, startCalled = %v, closeCalled = %v; want the session left alone (%s)", res, b.startCalled, b.closeCalled, c.wantReason)
			}
		})
	}
}

func TestSpawnNeverMatchesAnotherSessionsNameAsAPrefix(t *testing.T) {
	t.Parallel()
	p := spawnProject(t)
	p.processStartTimeFunc = fakeProcessTable(map[int]time.Time{})
	task := deadSessionTask(t, p, 0, time.Time{})
	p.processTableFunc = func() ([]harness.Process, error) {
		return []harness.Process{{PID: 5, Args: "claude --name acs-test-" + task.ID + "0-developer"}}, nil
	}
	b := &fakeBackend{name: "fake", findFound: true, findRef: "workspace:9", startRef: "workspace:30", confirmOK: true, closeResult: CloseClosed}
	b.onStart = reportSessionStart(t, p, developer, task.ID)

	res, err := p.Spawn(context.Background(), developer, b, task, t.TempDir(), "", false)
	if err != nil {
		t.Fatal(err)
	}
	if res.Reused || !res.Resumed || res.Reason != "no process ran for it" {
		t.Errorf("result = %+v, want the session resumed: no process runs for its own name", res)
	}
}

func TestSpawnKeepsTheOldRuleWhenTheProcessTableCannotBeRead(t *testing.T) {
	t.Parallel()
	p := spawnProject(t)
	p.processStartTimeFunc = fakeProcessTable(map[int]time.Time{})
	task := deadSessionTask(t, p, 0, time.Time{})
	p.processTableFunc = func() ([]harness.Process, error) { return nil, errors.New("no ps") }
	b := &fakeBackend{name: "fake", findFound: true, findRef: "workspace:9", confirmOK: true}

	res, err := p.Spawn(context.Background(), developer, b, task, t.TempDir(), "", false)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Reused || b.startCalled || !strings.Contains(res.Reason, "cannot be read") {
		t.Errorf("result = %+v, want the session left alone, with the failed lookup in the reason", res)
	}
}
