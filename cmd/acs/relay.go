package main

import (
	"context"
	"os"
	"os/signal"

	"github.com/ditrytus/acs/internal/board"
	"github.com/ditrytus/acs/internal/relay"
)

// runRelay implements `acs relay`: it runs the poll pass for the board until a
// signal stops it. See [relay.Run].
func runRelay(dir string, args []string) error {
	fs := newFlags("relay")
	if err := parseNone(fs, args); err != nil {
		return err
	}
	p, err := load(dir)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	sigs := make(chan os.Signal, 1)
	signal.Notify(sigs, append(board.StopSignals(), os.Interrupt)...)
	defer signal.Stop(sigs)
	go func() {
		select {
		case <-sigs:
			cancel()
			// The probes of the running pass must end before the process does.
			board.StopCommands()
		case <-ctx.Done():
		}
	}()
	return relay.Run(ctx, p, relay.Options{
		Out: os.Stdout, Errors: os.Stderr, Restart: true,
		AfterWrite: func(p *board.Project) error { return afterWrite(p, true) },
	})
}
