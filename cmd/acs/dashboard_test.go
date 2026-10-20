package main

import (
	"strings"
	"testing"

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
