package board

import (
	"testing"
	"time"
)

func TestProcessGone(t *testing.T) {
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
