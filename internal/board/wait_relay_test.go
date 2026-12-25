package board

import (
	"strings"
	"sync"
	"testing"
	"time"
)

// waitBesideRelay runs a wait of the coordinator with a poll on a board whose
// relay is the test process, and calls turn before each of its turns, with the
// number of the turn. The call with 0 comes before the wait. It returns what the wait wrote as errors.
func waitBesideRelay(t *testing.T, p *Project, turns int, turn func(n int)) string {
	t.Helper()
	release, err := p.RecordRelay()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(release)
	n := 0
	// A wait with no event reads the clock once in each turn.
	p.now = func() time.Time {
		n++
		if n <= turns {
			turn(n)
		}
		return time.Now()
	}
	turn(0)
	var errs strings.Builder
	if _, err := p.Wait(coordinator, WaitOptions{
		Poll: fastPoll, TriggerPoll: time.Hour, Timeout: 500 * time.Millisecond, Errors: &errs,
	}); err != nil {
		t.Fatal(err)
	}
	if n < turns {
		t.Fatalf("the wait took %d turns, want %d", n, turns)
	}
	return errs.String()
}

func TestWaitReportsTheErrorsOfTheRelaysPass(t *testing.T) {
	t.Parallel()
	ended := func(by string, errs ...string) PollPass {
		return PollPass{By: by, Started: time.Now(), Ended: time.Now(), Errors: errs}
	}
	running := func(errs ...string) PollPass {
		return PollPass{By: passByRelay, Started: time.Now(), Errors: errs}
	}
	for name, tc := range map[string]struct {
		passes []PollPass
		want   string
	}{
		"an error that repeats": {
			passes: []PollPass{ended(passByRelay, "a"), ended(passByRelay, "a"), ended(passByRelay, "a")},
			want:   "a\n",
		},
		"an error that comes back": {
			passes: []PollPass{ended(passByRelay, "a"), ended(passByRelay), ended(passByRelay, "a")},
			want:   "a\na\n",
		},
		"a pass that still runs has not met the error again": {
			passes: []PollPass{ended(passByRelay, "a"), running(), ended(passByRelay, "a")},
			want:   "a\n",
		},
		"an error of a pass that was cut short comes back": {
			passes: []PollPass{running("a"), ended(passByRelay), ended(passByRelay, "a")},
			want:   "a\na\n",
		},
		"the pass of another command": {
			passes: []PollPass{ended("acs poll", "a")},
			want:   "",
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := pollProject(t, "exit 1", "exit 1")

			got := waitBesideRelay(t, p, len(tc.passes)-1, func(n int) {
				if err := p.writePollRecord(tc.passes[n]); err != nil {
					t.Fatal(err)
				}
			})

			if got != tc.want {
				t.Errorf("errors = %q, want %q", got, tc.want)
			}
		})
	}
}

// lockedText is a writer whose text a different goroutine can read.
type lockedText struct {
	mu   sync.Mutex
	text strings.Builder
}

func (l *lockedText) Write(b []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.text.Write(b)
}

func (l *lockedText) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.text.String()
}

func TestWaitReportsAnErrorOfItsOwnPassAgainWhenARelayHasItAgain(t *testing.T) {
	t.Parallel()
	p := pollProject(t, "exit 3", "exit 1")
	mustCreate(t, p, "work")
	var errs lockedText
	done := make(chan error, 1)
	go func() {
		_, err := p.Wait(coordinator, WaitOptions{Poll: fastPoll, TriggerPoll: fastPoll, Timeout: 3 * time.Second, Errors: &errs})
		done <- err
	}()
	// The pause lets the wait read what the test wrote, and lets a pass of the
	// wait that began before the relay end.
	pause := func() { time.Sleep(500 * time.Millisecond) }
	pause()
	own := errs.String()
	if own == "" {
		t.Fatal("the pass of the wait reported no error")
	}
	release, err := p.RecordRelay()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(release)
	pause()
	last, _, ok, err := p.LastPoll()
	if err != nil || !ok || len(last.Errors) != 1 {
		t.Fatalf("LastPoll = %+v, %v, %v, want the pass of the wait with one error", last, ok, err)
	}
	for _, failed := range [][]string{nil, last.Errors} {
		if err := p.writePollRecord(PollPass{By: passByRelay, PID: last.PID, Started: time.Now(), Ended: time.Now(), Errors: failed}); err != nil {
			t.Fatal(err)
		}
		pause()
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}

	if want := own + own; errs.String() != want {
		t.Errorf("errors = %q, want %q", errs.String(), want)
	}
}
