package main

import (
	"errors"
	"fmt"
	"os"
	"strconv"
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

func runWait(dir string, args []string) error {
	fs := newFlags("wait")
	after := fs.Int("after", -1, "sequence to wait after (default: your agent type's stored cursor, or the log's last sequence if it has none)")
	timeout := fs.Duration("timeout", 0, "give up with no match after this duration, and exit 3 (default: wait with no limit)")
	poll := fs.Duration("poll", 0, "run acs poll's pass at this interval while waiting, "+minWaitPoll.String()+" minimum (default: do not poll triggers)")
	full := fs.Bool("full", false, "print each event's free text in full, as acs log does, instead of cutting it")
	showCursor := fs.Bool("cursor", false, "print your agent type's stored cursor and how many events wait after it, then exit")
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
	if *showCursor && resetCursor.given {
		return errors.New("give --cursor or --reset-cursor, not both")
	}
	if (*showCursor || resetCursor.given) && (*after >= 0 || *timeout > 0 || *poll > 0) {
		return errors.New("--cursor and --reset-cursor stand alone; they do not combine with --after, --timeout or --poll")
	}

	p, a, err := loadWithActor(dir)
	if err != nil {
		return err
	}

	if *showCursor {
		seq, ok, waiting, err := p.CursorStatus(a.Name)
		if err != nil {
			return err
		}
		if !ok {
			fmt.Println("no cursor")
			return nil
		}
		fmt.Printf("cursor: %d (%d event(s) waiting)\n", seq, waiting)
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

	opts := board.WaitOptions{Timeout: *timeout, TriggerPoll: *poll, Errors: os.Stderr}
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

	stopRecordingWait, err := p.RecordWait(a)
	if err != nil {
		return err
	}
	defer stopRecordingWait()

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
	if err := p.WriteCursor(a.Name, res.Last); err != nil {
		return err
	}
	next := "acs wait"
	if *poll > 0 {
		next += " --poll " + poll.String()
	}
	if *timeout > 0 {
		next += " --timeout " + timeout.String()
	}
	fmt.Printf("next: %s\n", next)
	if !res.Matched {
		return errWaitTimeout
	}
	return nil
}
