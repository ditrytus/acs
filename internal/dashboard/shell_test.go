package dashboard

import (
	"strings"
	"testing"

	_ "github.com/ditrytus/acs/internal/harness/claudecode" // registers the default harness
	"github.com/ditrytus/acs/internal/version"
)

func env(kv map[string]string) func(string) string {
	return func(key string) string { return kv[key] }
}

func TestRefuseAgentShellRefusesWhenACSAgentIsSet(t *testing.T) {
	err := RefuseAgentShell(env(map[string]string{"ACS_AGENT": "developer"}), false)
	if err == nil || !strings.Contains(err.Error(), "developer") {
		t.Fatalf("err = %v, want a refusal naming the agent type", err)
	}
}

func TestRefuseAgentShellRefusesInAClaudeCodeSession(t *testing.T) {
	err := RefuseAgentShell(env(map[string]string{"CLAUDECODE": "1"}), false)
	if err == nil || !strings.Contains(err.Error(), "session") {
		t.Fatalf("err = %v, want a refusal naming the harness session", err)
	}
}

func TestRefuseAgentShellPassesForAPlainHuman(t *testing.T) {
	if err := RefuseAgentShell(env(nil), false); err != nil {
		t.Fatalf("err = %v, want nil for an empty environment", err)
	}
}

func withBuild(t *testing.T, build string) {
	t.Helper()
	old := version.Build
	version.Build = build
	t.Cleanup(func() { version.Build = old })
}

func TestRefuseAgentShellPassesForADevBuildOnAFixture(t *testing.T) {
	withBuild(t, version.Dev)
	for name, kv := range map[string]map[string]string{
		"ACS_AGENT":     {"ACS_AGENT": "developer"},
		"harness shell": {"CLAUDECODE": "1"},
	} {
		if err := RefuseAgentShell(env(kv), true); err != nil {
			t.Errorf("%s: err = %v, want nil on a fixture in a development build", name, err)
		}
	}
}

func TestRefuseAgentShellRefusesOutsideADevBuildOnAFixture(t *testing.T) {
	withBuild(t, version.Release)
	if err := RefuseAgentShell(env(map[string]string{"ACS_AGENT": "developer"}), true); err == nil {
		t.Fatal("a release build must refuse an agent's shell, even on a fixture")
	}
	withBuild(t, version.Dev)
	err := RefuseAgentShell(env(map[string]string{"ACS_AGENT": "developer"}), false)
	if err == nil || !strings.Contains(err.Error(), "fixture: true") {
		t.Fatalf("err = %v, want a refusal that names the fixture way to test", err)
	}
}
