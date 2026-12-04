package board

import (
	"fmt"
	"os"

	"github.com/ditrytus/acs/internal/eventlog"
	"github.com/ditrytus/acs/internal/version"
)

// waitTraceEnv is the environment variable that names a file to which a
// development build on a fixture project appends one line after each turn of
// [Project.Wait]: [eventlog.Decodes] at that time. A scenario uses it to see
// from outside whether a turn read the whole log.
const waitTraceEnv = "ACS_FIXTURE_WAIT_TRACE"

func (p *Project) traceWaitTurn() {
	path := os.Getenv(waitTraceEnv)
	if path == "" || version.Build == version.Release || !p.Config.Fixture {
		return
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	_, _ = fmt.Fprintln(f, eventlog.Decodes())
}
