package main

import (
	"fmt"
	"net"
	"os"
	"strings"
	"syscall"
	"testing"

	"github.com/ditrytus/acs/internal/dashboard"
	"github.com/ditrytus/acs/internal/version"
)

// asReleaseBuild makes the guard treat the test binary as a release build,
// which refuses an agent's shell even on a fixture project.
func asReleaseBuild(t *testing.T) {
	t.Helper()
	old := version.Build
	version.Build = version.Release
	t.Cleanup(func() { version.Build = old })
}

// TestRunDashboardRefusesInAnAgentShell checks the CLI wiring for
// [dashboard.RefuseAgentShell]: with ACS_AGENT set, `acs dashboard` must
// refuse before it ever tries to bind a port. The HTTP internals are
// internal/dashboard's own tests.
func TestRunDashboardRefusesInAnAgentShell(t *testing.T) {
	t.Setenv("ACS_AGENT", "developer")
	asReleaseBuild(t)
	_, root, _ := outputFixture(t)

	err := runDashboard(root, nil)
	if err == nil || !strings.Contains(err.Error(), "developer") {
		t.Fatalf("err = %v, want a refusal naming the agent type", err)
	}
}

// TestRunDashboardAcceptsNoReexecFlag checks that `--no-reexec` is a flag
// runDashboard's own [flag.FlagSet] declares: an unrecognized flag would
// fail parsing before ever reaching [dashboard.RefuseAgentShell], and the
// error would not name the agent type the way this one must.
func TestRunDashboardAcceptsNoReexecFlag(t *testing.T) {
	t.Setenv("ACS_AGENT", "developer")
	asReleaseBuild(t)
	_, root, _ := outputFixture(t)

	err := runDashboard(root, []string{"--no-reexec"})
	if err == nil || !strings.Contains(err.Error(), "developer") {
		t.Fatalf("err = %v, want the same agent-shell refusal as with no flags", err)
	}
}

// TestRunDashboardURLPrintsTheAddress checks that `--url` answers an agent's
// shell, which the serving command refuses, with the default port or the
// port that `--port` names.
func TestRunDashboardURLPrintsTheAddress(t *testing.T) {
	t.Setenv("ACS_AGENT", "developer")
	asReleaseBuild(t)
	p, root, _ := outputFixture(t)

	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"--url"}, fmt.Sprintf("http://127.0.0.1:%d\n", dashboard.DefaultPort(p.Config.Name))},
		{[]string{"--url", "--port", "7900"}, "http://127.0.0.1:7900\n"},
	} {
		got, err := captureStdout(t, func() error { return runDashboard(root, tc.args) })
		if err != nil || got != tc.want {
			t.Errorf("runDashboard(%v) printed %q, err %v; want %q", tc.args, got, err, tc.want)
		}
	}
}

// TestRunDashboardURLAnswersWhileThePortIsTaken checks that `--url` binds no
// port: it prints the default address while another listener holds the port.
func TestRunDashboardURLAnswersWhileThePortIsTaken(t *testing.T) {
	p, root, _ := outputFixture(t)
	port := dashboard.DefaultPort(p.Config.Name)
	// A failure to listen means that another process holds the port already.
	if ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port)); err == nil {
		t.Cleanup(func() { _ = ln.Close() })
	}

	got, err := captureStdout(t, func() error { return runDashboard(root, []string{"--url"}) })
	if want := dashboard.Address(port) + "\n"; err != nil || got != want {
		t.Errorf("--url printed %q, err %v; want %q", got, err, want)
	}
}

// TestRunDashboardURLRefusesAPortOutOfRange checks that `--url`, which never
// binds the port, does not print an address that nothing can listen on.
func TestRunDashboardURLRefusesAPortOutOfRange(t *testing.T) {
	_, root, _ := outputFixture(t)

	for _, port := range []string{"-1", "65536"} {
		got, err := captureStdout(t, func() error { return runDashboard(root, []string{"--url", "--port", port}) })
		if err == nil || !strings.Contains(err.Error(), port) || got != "" {
			t.Errorf("--url --port %s printed %q, err %v; want a refusal that names the port", port, got, err)
		}
	}
}

// TestRunDashboardURLRefusesTheFlagsOfAServer checks that `--url`, which
// starts nothing, does not silently drop a flag that acts on a server.
func TestRunDashboardURLRefusesTheFlagsOfAServer(t *testing.T) {
	_, root, _ := outputFixture(t)

	for _, flag := range []string{"--open", "--no-reexec"} {
		got, err := captureStdout(t, func() error { return runDashboard(root, []string{"--url", flag}) })
		if err == nil || !strings.Contains(err.Error(), flag) || got != "" {
			t.Errorf("--url %s printed %q, err %v; want a refusal that names the flag", flag, got, err)
		}
	}
}

// TestListenFailureMessage checks that only an address in use is called
// taken, and that the prefix of the command is not in the message.
func TestListenFailureMessage(t *testing.T) {
	inUse := &dashboard.ListenError{Port: 8080, Err: &net.OpError{Op: "listen", Err: os.NewSyscallError("bind", syscall.EADDRINUSE)}}
	denied := &dashboard.ListenError{Port: 80, Err: &net.OpError{Op: "listen", Err: os.NewSyscallError("bind", syscall.EACCES)}}

	if got := listenFailure(inUse).Error(); !strings.HasPrefix(got, "port 8080 is taken (") || !strings.HasSuffix(got, "); pick a free one with --port N") {
		t.Errorf("address in use: %q", got)
	}
	got := listenFailure(denied).Error()
	if strings.Contains(got, "is taken") || !strings.Contains(got, "permission denied") || strings.Contains(got, "acs dashboard:") {
		t.Errorf("permission denied: %q", got)
	}
}

// TestRunDashboardRefusesANumberThatIsNotAPort checks the range for the
// serving form, as --url checks it.
func TestRunDashboardRefusesANumberThatIsNotAPort(t *testing.T) {
	_, root, _ := outputFixture(t)

	err := runDashboard(root, []string{"--port", "70000"})
	if err == nil || err.Error() != "70000 is not a port; pick one from 1 to 65535" {
		t.Fatalf("err = %v", err)
	}
}
