package main

import (
	"strings"
	"testing"
)

// TestRunDashboardRefusesInAnAgentShell checks the CLI wiring for
// [dashboard.RefuseAgentShell]: with ACS_AGENT set, `acs dashboard` must
// refuse before it ever tries to bind a port. The HTTP internals are
// internal/dashboard's own tests.
func TestRunDashboardRefusesInAnAgentShell(t *testing.T) {
	t.Setenv("ACS_AGENT", "developer")
	_, root, _ := outputFixture(t)

	err := runDashboard(root, nil)
	if err == nil || !strings.Contains(err.Error(), "developer") {
		t.Fatalf("err = %v, want a refusal naming the agent type", err)
	}
}
