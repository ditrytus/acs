package dashboard

import (
	"strings"
	"testing"

	_ "github.com/ditrytus/acs/internal/harness/claudecode" // registers the default harness
)

func env(kv map[string]string) func(string) string {
	return func(key string) string { return kv[key] }
}

func TestRefuseAgentShellRefusesWhenACSAgentIsSet(t *testing.T) {
	err := RefuseAgentShell(env(map[string]string{"ACS_AGENT": "developer"}))
	if err == nil || !strings.Contains(err.Error(), "developer") {
		t.Fatalf("err = %v, want a refusal naming the agent type", err)
	}
}

func TestRefuseAgentShellRefusesInAClaudeCodeSession(t *testing.T) {
	err := RefuseAgentShell(env(map[string]string{"CLAUDECODE": "1"}))
	if err == nil || !strings.Contains(err.Error(), "session") {
		t.Fatalf("err = %v, want a refusal naming the harness session", err)
	}
}

func TestRefuseAgentShellPassesForAPlainHuman(t *testing.T) {
	if err := RefuseAgentShell(env(nil)); err != nil {
		t.Fatalf("err = %v, want nil for an empty environment", err)
	}
}
