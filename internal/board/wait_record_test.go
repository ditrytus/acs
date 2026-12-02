package board

import (
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestRecordWaitWritesAndRemovesTheRecord(t *testing.T) {
	t.Parallel()
	p := personal(t)
	a := Actor{Name: "coordinator", Session: "s-wait-1"}

	live, err := p.LiveWait(a.Session)
	if err != nil {
		t.Fatal(err)
	}
	if live {
		t.Fatal("a session with no record must not be live")
	}

	stop, err := p.RecordWait(a)
	if err != nil {
		t.Fatal(err)
	}
	live, err = p.LiveWait(a.Session)
	if err != nil {
		t.Fatal(err)
	}
	if !live {
		t.Error("LiveWait must be true while the recorded process runs")
	}

	stop()
	live, err = p.LiveWait(a.Session)
	if err != nil {
		t.Fatal(err)
	}
	if live {
		t.Error("LiveWait must be false once the record is removed")
	}
}

func TestRecordWaitWithNoSessionRecordsNothing(t *testing.T) {
	t.Parallel()
	p := personal(t)
	stop, err := p.RecordWait(Actor{Name: "coordinator"})
	if err != nil {
		t.Fatal(err)
	}
	stop() // must not panic or error with nothing to remove

	entries, err := os.ReadDir(p.Root)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.Name() == PromptDir {
			t.Error("recording a wait with no session must not create prompts/")
		}
	}
}

// spawnLongRunningProcess starts a process that outlives the test unless
// killed, and returns its PID and a function that kills it.
func spawnLongRunningProcess(t *testing.T) (pid int, kill func()) {
	t.Helper()
	cmd := exec.Command("sleep", "60")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	return cmd.Process.Pid, func() { cmd.Process.Kill(); cmd.Wait() }
}

func TestLiveWaitTreatsAGoneProcessAsAbsent(t *testing.T) {
	t.Parallel()
	p := personal(t)
	pid, kill := spawnLongRunningProcess(t)
	defer kill()
	started, ok, err := osProcessStartTime(pid)
	if err != nil || !ok {
		t.Fatalf("could not read the spawned process's own start time: ok=%v err=%v", ok, err)
	}

	a := Actor{Name: "coordinator", Session: "s-wait-stale"}
	stop, err := p.RecordWait(a)
	if err != nil {
		t.Fatal(err)
	}
	defer stop()

	// Overwrite the record's PID and start time with the live process's
	// own, so the record stays live until that process is killed below.
	path := p.waitRecordPath(a.Session)
	rec, ok2, err := readWaitRecord(path)
	if err != nil || !ok2 {
		t.Fatal(err, ok2)
	}
	rec.PID = pid
	rec.Started = started
	data, err := json.Marshal(rec)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}

	live, err := p.LiveWait(a.Session)
	if err != nil {
		t.Fatal(err)
	}
	if !live {
		t.Fatal("the record must be live while its process runs")
	}

	kill()

	live, err = p.LiveWait(a.Session)
	if err != nil {
		t.Fatal(err)
	}
	if live {
		t.Error("a record whose process is gone must count as absent")
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the stale record must be removed on read, got err = %v", err)
	}
}

// TestRecordWaitRefusesASecondConcurrentWaitOfTheSameAgentType covers the
// reason RecordWait now checks the registry before it writes: two waits of
// one agent type could both read the stored WaitCursor and then both write
// it back, and whichever write lands second would silently discard what the
// first was about to see.
func TestRecordWaitRefusesASecondConcurrentWaitOfTheSameAgentType(t *testing.T) {
	t.Parallel()
	p := personal(t)
	a1 := Actor{Name: "coordinator", Session: "s-conc-a"}
	a2 := Actor{Name: "coordinator", Session: "s-conc-b"}

	stop1, err := p.RecordWait(a1)
	if err != nil {
		t.Fatal(err)
	}
	defer stop1()

	_, err = p.RecordWait(a2)
	if err == nil {
		t.Fatal("a second concurrent wait of the same agent type must be refused")
	}
	if !strings.Contains(err.Error(), "s-conc-a") {
		t.Errorf("err = %v, want it to name the session that already runs", err)
	}

	// The first wait's own record must be untouched by the refused attempt.
	live, err := p.LiveWait(a1.Session)
	if err != nil {
		t.Fatal(err)
	}
	if !live {
		t.Error("the first wait's record must still be live after the refusal")
	}
}

// TestRecordWaitAllowsADifferentAgentTypeConcurrently checks that the new
// refusal is scoped to one agent type: a coordinator wait and a developer
// wait can run at the same time, because they do not share a cursor.
func TestRecordWaitAllowsADifferentAgentTypeConcurrently(t *testing.T) {
	t.Parallel()
	p := personal(t)
	a1 := Actor{Name: "coordinator", Session: "s-conc-c"}
	a2 := Actor{Name: "developer", Session: "s-conc-d"}

	stop1, err := p.RecordWait(a1)
	if err != nil {
		t.Fatal(err)
	}
	defer stop1()

	stop2, err := p.RecordWait(a2)
	if err != nil {
		t.Fatalf("a different agent type must not be refused: %v", err)
	}
	defer stop2()
}

func TestLiveWaitForAgentScansEverySession(t *testing.T) {
	t.Parallel()
	p := personal(t)
	a1 := Actor{Name: "coordinator", Session: "s-wait-a"}
	a2 := Actor{Name: "developer", Session: "s-wait-b"}

	live, err := p.LiveWaitForAgent("coordinator")
	if err != nil {
		t.Fatal(err)
	}
	if live {
		t.Fatal("no records yet: must not be live")
	}

	stopDev, err := p.RecordWait(a2)
	if err != nil {
		t.Fatal(err)
	}
	defer stopDev()

	live, err = p.LiveWaitForAgent("coordinator")
	if err != nil {
		t.Fatal(err)
	}
	if live {
		t.Error("a different agent type's wait must not count")
	}

	stopCoord, err := p.RecordWait(a1)
	if err != nil {
		t.Fatal(err)
	}
	defer stopCoord()

	live, err = p.LiveWaitForAgent("coordinator")
	if err != nil {
		t.Fatal(err)
	}
	if !live {
		t.Error("a live record for the agent type must count")
	}
}

// fakeProcessTable returns a lookup function that reports the start times
// in table for the pids it lists, and no process at all for any other pid
// — a stand-in for [Project.processStartTimeFunc] so a scenario a real
// process cannot produce (a reused pid, a stale record with no start time
// to compare against) is tested with no real process involved.
func fakeProcessTable(table map[int]time.Time) func(pid int) (time.Time, bool, error) {
	return func(pid int) (time.Time, bool, error) {
		t, ok := table[pid]
		return t, ok, nil
	}
}

// TestWaitRecordLiveWithAFakeProcessTable is the acceptance case: an alive
// pid with the same start time it was recorded with is live; an alive pid
// whose start time has moved on (its pid was reused) is stale; a pid the
// table does not know at all (the process is gone) is stale; and a record
// with no start time recorded (the shape an older `acs wait` wrote) is
// stale, whatever pid it names.
func TestWaitRecordLiveWithAFakeProcessTable(t *testing.T) {
	t.Parallel()
	base := time.Date(2026, 9, 20, 12, 0, 0, 0, time.UTC)

	cases := []struct {
		name string
		rec  WaitRecord
		live bool
	}{
		{"alive pid, same start time", WaitRecord{PID: 100, Started: base}, true},
		{"alive pid, different start time (pid reused)", WaitRecord{PID: 100, Started: base.Add(-time.Hour)}, false},
		{"dead pid", WaitRecord{PID: 999, Started: base}, false},
		{"no start time recorded", WaitRecord{PID: 100, Started: time.Time{}}, false},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			p := personal(t)
			p.processStartTimeFunc = fakeProcessTable(map[int]time.Time{100: base})

			if live := p.waitRecordLive(c.rec); live != c.live {
				t.Errorf("waitRecordLive(%+v) = %v, want %v", c.rec, live, c.live)
			}
		})
	}
}

// writeRawWaitRecord writes rec's fields directly to session's own record
// path, so a test can control the file's exact shape without going through
// RecordWait.
func writeRawWaitRecord(t *testing.T, p *Project, session string, rec WaitRecord) {
	t.Helper()
	path := p.waitRecordPath(session)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(rec)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestLiveWaitRemovesARecordWhosePidWasReused is the exact bug this task
// fixes: a wait record naming a pid the OS later gave to an unrelated
// process must not be mistaken for still live, and reading it must remove
// it, the same as a dead pid does.
func TestLiveWaitRemovesARecordWhosePidWasReused(t *testing.T) {
	t.Parallel()
	p := personal(t)
	a := Actor{Name: "coordinator", Session: "s-reused-pid"}
	base := time.Date(2026, 9, 20, 12, 0, 0, 0, time.UTC)

	p.processStartTimeFunc = fakeProcessTable(map[int]time.Time{4363: base})
	writeRawWaitRecord(t, p, a.Session, WaitRecord{
		Project: p.Config.Name, Agent: a.Name, Session: a.Session, PID: 4363, Started: base,
	})

	live, err := p.LiveWait(a.Session)
	if err != nil {
		t.Fatal(err)
	}
	if !live {
		t.Fatal("the record must be live while the pid's start time still matches")
	}

	// The OS gave pid 4363 to an unrelated process, with its own start
	// time: the same pid, a different process.
	p.processStartTimeFunc = fakeProcessTable(map[int]time.Time{4363: base.Add(time.Hour)})

	live, err = p.LiveWait(a.Session)
	if err != nil {
		t.Fatal(err)
	}
	if live {
		t.Error("a record whose pid was reused must count as stale, not live")
	}
	if _, err := os.Stat(p.waitRecordPath(a.Session)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the stale record must be removed, got err = %v", err)
	}
}

// TestPruneWaitRecordsRemovesOnlyStaleRecordsAndNamesThem covers `acs
// check`'s own use of [Project.PruneWaitRecords]: it sweeps every record in
// [WaitDir] in one pass, removes the ones that are stale, and returns their
// file names so the caller can warn about them; a live record among them
// is left alone.
func TestPruneWaitRecordsRemovesOnlyStaleRecordsAndNamesThem(t *testing.T) {
	t.Parallel()
	p := personal(t)
	live := time.Date(2026, 9, 20, 12, 0, 0, 0, time.UTC)
	p.processStartTimeFunc = fakeProcessTable(map[int]time.Time{100: live})

	writeRawWaitRecord(t, p, "s-prune-live", WaitRecord{
		Project: p.Config.Name, Agent: "coordinator", Session: "s-prune-live", PID: 100, Started: live,
	})
	writeRawWaitRecord(t, p, "s-prune-dead", WaitRecord{
		Project: p.Config.Name, Agent: "developer", Session: "s-prune-dead", PID: 4363, Started: live,
	})

	removed, err := p.PruneWaitRecords()
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"s-prune-dead.json"}; !slices.Equal(removed, want) {
		t.Errorf("removed = %v, want %v", removed, want)
	}
	if _, err := os.Stat(p.waitRecordPath("s-prune-dead")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the stale record must be removed, got err = %v", err)
	}
	if _, err := os.Stat(p.waitRecordPath("s-prune-live")); err != nil {
		t.Errorf("the live record must be untouched, got err = %v", err)
	}
}

// TestPruneWaitRecordsNeverTouchesARefusalRecord guards the suffix check in
// [Project.PruneWaitRecords] and [Project.LiveWaitRecordForAgent]: a
// [RefusalRecord] lives in the same directory, beside the [WaitRecord] of
// the same session, and unmarshals into a WaitRecord with no pid and no
// start time — exactly the shape a stale wait record has. Without the
// suffix check, pruning would delete it.
func TestPruneWaitRecordsNeverTouchesARefusalRecord(t *testing.T) {
	t.Parallel()
	p := personal(t)
	if err := p.writeRefusalRecord(RefusalRecord{Session: "s-refusal", Cursor: 3, HasCursor: true, Count: 1}); err != nil {
		t.Fatal(err)
	}

	removed, err := p.PruneWaitRecords()
	if err != nil {
		t.Fatal(err)
	}
	if len(removed) != 0 {
		t.Errorf("removed = %v, want none: a refusal record is not a wait record", removed)
	}
	if _, err := os.Stat(p.refusalRecordPath("s-refusal")); err != nil {
		t.Errorf("the refusal record must be untouched, got err = %v", err)
	}
}
