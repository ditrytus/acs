package dashboard

import (
	"context"
	"fmt"
	"net"
	"os"
	"os/signal"
	"testing"
)

// TestDevServer serves [bigFixture] until interrupted, for looking at the
// picture with a real browser. It is the only way to look at it: `acs
// dashboard` itself refuses to start in an agent's own shell (see
// [RefuseAgentShell]), because it is for the human alone, so a developer
// session cannot run the CLI command against its own work. This test calls
// [newServer] directly instead — the same package-internal entry point
// [newFixtureServer] uses for the handler tests — which carries no such
// refusal, since it is not the human-only boundary; only `acs dashboard`
// itself is.
//
// It is skipped unless ACS_DASHBOARD_DEV is set, so `go test ./...` never
// hangs on it. Run it with:
//
//	ACS_DASHBOARD_DEV=1 go test ./internal/dashboard -run TestDevServer -v -timeout 0
//
// then open the URL it prints, and Ctrl-C the process when done.
func TestDevServer(t *testing.T) {
	if os.Getenv("ACS_DASHBOARD_DEV") == "" {
		t.Skip("set ACS_DASHBOARD_DEV=1 to serve the big fixture for a visual check; see this test's own doc comment")
	}
	p, _ := bigFixture(t)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv, err := newServer(p, ln)
	if err != nil {
		t.Fatal(err)
	}
	fmt.Println(srv.URL())

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := srv.Run(ctx); err != nil {
		t.Fatal(err)
	}
}
