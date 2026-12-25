package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/ditrytus/acs/internal/board"
	"github.com/ditrytus/acs/internal/dashboard"
	"github.com/ditrytus/acs/internal/otel"
)

// runUp implements `acs up [--dry-run] [--all] [--no-dashboard] [--no-otel]
// [--no-relay]`:
// it brings back the sessions of the project that are needed now, or with
// --all every session that acs did not close, the dashboard, the trace
// exporter and the relay, for a human only. See [board.Project.Up].
func runUp(dir string, args []string) error {
	fs := newFlags("up")
	dry := fs.Bool("dry-run", false, "print what each session would get, and change nothing")
	all := fs.Bool("all", false, "bring back also the sessions of roles that do not own their task now")
	noDashboard := fs.Bool("no-dashboard", false, "leave the dashboard out")
	noOtel := fs.Bool("no-otel", false, "leave the trace exporter out")
	noRelay := fs.Bool("no-relay", false, "leave the relay out")
	if err := parseNone(fs, args); err != nil {
		return err
	}
	p, a, err := loadWithActor(dir)
	if err != nil {
		return err
	}
	backend, err := board.DefaultBackend()
	if err != nil {
		return err
	}
	opts := board.UpOptions{DryRun: *dry, All: *all}
	if !*noDashboard {
		bin, err := os.Executable()
		if err != nil {
			return err
		}
		port := dashboard.DefaultPort(p.Config.Name)
		opts.Dashboard = &board.UpDashboard{
			Command: bin,
			Port:    port,
			Alive:   func(ctx context.Context) bool { return dashboardAnswers(ctx, p.Config.Name, port) },
		}
	}

	if !*noOtel {
		bin, err := os.Executable()
		if err != nil {
			return err
		}
		opts.Otel = &board.UpOtel{Command: bin, Configured: otel.Configured(os.Getenv, p.Config), Env: otelEnv()}
	}

	if !*noRelay {
		bin, err := os.Executable()
		if err != nil {
			return err
		}
		opts.Relay = &board.UpRelay{Command: bin}
	}

	lines, err := p.Up(context.Background(), a, backend, opts, func(l board.UpLine) { fmt.Println(l) })
	if err != nil {
		return err
	}
	if *dry {
		fmt.Fprintln(os.Stderr, "acs up: dry run, nothing changed")
		return nil
	}
	failed := 0
	for _, l := range lines {
		if l.Failed {
			failed++
		}
	}
	if err := afterWrite(p, true); err != nil {
		return err
	}
	if failed > 0 {
		return fmt.Errorf("%d of %d failed", failed, len(lines))
	}
	return nil
}

// dashboardAnswers reports whether the dashboard of the project called name
// answers on port: it asks for the project, and compares the name, so that
// the dashboard of another project on the same port does not count.
func dashboardAnswers(ctx context.Context, name string, port int) bool {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, dashboard.Address(port)+"/api/project", nil)
	if err != nil {
		return false
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	var got struct {
		Name string `json:"name"`
	}
	if resp.StatusCode != http.StatusOK || json.NewDecoder(resp.Body).Decode(&got) != nil {
		return false
	}
	return got.Name == name
}

// otelEnv returns the OTEL_* variables of the shell, as NAME=value.
func otelEnv() []string {
	var out []string
	for _, kv := range os.Environ() {
		if strings.HasPrefix(kv, "OTEL_") {
			out = append(out, kv)
		}
	}
	return out
}
