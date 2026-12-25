// Package relay is the process that `acs relay` starts. It runs the poll pass
// for one board, with no agent.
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
	// Out receives a line for each move of a pass. Errors receives each error
	// once while it repeats from pass to pass, and again when it comes back.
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
		go reexec.Watch(ctx, "acs relay", holdWhile(ctx, &busy))
	}

	r := newRunner(p, opts)
	fmt.Fprintf(opts.Out, "relay: a pass %s after the last one ended\n", p.Config.RelayInterval())
	for {
		busy.Lock()
		err := r.pass()
		busy.Unlock()
		if errors.Is(err, board.ErrInterrupted) {
			return nil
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

// holdWhile returns the hold of a restart: it takes busy, so it returns when
// no pass runs, and no pass starts until release.
func holdWhile(ctx context.Context, busy *sync.Mutex) reexec.Hold {
	return func(context.Context) (func(), bool, bool) {
		waited := !busy.TryLock()
		if waited {
			busy.Lock()
		}
		return busy.Unlock, waited, ctx.Err() == nil
	}
}

// A runner holds what one pass of [Run] takes over from the last.
type runner struct {
	opts     Options
	p        *board.Project
	reloader *board.Reloader
	follower *board.Follower
	// pending is a loaded project that does not fold the log yet, or nil.
	pending *board.Project
	// printed holds the text of each error of the last pass.
	printed map[string]bool
}

func newRunner(p *board.Project, opts Options) *runner {
	return &runner{opts: opts, p: p, reloader: board.NewReloader(p), follower: p.Follow()}
}

// report prints each error of a pass that the pass before did not have.
func (r *runner) report(errs []error) {
	now := map[string]bool{}
	for _, err := range errs {
		msg := err.Error()
		if !r.printed[msg] && !now[msg] {
			fmt.Fprintln(r.opts.Errors, "acs relay:", msg)
		}
		now[msg] = true
	}
	r.printed = now
}

// reload takes a changed project over, once it can fold the log. Until then
// the last good one stays.
func (r *runner) reload() error {
	next, err := r.reloader.Reload(r.p)
	if err != nil {
		return fmt.Errorf("could not reload the project, keeping the last good one: %w", err)
	}
	if next != r.p {
		r.pending = next
	}
	if r.pending == nil {
		return nil
	}
	follower := r.pending.Follow()
	if _, err := follower.Next(); err != nil {
		return fmt.Errorf("the reloaded profile does not agree with the log, keeping the last good one: %w", err)
	}
	r.p, r.follower, r.pending = r.pending, follower, nil
	return nil
}

// pass runs one pass, prints what it did and its new errors, and calls
// [Options.AfterWrite] when the log grew, also for a pass that was cut short.
func (r *runner) pass() (err error) {
	var errs []error
	defer func() {
		if err != nil && !errors.Is(err, board.ErrInterrupted) {
			errs = append(errs, err)
		}
		r.report(errs)
	}()
	if err := r.reload(); err != nil {
		errs = append(errs, err)
	}
	before, err := r.follower.Next()
	if err != nil {
		return err
	}
	res, err := r.p.RelayPass(r.follower.Next)
	for _, m := range res.Moved {
		fmt.Fprintln(r.opts.Out, m)
	}
	errs = append(errs, res.Errors...)
	after, rerr := r.follower.Next()
	if rerr != nil {
		return errors.Join(err, rerr)
	}
	if after.EventCount() != before.EventCount() && r.opts.AfterWrite != nil {
		err = errors.Join(err, r.opts.AfterWrite(r.p))
	}
	return err
}
