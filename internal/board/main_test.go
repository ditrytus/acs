package board

import (
	"os"
	"testing"

	"github.com/ditrytus/acs/internal/harness/claudecode"
	"github.com/ditrytus/acs/internal/testenv"
)

// TestMain clears every ACS_* variable but ACS_UPDATE_GOLDEN, and every
// variable that identifies a harness session, from the process environment
// before any test in this package runs. This package's tests start a real probe or
// check command in a "sh" subprocess. Without this clear, that subprocess
// inherits whatever ACS_* variables the process running "go test" carries
// (for example, this repository's own ACS_LINK_PR, while its own
// hand-over check runs). TestMain clears the session variables for the
// same reason, even though today's tests only ever reach [DetectActor]
// and [harness.Detect] through a fabricated getenv, not the real one. A
// test that needs one of these variables sets it itself with t.Setenv.
func TestMain(m *testing.M) {
	testenv.ClearACS()
	testenv.Clear(claudecode.SessionEnvVars)
	os.Exit(testenv.RunWithStateHome(m.Run))
}
