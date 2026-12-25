// Package relay runs the poll pass for a board with no agent: the one process
// of a board that `acs relay` starts.
package relay

import (
	"context"
	"errors"
	"fmt"
	"io"
	"sync"
	"time"

	"github.com/ditrytus/acs/internal/board"
	"github.com/ditrytus/acs/internal/reexec"
)

// Options configures [Run].
type Options struct {
	// Out receives a line for each thing that a pass did, and Errors each
	// distinct error once.
	Out, Errors io.Writer

	// AfterWrite runs after a pass that wrote to the log, with the project as
	// the pass saw it. Nil does nothing.
	AfterWrite func(p *board.Project) error

	// Restart makes the relay replace itself when its binary is installed
	// again, between two passes.
	Restart bool
}

// Run runs the pass of [board.Project.Poll] for the board of p until ctx is
// canceled, or a signal stops the commands of the profile
// ([board.StopCommands]). The first pass runs at once. Each next one starts
// [board.Config.RelayInterval] after the last one ended. The project is loaded
// again when one of its files changes.
//
// Run records itself for the board and removes the record when it returns
// ([board.Project.RecordRelay]). It returns [board.ErrRelayRuns] while another
// relay runs.
func Run(ctx context.Context, p *board.Project, opts Options) error {
	release, err := p.RecordRelay()
	if err != nil {
		return err
	}
	defer release()

	// A pass holds busy, so that a restart waits for it to end.
	var busy sync.Mutex
	if opts.Restart {
		go reexec.Watch(ctx, "acs relay", func(context.Context) (func(), bool, bool) {
			waited := !busy.TryLock()
			if waited {
				busy.Lock()
			}
			return busy.Unlock, waited, ctx.Err() == nil
		})
	}

	r := &runner{opts: opts, p: p, reloader: board.NewReloader(p), follower: p.Follow(), seen: map[string]bool{}}
	fmt.Fprintf(opts.Out, "relay: a pass %s after the last one ended\n", p.Config.RelayInterval())
	for {
		busy.Lock()
		err := r.pass()
		busy.Unlock()
		if errors.Is(err, board.ErrInterrupted) {
			return nil
		}
		if err != nil {
			r.report(err)
		}
		select {
		case <-ctx.Done():
			return nil
		case <-board.Interrupted():
			return nil
		case <-time.After(r.p.Config.RelayInterval()):
		}
	}
}

// A runner holds what one pass of [Run] takes over from the last.
type runner struct {
	opts     Options
	p        *board.Project
	reloader *board.Reloader
	follower *board.Follower
	// seen holds the text of each error that was printed.
	seen map[string]bool
}

func (r *runner) report(err error) {
	if msg := err.Error(); !r.seen[msg] {
		r.seen[msg] = true
		fmt.Fprintln(r.opts.Errors, "acs relay:", msg)
	}
}

func (r *runner) pass() error {
	next, err := r.reloader.Reload(r.p)
	if err != nil {
		r.report(fmt.Errorf("could not reload the project, keeping the last good one: %w", err))
	}
	if next != r.p {
		r.p, r.follower = next, next.Follow()
	}
	before, err := r.follower.Next()
	if err != nil {
		return err
	}
	res, err := r.p.RelayPass(r.follower.Next)
	for _, m := range res.Moved {
		fmt.Fprintln(r.opts.Out, m)
	}
	for _, e := range res.Errors {
		r.report(e)
	}
	if err != nil {
		return err
	}
	after, err := r.follower.Next()
	if err != nil {
		return err
	}
	if after.EventCount() == before.EventCount() || r.opts.AfterWrite == nil {
		return nil
	}
	return r.opts.AfterWrite(r.p)
}
