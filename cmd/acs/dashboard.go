package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"runtime"

	"github.com/ditrytus/acs/internal/board"
	"github.com/ditrytus/acs/internal/dashboard"
)

// runDashboard implements `acs dashboard [--url] [--port N] [--open]
// [--no-reexec]`: it serves the project as an HTTP JSON API and one live event
// stream, for the human only (see [dashboard.RefuseAgentShell]). With --url it
// only prints the address, for any caller.
func runDashboard(dir string, args []string) error {
	fs := newFlags("dashboard")
	url := fs.Bool("url", false, "print the address and start nothing")
	port := fs.Int("port", 0, "port to listen on (default: derived from the project name)")
	open := fs.Bool("open", false, "open the URL in the browser")
	noReexec := fs.Bool("no-reexec", false, "do not restart when the installed binary changes")
	if err := parseNone(fs, args); err != nil {
		return err
	}
	if *url && (*open || *noReexec) {
		return errors.New("--url starts nothing, so it takes no --open and no --no-reexec")
	}
	p, err := load(dir)
	if err != nil {
		return err
	}
	if *port == 0 {
		*port = dashboard.DefaultPort(p.Config.Name)
	}
	if *url {
		if *port < 1 || *port > 65535 {
			return fmt.Errorf("%d is not a port; pick one from 1 to 65535", *port)
		}
		fmt.Println(dashboard.Address(*port))
		return nil
	}
	if err := dashboard.RefuseAgentShell(os.Getenv, p.Config.Fixture); err != nil {
		return err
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
	// A signal that stops the check of a move from the page ends the server too.
	go func() {
		select {
		case <-board.Interrupted():
			stop()
		case <-ctx.Done():
		}
	}()
	if !*noReexec {
		go dashboard.WatchExecutable(ctx)
	}
	return srv.Run(ctx)
}

// openBrowser opens url in the human's default browser.
func openBrowser(url string) error {
	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		cmd = exec.Command("cmd", "/c", "start", url)
	} else {
		cmd = exec.Command(dashboard.SystemOpener(), url)
	}
	return cmd.Start()
}
