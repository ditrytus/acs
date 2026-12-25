package board

import (
	"context"
	"errors"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"
)

// otherRelay records a live relay of the process pid, which is not the test.
func otherRelay(t *testing.T, p *Project, pid int) {
	t.Helper()
	started := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	p.processStartTimeFunc = func(q int) (time.Time, bool, error) {
		return started, q == pid || q == os.Getpid(), nil
	}
	if _, err := p.RecordRelay(); err != nil {
		t.Fatal(err)
	}
	writeRelayPID(t, p, pid, started)
}

func writeRelayPID(t *testing.T, p *Project, pid int, started time.Time) {
	t.Helper()
	data := []byte(`{"project":"test","pid":` + strconv.Itoa(pid) + `,"started":"` + started.Format(time.RFC3339) + `"}`)
	if err := os.WriteFile(p.relayRecordPath(), data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestRecordRelayRefusesASecondRelayAndNamesTheFirst(t *testing.T) {
	t.Parallel()
	p := personal(t)
	otherRelay(t, p, 4242)

	_, err := p.RecordRelay()
	if !errors.Is(err, ErrRelayRuns) || !strings.Contains(err.Error(), "pid 4242, started 2026-01-02T03:04:05Z") {
		t.Fatalf("err = %v", err)
	}
}

func TestRecordRelayReplacesTheRecordOfADeadRelayAndOfItself(t *testing.T) {
	t.Parallel()
	p := personal(t)
	otherRelay(t, p, 4242)
	p.processStartTimeFunc = func(q int) (time.Time, bool, error) {
		return time.Unix(1, 0), q == os.Getpid(), nil
	}

	if _, err := p.RecordRelay(); err != nil {
		t.Fatal(err)
	}
	// A restart in place records the same process again.
	release, err := p.RecordRelay()
	if err != nil {
		t.Fatal(err)
	}
	if rec, live, err := p.LiveRelay(); err != nil || !live || rec.PID != os.Getpid() {
		t.Fatalf("LiveRelay = %+v, %v, %v", rec, live, err)
	}
	release()
	if _, live, _ := p.LiveRelay(); live {
		t.Error("the released relay is still alive")
	}
}

func TestWaitRunsNoPassWhileARelayLives(t *testing.T) {
	t.Parallel()
	p := pollProject(t, "echo abc; exit 0", "exit 1")
	task := mustCreate(t, p, "work")
	otherRelay(t, p, 4242)
	// A reload would drop the process table of the test.
	p.loadForReload = func(string) (*Project, error) { return p, nil }

	res, err := p.Wait(coordinator, WaitOptions{Timeout: 100 * time.Millisecond, TriggerPoll: time.Millisecond, Poll: time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	if res.LastPass != nil {
		t.Errorf("LastPass = %+v, want no pass", res.LastPass)
	}
	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	if got := s.Tasks[task.ID].Status; got != "review" {
		t.Errorf("status = %s, want review", got)
	}
}

func TestUpLeavesALiveRelayAlone(t *testing.T) {
	t.Parallel()
	p := upProject(t)
	otherRelay(t, p, 4242)
	b := newUpBackend(p)

	lines, err := p.Up(context.Background(), human, b, UpOptions{Relay: &UpRelay{Command: "acs"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := lines[len(lines)-1].String(); got != "relay: alive" {
		t.Errorf("line = %q", got)
	}
}

func TestRelayIntervalOfTheConfig(t *testing.T) {
	t.Parallel()
	c := Config{Name: "a", Prefix: "A", Profile: "p"}
	if got := c.RelayInterval(); got != 90*time.Second {
		t.Errorf("default = %s", got)
	}
	c.Relay = &RelayConfig{Interval: "2m"}
	if err := c.Validate(); err != nil || c.RelayInterval() != 2*time.Minute {
		t.Errorf("interval = %s, %v", c.RelayInterval(), err)
	}
	for _, bad := range []string{"5s", "soon"} {
		c.Relay.Interval = bad
		if err := c.Validate(); err == nil || !strings.Contains(err.Error(), "relay.interval") {
			t.Errorf("Validate(%q) = %v", bad, err)
		}
	}
}

func TestADamagedRecordOfTheRelayCountsAsNoRelayAndIsReplaced(t *testing.T) {
	t.Parallel()
	p := personal(t)
	otherRelay(t, p, 4242)
	if err := os.WriteFile(p.relayRecordPath(), []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}

	if _, live, err := p.LiveRelay(); live || err != nil {
		t.Errorf("LiveRelay = %v, %v", live, err)
	}
	if _, err := p.RecordRelay(); err != nil {
		t.Fatal(err)
	}
	if _, live, _ := p.LiveRelay(); !live {
		t.Error("the new record does not count")
	}
}
