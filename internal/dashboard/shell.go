package dashboard

import (
	"fmt"

	"github.com/ditrytus/acs/internal/harness"
)

// RefuseAgentShell returns an error if the environment that getenv reads
// belongs to an agent, not a human: the dashboard is the human's alone. It
// refuses when ACS_AGENT names an actor, or when a registered harness
// recognizes the shell as one of its own sessions, whichever it finds
// first. It is a convention, not a security boundary, the same as the
// engine's own actor detection.
func RefuseAgentShell(getenv func(string) string) error {
	if agent := getenv("ACS_AGENT"); agent != "" {
		return fmt.Errorf("acs dashboard is for the human; ACS_AGENT is set to %q", agent)
	}
	if h, _, found := harness.Detect(getenv); found {
		return fmt.Errorf("acs dashboard is for the human; this shell belongs to a %s session", h.Name())
	}
	return nil
}
