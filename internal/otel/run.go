package otel

import (
	"context"
	"fmt"
	"io"
	"math"
	"os"
	"time"

	"github.com/ditrytus/acs/internal/board"
	"github.com/ditrytus/acs/internal/eventlog"
)

// PollInterval is how often a following exporter looks at the log.
const PollInterval = 500 * time.Millisecond

// maxBackoff is the longest wait between two tries after a failed export.
const maxBackoff = 30 * time.Second

// batchSize is the most spans, and the most log records, one request carries.
const batchSize = 256

// RunOptions are the choices of [Run].
type RunOptions struct {
	// Once exports the pending spans and returns.
	Once bool
	// Replay deletes the cursor first, so that the whole history goes out.
	Replay bool
	// Out receives the warnings of the exporter.
	Out io.Writer
}

// replayWarning is the line that a replay prints before it sends.
const replayWarning = "replay: sending the whole history now; a store that already holds it will count every span twice in its metrics"

// Run exports the spans of the project that closed after the cursor, and,
// unless opts.Once is set, follows the log and exports each span the moment
// its closing event lands, until ctx ends. The cursor moves after each
// successful export. Run never writes to the log. It derives with the profile
// as it is on disk: it loads the project again when its source files change.
func Run(ctx context.Context, p *board.Project, x *Exporter, opts RunOptions) error {
	if opts.Out == nil {
		opts.Out = os.Stderr
	}
	if opts.Replay {
		fmt.Fprintln(opts.Out, replayWarning)
		if err := p.ClearOtelCursor(); err != nil {
			return err
		}
	}
	if !opts.Once {
		if err := p.WriteOtelPID(os.Getpid()); err != nil {
			return err
		}
		defer p.RemoveOtelPID(os.Getpid())
	}
	cursor, err := p.ReadOtelCursor()
	if err != nil {
		return err
	}
	// The zero Reloader loads at the first pass, so that a change made since
	// the caller loaded p is not lost.
	f := &follower{p: p, x: x, out: opts.Out, warned: map[string]bool{}}
	size := int64(-1)
	wait, lastFailure := PollInterval, ""
	for {
		size, cursor, err = f.pass(ctx, cursor, size)
		if opts.Once {
			return err
		}
		switch {
		case err == nil:
			wait, lastFailure = PollInterval, ""
		case ctx.Err() == nil:
			if msg := err.Error(); msg != lastFailure {
				fmt.Fprintf(opts.Out, "acs otel: %v\n", err)
				lastFailure = msg
			}
			wait = min(wait*2, maxBackoff)
		}
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(wait):
		}
	}
}

// A follower is what [Run] keeps from one pass to the next.
type follower struct {
	p        *board.Project
	x        *Exporter
	out      io.Writer
	reloader board.Reloader
	// warned holds the unknown workflows that a line was printed for.
	warned map[string]bool
}

// reload takes the project as it is on disk now, or keeps the last good one.
func (f *follower) reload() {
	p, err := f.reloader.Reload(f.p)
	if err != nil {
		fmt.Fprintf(f.out, "acs otel: could not reload the project, keeping the last good one: %v\n", err)
	}
	f.p = p
}

// derive is [DeriveAll] with the current project, plus one warning for each
// workflow that the profile does not have.
func (f *follower) derive(events []eventlog.Event) ([]Span, []LogRecord) {
	d := derive(f.p, events)
	for _, u := range d.unknown {
		if !f.warned[u.workflow] {
			f.warned[u.workflow] = true
			fmt.Fprintf(f.out, "acs otel: task %s: the profile has no workflow %q; its spans have no status category or owner\n", u.task, u.workflow)
		}
	}
	return d.out, d.logs
}

// pass exports what closed after cursor, when the log grew past size. It
// returns the new size and cursor. A failed export keeps the old size, so
// that the next pass tries again.
func (f *follower) pass(ctx context.Context, cursor int, size int64) (int64, int, error) {
	info, err := os.Stat(f.p.Log.Path())
	if os.IsNotExist(err) || (err == nil && info.Size() == size) {
		return size, cursor, nil
	}
	if err != nil {
		return size, cursor, err
	}
	events, err := f.p.Log.ReadAll()
	if err != nil {
		return size, cursor, err
	}
	// After the read, so that the profile is at least as new as the events.
	f.reload()
	allSpans, allLogs := f.derive(events)
	var spans []Span
	for _, s := range allSpans {
		if s.EndSeq > cursor {
			spans = append(spans, s)
		}
	}
	var logs []LogRecord
	if f.x.LogsEnabled() {
		for _, l := range allLogs {
			if l.Seq > cursor {
				logs = append(logs, l)
			}
		}
	}
	for len(spans) > 0 || len(logs) > 0 {
		// hi is the highest sequence this request carries; the cursor moves
		// to it, so that a failed request sends both kinds again.
		hi := math.MaxInt
		if len(spans) > batchSize {
			hi = spans[batchSize-1].EndSeq
			if spans[batchSize].EndSeq == hi {
				hi--
			}
		}
		if len(logs) > batchSize {
			hi = min(hi, logs[batchSize-1].Seq)
		}
		// An event closes at most four spans, so a window of batchSize
		// holds at least one span or record: the loop always moves.
		sn := countUpTo(len(spans), func(i int) int { return spans[i].EndSeq }, hi)
		ln := countUpTo(len(logs), func(i int) int { return logs[i].Seq }, hi)
		if err := f.x.Export(ctx, spans[:sn]); err != nil {
			return size, cursor, fmt.Errorf("export: %w", err)
		}
		if err := f.x.ExportLogs(ctx, logs[:ln]); err != nil {
			return size, cursor, fmt.Errorf("export logs: %w", err)
		}
		last := hi
		if hi == math.MaxInt {
			last = 0
			if sn > 0 {
				last = spans[sn-1].EndSeq
			}
			if ln > 0 {
				last = max(last, logs[ln-1].Seq)
			}
		}
		if last > cursor {
			if err := f.p.WriteOtelCursor(last); err != nil {
				return size, cursor, err
			}
			cursor = last
		}
		spans, logs = spans[sn:], logs[ln:]
	}
	return info.Size(), cursor, nil
}

// countUpTo returns how many of the n leading items have a sequence of at
// most hi, the sequences being in ascending order.
func countUpTo(n int, seq func(int) int, hi int) int {
	c := 0
	for c < n && seq(c) <= hi {
		c++
	}
	return c
}
