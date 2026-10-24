package main

import (
	"context"
	"errors"
	"os"
	"os/signal"
	"syscall"

	"github.com/ditrytus/acs/internal/otel"
)

// runOtel implements `acs otel [--once] [--replay] [--logs]`: it derives
// OpenTelemetry spans from the log and sends them to an OTLP/HTTP endpoint,
// each the moment its closing event lands, and with --logs every event too
// as a log record. See [otel.Run].
func runOtel(dir string, args []string) error {
	fs := newFlags("otel")
	once := fs.Bool("once", false, "export the pending spans and exit")
	replay := fs.Bool("replay", false, "forget the cursor first, so that the whole history is sent again")
	logs := fs.Bool("logs", false, "also send every event of a task as a log record")
	if err := parseNone(fs, args); err != nil {
		return err
	}
	p, err := load(dir)
	if err != nil {
		return err
	}
	ep, err := otel.ResolveEndpoint(os.Getenv, p.Config)
	if err != nil {
		return err
	}
	sendLogs := *logs || (p.Config.Otel != nil && p.Config.Otel.Logs)
	if sendLogs {
		if err := otel.CheckLogs(os.Getenv, ep); err != nil {
			return err
		}
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	x, err := otel.NewExporter(ctx, p, ep, sendLogs)
	if err != nil {
		return err
	}
	defer func() { _ = x.Shutdown(context.Background()) }()
	return otel.Run(ctx, p, x, otel.RunOptions{Once: *once, Replay: *replay})
}

// isUsageError reports whether err is a refusal that the caller fixes by
// changing the environment or acs.yaml.
func isUsageError(err error) bool { return errors.Is(err, otel.ErrUsage) }
