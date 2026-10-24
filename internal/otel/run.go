package otel

import (
	"context"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/ditrytus/acs/internal/board"
)

// PollInterval is how often a following exporter looks at the log.
const PollInterval = 500 * time.Millisecond

// maxBackoff is the longest wait between two tries after a failed export.
const maxBackoff = 30 * time.Second

// batchSize is the most spans one request carries.
const batchSize = 256

// RunOptions are the choices of [Run].
type RunOptions struct {
	// Once exports the pending spans and returns.
	Once bool
	// Replay deletes the cursor first, so that the whole history goes out.
	Replay bool
	// Out receives the warnings of a following exporter.
	Out io.Writer
}

// Run exports the spans of the project that closed after the cursor, and,
// unless opts.Once is set, follows the log and exports each span the moment
// its closing event lands, until ctx ends. The cursor moves after each
// successful export. Run never writes to the log.
func Run(ctx context.Context, p *board.Project, x *Exporter, opts RunOptions) error {
	if opts.Out == nil {
		opts.Out = os.Stderr
	}
	if opts.Replay {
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
	size := int64(-1)
	wait, lastFailure := PollInterval, ""
	for {
		size, cursor, err = pass(ctx, p, x, cursor, size)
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

// pass exports what closed after cursor, when the log grew past size. It
// returns the new size and cursor. A failed export keeps the old size, so
// that the next pass tries again.
func pass(ctx context.Context, p *board.Project, x *Exporter, cursor int, size int64) (int64, int, error) {
	info, err := os.Stat(p.Log.Path())
	if os.IsNotExist(err) || (err == nil && info.Size() == size) {
		return size, cursor, nil
	}
	if err != nil {
		return size, cursor, err
	}
	events, err := p.Log.ReadAll()
	if err != nil {
		return size, cursor, err
	}
	var pending []Span
	for _, s := range Derive(p, events) {
		if s.EndSeq > cursor {
			pending = append(pending, s)
		}
	}
	for len(pending) > 0 {
		n := min(batchSize, len(pending))
		batch := pending[:n]
		if err := x.Export(ctx, batch); err != nil {
			return size, cursor, fmt.Errorf("export: %w", err)
		}
		last := batch[n-1].EndSeq
		if n < len(pending) && pending[n].EndSeq == last {
			last--
		}
		if err := p.WriteOtelCursor(last); err != nil {
			return size, cursor, err
		}
		cursor, pending = last, pending[n:]
	}
	return info.Size(), cursor, nil
}
