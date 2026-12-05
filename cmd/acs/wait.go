package main

import (
	"errors"
	"fmt"
	"os"
	"os/signal"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/ditrytus/acs/internal/board"
)

// errWaitTimeout means that acs wait ended because --timeout elapsed with no
// match, not because of a failure. main treats it as exit code 3, with no
// "acs wait: ..." message, because runWait already printed the outcome.
var errWaitTimeout = errors.New("wait: timeout, no match")

// minWaitPoll is the least interval `acs wait --poll` accepts: a probe can
// run real commands (for example `gh`), so it must not run too often.
const minWaitPoll = 30 * time.Second

// defaultWaitSettle is `acs wait --settle`'s own default: long enough for a
// hand-over's burst of events (a check, a link, a move, a stopped session)
// to land within it, short against a 60-second poll interval.
const defaultWaitSettle = 20 * time.Second

// resetCursorFlag is the value of `--reset-cursor`, given with no value
// (clear the cursor) or `--reset-cursor=N` (set it to N). IsBoolFlag makes
// the standard flag package accept the bare form, the same way it does for
// a plain [flag.Bool]; a bare flag then arrives here as the string "true".
type resetCursorFlag struct {
	given bool
	clear bool
	seq   int
}

func (f *resetCursorFlag) String() string { return "" }

func (f *resetCursorFlag) Set(s string) error {
	f.given = true
	if s == "" || s == "true" {
		f.clear = true
		return nil
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return fmt.Errorf("must be a sequence number: %w", err)
	}
	if n < 0 {
		return errors.New("must be 0 or more")
	}
	f.seq = n
	return nil
}

func (f *resetCursorFlag) IsBoolFlag() bool { return true }

// removeRecordOnSignal arms SIGINT, SIGTERM and SIGHUP before the caller
// writes anything for a signal to remove. Once [signal.Notify] runs, the Go
// runtime takes these signals (a hang-up that the parent set to be ignored
// stays ignored). From that point on, none of them can stop the process by the
// OS default (an immediate exit with no cleanup). If a signal arrives while
// `acs wait` blocks in [board.Project.Wait], the handler removes what the write
// function of withRecord last returned. The process then exits. An unhandled
// signal would otherwise stop the process with no cleanup, so the deferred
// remove of the caller would never run.
//
// withRecord runs write under a lock. write must write the record of
// the caller and return the function that removes it. The signal
// handler takes the same lock before it reads what to remove. A signal
// that arrives while write still runs must wait for that lock. This way
// the handler always finds exactly what write leaves behind: the new
// remove function once write returns it, or none at all if write still
// runs or failed.
//
// Without this lock, two events could happen at different times: the
// record exists, and a signal can remove it. A signal between those two
// events could then find nothing to remove.
//
// disarm stops the signal watch. The caller defers it. A normal return
// then leaves the ordinary deferred remove to do the work instead.
func removeRecordOnSignal() (withRecord func(write func() (func(), error)) (func(), error), disarm func()) {
	return removeRecordOnSignalWithExit(func(code int) {
		// The probes of a --poll pass must end before the process does.
		board.StopCommands()
		endBySignal()
		os.Exit(code)
	})
}

// removeRecordOnSignalWithExit is [removeRecordOnSignal] with a
// different exit function in place of os.Exit. A test can give its own
// function here. The test can then send a real signal to this process
// and watch the handler run. The test binary does not stop.
func removeRecordOnSignalWithExit(exit func(int)) (withRecord func(write func() (func(), error)) (func(), error), disarm func()) {
	sigs := make(chan os.Signal, 1)
	// The interrupt ends a wait also when the parent set it to be ignored.
	signal.Notify(sigs, append(board.StopSignals(), os.Interrupt)...)
	var mu sync.Mutex
	var remove func()
	go func() {
		if _, ok := <-sigs; ok {
			mu.Lock()
			r := remove
			mu.Unlock()
			if r != nil {
				r()
			}
			exit(1)
		}
	}()
	withRecord = func(write func() (func(), error)) (func(), error) {
		mu.Lock()
		defer mu.Unlock()
		r, err := write()
		if err == nil {
			remove = r
		}
		return r, err
	}
	disarm = func() { signal.Stop(sigs) }
	return withRecord, disarm
}

func runWait(dir string, args []string) error {
	fs := newFlags("wait")
	after := fs.Int("after", -1, "sequence to wait after (default: your agent type's stored cursor, or the log's last sequence if it has none)")
	timeout := fs.Duration("timeout", 0, "give up with no match after this duration, and exit 3 (default: wait with no limit)")
	poll := fs.Duration("poll", 0, "run acs poll's pass at this interval while waiting, "+minWaitPoll.String()+" minimum (default: do not poll triggers)")
	full := fs.Bool("full", false, "print each event's free text in full, as acs log does, instead of cutting it")
	settle := fs.Duration("settle", -1, "keep collecting after the first waking event for this long, then print the whole batch ("+defaultWaitSettle.String()+" default, 0 turns it off)")
	everyEvent := fs.Bool("every-event", false, "end on the first event from a different actor, whatever its kind, as acs wait always did before it told a waking event from a quiet one")
	showCursor := fs.Bool("cursor", false, "print your agent type's stored cursor, how many events wait after it, and how many of those are waking, then exit")
	var resetCursor resetCursorFlag
	fs.Var(&resetCursor, "reset-cursor", "set your agent type's stored cursor to N, or clear it with no value (humans only); exits without waiting")
	if err := parseNone(fs, args); err != nil {
		return err
	}
	if *after < -1 {
		return errors.New("--after must be 0 or more")
	}
	if *poll > 0 && *poll < minWaitPoll {
		return fmt.Errorf("--poll must be at least %s", minWaitPoll)
	}
	if *settle < -1 {
		return errors.New("--settle must be 0 or more")
	}
	if *showCursor && resetCursor.given {
		return errors.New("give --cursor or --reset-cursor, not both")
	}
	if (*showCursor || resetCursor.given) && (*after >= 0 || *timeout > 0 || *poll > 0 || *settle >= 0 || *everyEvent) {
		return errors.New("--cursor and --reset-cursor stand alone; they do not combine with --after, --timeout, --poll, --settle or --every-event")
	}

	p, a, err := loadWithActor(dir)
	if err != nil {
		return err
	}

	if *showCursor {
		seq, ok, waiting, waking, err := p.CursorStatus(a.Name)
		if err != nil {
			return err
		}
		if !ok {
			fmt.Println("no cursor")
			return nil
		}
		fmt.Printf("cursor: %d (%d event(s) waiting, %d waking)\n", seq, waiting, waking)
		return nil
	}
	if resetCursor.given {
		if err := p.ResetCursor(a, resetCursor.seq, resetCursor.clear); err != nil {
			return err
		}
		if resetCursor.clear {
			fmt.Println("cursor cleared")
			return nil
		}
		fmt.Printf("cursor set to %d\n", resetCursor.seq)
		return nil
	}

	resolvedSettle := *settle
	if resolvedSettle < 0 {
		resolvedSettle = defaultWaitSettle
	}
	opts := board.WaitOptions{
		Timeout: *timeout, TriggerPoll: *poll, Errors: os.Stderr,
		Settle: resolvedSettle, EveryEvent: *everyEvent,
	}
	switch {
	case *after >= 0:
		opts.After, opts.AfterSet = *after, true
	default:
		if seq, ok, err := p.ReadCursor(a.Name); err != nil {
			return err
		} else if ok {
			opts.After, opts.AfterSet = seq, true
		}
	}

	withRecordOnSignal, disarmRemoveOnSignal := removeRecordOnSignal()
	stopRecordingWait, err := withRecordOnSignal(func() (func(), error) { return p.RecordWait(a) })
	if err != nil {
		disarmRemoveOnSignal()
		return err
	}
	defer stopRecordingWait()
	defer disarmRemoveOnSignal()

	res, err := p.Wait(a, opts)
	if err != nil {
		return err
	}
	describe := board.DescribeWait
	if *full {
		describe = board.Describe
	}
	for _, e := range res.Events {
		fmt.Println(describe(e))
	}
	for _, v := range slices.Concat(res.Stale, res.Background) {
		fmt.Println(v)
	}
	if err := p.WriteCursor(a.Name, res.Last); err != nil {
		return err
	}
	if res.LastPass != nil {
		fmt.Println(res.LastPass.Summary())
	}
	next := "acs wait"
	if *poll > 0 {
		next += " --poll " + poll.String()
	}
	if *timeout > 0 {
		next += " --timeout " + timeout.String()
	}
	if *everyEvent {
		next += " --every-event"
	}
	fmt.Printf("next: %s\n", next)
	if !res.Matched {
		return errWaitTimeout
	}
	return nil
}
