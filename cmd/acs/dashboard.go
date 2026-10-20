package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"runtime"

	"github.com/ditrytus/acs/internal/dashboard"
)

// runDashboard implements `acs dashboard [--port N] [--open] [--no-reexec]`:
// it serves the project as an HTTP JSON API and one live event stream, for
// the human only (see [dashboard.RefuseAgentShell]).
func runDashboard(dir string, args []string) error {
	fs := newFlags("dashboard")
	port := fs.Int("port", 0, "port to listen on (default: derived from the project name)")
	open := fs.Bool("open", false, "open the URL in the browser")
	noReexec := fs.Bool("no-reexec", false, "do not restart when the installed binary changes")
	if err := parseNone(fs, args); err != nil {
		return err
	}
	p, err := load(dir)
	if err != nil {
		return err
	}
	if err := dashboard.RefuseAgentShell(os.Getenv, p.Config.Fixture); err != nil {
		return err
	}
	if *port == 0 {
		*port = dashboard.DefaultPort(p.Config.Name)
	}
	srv, err := dashboard.New(p, *port)
	if err != nil {
		return fmt.Errorf("acs dashboard: port %d is taken (%w); pick a free one with --port N", *port, err)
	}
	fmt.Println(srv.URL())
	if *open {
		if err := openBrowser(srv.URL()); err != nil {
			fmt.Fprintf(os.Stderr, "acs dashboard: warning: could not open the browser: %v\n", err)
		}
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if !*noReexec {
		go dashboard.WatchExecutable(ctx)
	}
	return srv.Run(ctx)
}

// openBrowser opens url in the human's default browser.
func openBrowser(url string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", url)
	case "windows":
		cmd = exec.Command("cmd", "/c", "start", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	return cmd.Start()
}
