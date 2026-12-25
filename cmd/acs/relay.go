package main

import (
	"context"
	"os"
	"os/signal"
	"time"

	"github.com/ditrytus/acs/internal/board"
	"github.com/ditrytus/acs/internal/relay"
)

// runRelay implements `acs relay`: it runs the poll pass for the board until a
// signal stops it. A second signal, or [relayStopGrace] after the first, ends
// the process when the pass does not end. See [relay.Run].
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
	sigs := make(chan os.Signal, 2)
	signal.Notify(sigs, append(board.StopSignals(), os.Interrupt)...)
	defer signal.Stop(sigs)
	ended := make(chan struct{})
	defer close(ended)
	go stopOnSignal(sigs, ended, relayStopGrace, func() {
		cancel()
		// The probes of the running pass must end before the process does.
		board.StopCommands()
	}, func() {
		p.RemoveRelayRecord()
		os.Exit(1)
	})
	return relay.Run(ctx, p, relay.Options{
		Out: os.Stdout, Errors: os.Stderr, Restart: true,
		AfterWrite: func(p *board.Project) error { return afterWrite(p, true) },
	})
}

// relayStopGrace is how long a relay that got a signal waits for its pass to
// end. It is longer than the wait of [board.StopCommands] for a killed probe.
const relayStopGrace = 10 * time.Second

// stopOnSignal calls stop at the first signal, and abandon at the second one
// or grace after the first, because a pass can hang in an action that no
// signal stops. It returns with no more calls when ended is closed.
func stopOnSignal(sigs <-chan os.Signal, ended <-chan struct{}, grace time.Duration, stop, abandon func()) {
	select {
	case <-sigs:
	case <-ended:
		return
	}
	go stop()
	select {
	case <-sigs:
	case <-time.After(grace):
	case <-ended:
		return
	}
	abandon()
}
