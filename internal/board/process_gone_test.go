package board

import (
	"os/exec"
	"testing"
	"time"
)

func TestProcessGone(t *testing.T) {
	t.Parallel()
	base := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
	p := &Project{processStartTimeFunc: fakeProcessTable(map[int]time.Time{100: base})}
	proc := SessionProcess{PID: 100, Started: base.UnixNano()}
	reused := SessionProcess{PID: 100, Started: base.Add(-time.Hour).UnixNano()}
	dead := SessionProcess{PID: 200, Started: base.UnixNano()}

	for _, tc := range []struct {
		name      string
		proc      SessionProcess
		seenAlive bool
		want      bool
	}{
		{"a session with no recorded process", SessionProcess{}, false, false},
		{"a process that runs", proc, false, false},
		{"a process that ran at the last look and still does", proc, true, false},
		{"a pid that a later process holds", reused, false, true},
		{"a process that is gone", dead, false, true},
		{"a process that died since the last look", dead, true, true},
	} {
		if got := p.ProcessGone(tc.proc, tc.seenAlive); got != tc.want {
			t.Errorf("%s: gone = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestMarkGoneProcessesMarksOnlyLiveSessions(t *testing.T) {
	t.Parallel()
	p := &Project{processStartTimeFunc: fakeProcessTable(nil)}
	dead := SessionProcess{PID: 200, Started: 1}
	views := []SessionView{
		{State: "started", Process: dead},
		{State: "ended", Process: dead},
		{State: "closed", Process: dead},
		{State: "stopped"},
	}
	p.MarkGoneProcesses(views)
	want := []bool{true, false, false, false}
	for i, v := range views {
		if v.ProcessGone != want[i] {
			t.Errorf("%s session %d: gone = %v, want %v", v.State, i, v.ProcessGone, want[i])
		}
	}
}

func TestProcessGoneWithARealProcess(t *testing.T) {
	t.Parallel()
	p := &Project{}
	child := exec.Command("sleep", "60")
	if err := child.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = child.Process.Kill() }()
	started, ok, err := p.processStartTime(child.Process.Pid)
	if err != nil || !ok {
		t.Fatalf("start time of the child: %v, %v", ok, err)
	}
	proc := SessionProcess{PID: child.Process.Pid, Started: started.UnixNano()}
	for _, seenAlive := range []bool{false, true} {
		if p.ProcessGone(proc, seenAlive) {
			t.Errorf("seenAlive %v: a process that runs is gone", seenAlive)
		}
	}

	if err := child.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	_ = child.Wait()
	for _, seenAlive := range []bool{false, true} {
		if !p.ProcessGone(proc, seenAlive) {
			t.Errorf("seenAlive %v: a killed process is not gone", seenAlive)
		}
	}
}

func TestLiveSessionProcessesTakesTheProjectSessionsThatTheViewShows(t *testing.T) {
	t.Parallel()
	p := projectSessionsProject(t)
	started := time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC)
	mustRawEvent(t, p, coordinator, started, TypeSessionStarted, "", SessionStarted{SessionID: "shown", PID: 100, PIDStarted: started})
	mustRawEvent(t, p, Actor{Name: "developer"}, started, TypeSessionStarted, "", SessionStarted{SessionID: "not-shown", PID: 200, PIDStarted: started})

	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	got := mustLiveSessionProcesses(t, p, s)
	if len(got) != 1 || got[0].PID != 100 {
		t.Errorf("live processes = %+v, want the coordinator's alone", got)
	}
}

// TestResumeWithNoRecordedProcessHasNone covers a session that a hand
// resume brought back with no process found: the process of its earlier
// start is gone, and the session runs.
func TestResumeWithNoRecordedProcessHasNone(t *testing.T) {
	t.Parallel()
	p := projectSessionsProject(t)
	started := time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC)
	mustRawEvent(t, p, coordinator, started, TypeSessionStarted, "", SessionStarted{SessionID: "s", PID: 100, PIDStarted: started})
	mustRawEvent(t, p, coordinator, started.Add(time.Hour), TypeSessionStarted, "", SessionStarted{SessionID: "s"})

	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	if got := mustLiveSessionProcesses(t, p, s); len(got) != 0 {
		t.Errorf("live processes = %+v, want none", got)
	}
}
