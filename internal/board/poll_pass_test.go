package board

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ditrytus/acs/internal/profile"
)

// probeUntil is a probe body that ends when cond is true, and fails after a
// minute: the guard against a hang.
func probeUntil(cond string) string {
	return "i=0; while ! { " + cond + "; }; do i=$((i+1)); [ $i -gt 600 ] && exit 2; sleep 0.1; done"
}

func mustPoll(t *testing.T, p *Project) PollResult {
	t.Helper()
	res, err := p.Poll()
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func mustLastPoll(t *testing.T, p *Project) (PollPass, bool) {
	t.Helper()
	pass, running, ok, err := p.LastPoll()
	if err != nil || !ok {
		t.Fatalf("LastPoll ok = %v, err = %v", ok, err)
	}
	return pass, running
}

func started(root string) int {
	files, _ := filepath.Glob(filepath.Join(root, "started-*"))
	return len(files)
}

func TestPollRunsAtMostEightProbesAtOnce(t *testing.T) {
	t.Parallel()
	p := pollProject(t, "touch started-$ACS_TASK; "+probeUntil("[ -e release ]")+"; exit 1", "exit 1")
	for range maxProbesAtOnce + 1 {
		mustCreate(t, p, "work")
	}
	done := make(chan PollResult)
	go func() {
		res, err := p.Poll()
		if err != nil {
			t.Error(err)
		}
		done <- res
	}()
	deadline := time.Now().Add(time.Minute)
	for started(p.Root) < maxProbesAtOnce && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	time.Sleep(300 * time.Millisecond)
	if n := started(p.Root); n != 8 {
		t.Errorf("probes at once = %d, want 8", n)
	}
	if err := os.WriteFile(filepath.Join(p.Root, "release"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	res := <-done
	// Each task runs both of its probes, as neither fires.
	if res.Pass.Probes != 18 || res.Pass.Fired != 0 || len(res.Errors) != 0 {
		t.Errorf("Pass = %+v, errors %v", res.Pass, res.Errors)
	}
}

func TestPollMovesInBoardOrderWhenALaterProbeEndsFirst(t *testing.T) {
	t.Parallel()
	p := pollProject(t, `if [ "$ACS_TASK" = "$(cat first)" ]; then `+probeUntil("[ -e second-ran ]")+"; else touch second-ran; fi; echo $ACS_TASK", "exit 1")
	first := mustCreate(t, p, "first")
	second := mustCreate(t, p, "second")
	if err := os.WriteFile(filepath.Join(p.Root, "first"), []byte(first.ID), 0o644); err != nil {
		t.Fatal(err)
	}

	res := mustPoll(t, p)

	if len(res.Moved) != 2 || res.Moved[0].ID != first.ID || res.Moved[1].ID != second.ID {
		t.Fatalf("Moved = %+v, errors %v, want %s then %s", res.Moved, res.Errors, first.ID, second.ID)
	}
	if res.Moved[0].Evidence != first.ID {
		t.Errorf("evidence = %q", res.Moved[0].Evidence)
	}
}

func TestPollKeepsARecordOfAPassThatMovedNothing(t *testing.T) {
	t.Parallel()
	p := pollProject(t, "exit 1", "echo broken >&2; exit 2")
	mustCreate(t, p, "work")
	before, err := p.Log.ReadAll()
	if err != nil {
		t.Fatal(err)
	}

	mustPoll(t, p)

	pass, running := mustLastPoll(t, p)
	if running || pass.By != "acs poll" || pass.Started.IsZero() || pass.Ended.Before(pass.Started) || pass.Probes != 2 {
		t.Errorf("record = %+v, running %v", pass, running)
	}
	if len(pass.Errors) != 1 || !strings.Contains(pass.Errors[0], "broken") {
		t.Errorf("Errors = %v, want the probe's failure", pass.Errors)
	}
	after, err := p.Log.ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if len(after) != len(before) {
		t.Errorf("the pass added %d events to the log", len(after)-len(before))
	}
}

// heldPollProfileYAML has a trigger whose move a limit of 1 task holds.
const heldPollProfileYAML = `
profile: held
task_types: {feature: delivery}
triggers:
  fire: {probe: fire.sh}
limits:
  room:
    max: 1
    statuses:
      delivery: [back]
workflows:
  delivery:
    statuses:
      review: {category: active, owner: human}
      back:   {category: active, owner: human}
    transitions:
      - {from: review, to: back, on: fire}
`

func TestPollRecordsAMoveThatALimitHolds(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	pollScript(t, dir, "fire.sh", "exit 0")
	path := filepath.Join(dir, "profile.yaml")
	if err := os.WriteFile(path, []byte(heldPollProfileYAML), 0o644); err != nil {
		t.Fatal(err)
	}
	p := newProject(t, path)
	first := mustCreate(t, p, "first")
	second := mustCreate(t, p, "second")

	res := mustPoll(t, p)

	if len(res.Errors) != 0 {
		t.Fatalf("errors = %v, want none", res.Errors)
	}
	pass, _ := mustLastPoll(t, p)
	if len(pass.Moves) != 1 || pass.Moves[0].ID != first.ID || len(pass.Held) != 1 {
		t.Fatalf("record = %+v", pass)
	}
	h := pass.Held[0]
	if h.ID != second.ID || h.To != "back" || !strings.Contains(h.Reason, "limit room is full (1 of 1): "+first.ID) {
		t.Errorf("Held = %+v", h)
	}
	if want := "1 move, 0 errors, 1 move waits for room"; !strings.Contains(pass.Summary(), want) {
		t.Errorf("Summary = %q, want %q", pass.Summary(), want)
	}
}

func TestPollRecordTellsARunningPassFromOneThatWasCutShort(t *testing.T) {
	t.Parallel()
	p := pollProject(t, `if [ "$ACS_TASK" = "$(cat slow)" ]; then `+probeUntil("[ -e release ]")+"; fi; exit 1", "exit 1")
	mustCreate(t, p, "quick")
	slow := mustCreate(t, p, "slow")
	if err := os.WriteFile(filepath.Join(p.Root, "slow"), []byte(slow.ID), 0o644); err != nil {
		t.Fatal(err)
	}
	done := make(chan error)
	go func() {
		_, err := p.Poll()
		done <- err
	}()
	var pass PollPass
	var running bool
	deadline := time.Now().Add(time.Minute)
	for pass.Probes < 2 && time.Now().Before(deadline) {
		pass, running, _, _ = p.LastPoll()
		time.Sleep(10 * time.Millisecond)
	}
	if !running || !pass.Ended.IsZero() || pass.Probes != 2 {
		t.Errorf("during the pass: record = %+v, running %v", pass, running)
	}
	snapshot, err := os.ReadFile(p.pollRecordPath())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(p.Root, "release"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}

	// A process that ended in the middle leaves the record as it was.
	if err := os.WriteFile(p.pollRecordPath(), snapshot, 0o644); err != nil {
		t.Fatal(err)
	}
	p.processStartTimeFunc = func(int) (time.Time, bool, error) { return time.Time{}, false, nil }
	cut, running := mustLastPoll(t, p)
	if running || !cut.Ended.IsZero() {
		t.Errorf("after the process ended: record = %+v, running %v", cut, running)
	}
}

func TestWaitReturnsItsLastPass(t *testing.T) {
	t.Parallel()
	p := pollProject(t, "exit 1", "exit 1")
	mustCreate(t, p, "work")

	res, err := p.Wait(coordinator, WaitOptions{Timeout: 50 * time.Millisecond, TriggerPoll: time.Hour})
	if err != nil {
		t.Fatal(err)
	}

	if res.LastPass == nil || res.LastPass.Probes != 2 {
		t.Fatalf("LastPass = %+v", res.LastPass)
	}
	pass, _ := mustLastPoll(t, p)
	if pass.By != "acs wait --poll" {
		t.Errorf("By = %q", pass.By)
	}
}

func TestPollAsksForAProcessStartTimeOnce(t *testing.T) {
	t.Parallel()
	p := pollProject(t, "exit 1", "exit 1")
	mustCreate(t, p, "first")
	mustCreate(t, p, "second")
	calls := 0
	p.processStartTimeFunc = func(int) (time.Time, bool, error) {
		calls++
		return time.Unix(1, 0), true, nil
	}

	mustPoll(t, p)

	// Each call starts a process, so a pass asks only for its own.
	if calls != 1 {
		t.Errorf("calls = %d, want 1", calls)
	}
}

func TestPollRecordsAMoveThatAnItemHolds(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	pollScript(t, dir, "fire.sh", "exit 0")
	path := filepath.Join(dir, "profile.yaml")
	if err := os.WriteFile(path, []byte(heldPollProfileYAML), 0o644); err != nil {
		t.Fatal(err)
	}
	p := newProject(t, path)
	stop := remarkType(profile.ActorHuman)
	stop.Holds = []profile.Hold{leaveCurrent}
	p.Profile.Items = map[string]*profile.ItemType{"stop": stop}
	task := mustCreate(t, p, "first")
	item, err := p.OpenItem(human, "", task.ID, "stop", map[string]string{"text": "wait here"}, false)
	if err != nil {
		t.Fatal(err)
	}

	res := mustPoll(t, p)

	pass, _ := mustLastPoll(t, p)
	if len(res.Errors) != 0 || len(pass.Moves) != 0 || len(pass.Held) != 1 {
		t.Fatalf("errors = %v, record = %+v", res.Errors, pass)
	}
	want := fmt.Sprintf("%s: held by an item: %s -> back (on fire): held by the open item stop #%d: wait here", task.ID, task.Status, item)
	if h := pass.Held[0]; !h.ByItem || h.String() != want {
		t.Errorf("Held = %+v, line %q, want %q", h, h, want)
	}
	if want := "0 errors, 0 moves wait for room, 1 held by items"; !strings.Contains(pass.Summary(), want) {
		t.Errorf("Summary = %q, want %q", pass.Summary(), want)
	}
}
