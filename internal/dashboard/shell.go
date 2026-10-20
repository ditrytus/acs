package dashboard

import (
	"fmt"

	"github.com/ditrytus/acs/internal/harness"
	"github.com/ditrytus/acs/internal/version"
)

// RefuseAgentShell returns an error if the environment that getenv reads
// belongs to an agent, not a human: the dashboard is the human's alone. It
// refuses when ACS_AGENT names an actor, or when a registered harness
// recognizes the shell as one of its own sessions, whichever it finds
// first. It is a convention, not a security boundary, the same as the
// engine's own actor detection.
//
// A development build that serves a fixture project ([board.Config.Fixture]
// is true) never refuses: a tester must be able to serve the dashboard
// from an agent's shell to test a change to it, and a fixture holds no
// live work.
func RefuseAgentShell(getenv func(string) string, fixture bool) error {
	if fixture && version.Build == version.Dev {
		return nil
	}
	if agent := getenv("ACS_AGENT"); agent != "" {
		return fmt.Errorf("acs dashboard is for the human; ACS_AGENT is set to %q; to test a dashboard change, run a development build (make build) on a project whose acs.yaml has fixture: true", agent)
	}
	if h, _, found := harness.Detect(getenv); found {
		return fmt.Errorf("acs dashboard is for the human; this shell belongs to a %s session; to test a dashboard change, run a development build (make build) on a project whose acs.yaml has fixture: true", h.Name())
	}
	return nil
}
