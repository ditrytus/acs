package board

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/ditrytus/acs/internal/profile"
)

// readsOfPollingWait runs a wait of the coordinator that makes several passes,
// and returns its result, how many events it decoded, and how many the log
// held when it started.
func readsOfPollingWait(t *testing.T, p *Project, everyEvent bool) (res WaitResult, decoded, held int64) {
	t.Helper()
	events, err := p.Log.ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	read := readCounter(p)
	before := read()
	res, err = p.Wait(coordinator, WaitOptions{
		After: lastSeq(events), AfterSet: true, EveryEvent: everyEvent,
		Poll: fastPoll, TriggerPoll: fastPoll, Timeout: 500 * time.Millisecond,
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.LastPass == nil {
		t.Fatal("the wait ran no pass")
	}
	return res, read() - before, int64(len(events))
}

func TestAPassInsideAWaitDecodesNoEventThatTheWaitHasRead(t *testing.T) {
	t.Parallel()
	for name, everyEvent := range map[string]bool{"waking events": false, "every event": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := pollProject(t, "exit 1", "exit 1")
			longLog(t, p, 100)

			res, decoded, held := readsOfPollingWait(t, p, everyEvent)

			if res.LastPass.Probes != 2 {
				t.Errorf("probes = %d, want 2", res.LastPass.Probes)
			}
			if decoded != held {
				t.Errorf("the wait and its passes decoded %d events, want the %d of the log once", decoded, held)
			}
		})
	}
}

func TestAPassInsideAWaitDecodesNoEventForAMoveThatALimitHolds(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	pollScript(t, dir, "fire.sh", "exit 0")
	path := filepath.Join(dir, "profile.yaml")
	if err := os.WriteFile(path, []byte(heldPollProfileYAML), 0o644); err != nil {
		t.Fatal(err)
	}
	p := newProject(t, path)
	mustCreate(t, p, "first")
	mustCreate(t, p, "second")
	mustPoll(t, p)

	res, decoded, held := readsOfPollingWait(t, p, false)

	if len(res.LastPass.Held) != 1 || len(res.LastPass.Errors) != 0 {
		t.Fatalf("LastPass = %+v, want one held move", res.LastPass)
	}
	if decoded != held {
		t.Errorf("the wait and its passes decoded %d events, want the %d of the log once", decoded, held)
	}
}

func TestAPassInsideAWaitDecodesNoEventForADeferredReturnThatStaysDeferred(t *testing.T) {
	t.Parallel()
	p := deferProject(t)
	a, b, c := mustCreate(t, p, "a"), mustCreate(t, p, "b"), mustCreate(t, p, "c")
	mustMove(t, p, coordinator, a.ID, "in-progress")
	if _, err := p.AskTask(developer, Ask{ID: a.ID, BlockedBy: b.ID}); err != nil {
		t.Fatal(err)
	}
	mustMove(t, p, coordinator, b.ID, "in-progress")
	mustMove(t, p, human, c.ID, "in-progress")
	mustMove(t, p, developer, b.ID, "done")
	if mustState(t, p).Tasks[a.ID].Deferred == nil {
		t.Fatal("the return of a must be deferred")
	}

	_, decoded, held := readsOfPollingWait(t, p, false)

	if decoded != held {
		t.Errorf("the wait and its passes decoded %d events, want the %d of the log once", decoded, held)
	}
}

func TestAPassInsideAWaitDoesNotMoveATaskThatMovedWhileItsProbeRan(t *testing.T) {
	t.Parallel()
	p := pollProject(t, "touch probing; "+probeUntil("[ -e release ]")+"; echo abc", "exit 1")
	task := mustCreate(t, p, "work")
	type outcome struct {
		res WaitResult
		err error
	}
	done := make(chan outcome, 1)
	go func() {
		res, err := p.Wait(coordinator, WaitOptions{After: 1, AfterSet: true, TriggerPoll: time.Hour, Timeout: hangLimit})
		done <- outcome{res, err}
	}()
	waitForFile(t, filepath.Join(p.Root, "probing"))

	other, err := Load(p.Root)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := other.MoveTask(Actor{Name: profile.ActorSystem}, Move{ID: task.ID, To: "back", Transition: "review-to-back-on-reviewed"}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(p.Root, "release"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	o := <-done
	if o.err != nil {
		t.Fatal(o.err)
	}

	pass := o.res.LastPass
	if pass == nil || len(pass.Moves) != 0 || len(pass.Dropped) != 1 || len(pass.Errors) != 0 {
		t.Fatalf("LastPass = %+v, want the move dropped and no error", pass)
	}
}
