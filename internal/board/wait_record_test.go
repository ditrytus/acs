package board

import (
	"encoding/json"
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestRecordWaitWritesAndRemovesTheRecord(t *testing.T) {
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
	p := personal(t)
	pid, kill := spawnLongRunningProcess(t)
	defer kill()

	a := Actor{Name: "coordinator", Session: "s-wait-stale"}
	stop, err := p.RecordWait(a)
	if err != nil {
		t.Fatal(err)
	}
	defer stop()

	// Overwrite the record's PID with the live process's, so the record
	// stays live until that process is killed below.
	path := p.waitRecordPath(a.Session)
	rec, ok, err := readWaitRecord(path)
	if err != nil || !ok {
		t.Fatal(err, ok)
	}
	rec.PID = pid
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
}

// TestRecordWaitRefusesASecondConcurrentWaitOfTheSameAgentType covers the
// reason RecordWait now checks the registry before it writes: two waits of
// one agent type could both read the stored WaitCursor and then both write
// it back, and whichever write lands second would silently discard what the
// first was about to see.
func TestRecordWaitRefusesASecondConcurrentWaitOfTheSameAgentType(t *testing.T) {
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
