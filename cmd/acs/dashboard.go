package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"syscall"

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
	if *port < 1 || *port > 65535 {
		return fmt.Errorf("%d is not a port; pick one from 1 to 65535", *port)
	}
	if *url {
		fmt.Println(dashboard.Address(*port))
		return nil
	}
	if err := dashboard.RefuseAgentShell(os.Getenv, p.Config.Fixture); err != nil {
		return err
	}
	srv, err := dashboard.New(p, *port)
	var listenErr *dashboard.ListenError
	if errors.As(err, &listenErr) {
		return listenFailure(listenErr)
	}
	if err != nil {
		return err
	}
	fmt.Println(srv.URL())
	if *open {
		if err := openBrowser(srv.URL()); err != nil {
			fmt.Fprintf(os.Stderr, "acs dashboard: warning: could not open the browser: %v\n", err)
		}
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	// The commands of a move from the page stop before the server does, so that
	// none starts or stays while it shuts down. A signal that stops such a
	// command ends the server too.
	shutdown, cancel := context.WithCancel(context.Background())
	defer cancel()
	if !*noReexec {
		go srv.WatchExecutable(shutdown)
	}
	go func() {
		select {
		case <-ctx.Done():
		case <-board.Interrupted():
		}
		board.StopCommands()
		cancel()
	}()
	return srv.Run(shutdown)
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

// listenFailure words a failed listen: it says that the port is taken only
// when the address is in use.
func listenFailure(err *dashboard.ListenError) error {
	if errors.Is(err, syscall.EADDRINUSE) {
		return fmt.Errorf("port %d is taken (%w); pick a free one with --port N", err.Port, err)
	}
	return err
}
