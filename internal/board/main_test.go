package board

import (
	"os"
	"testing"

	"github.com/ditrytus/acs/internal/testenv"
)

// TestMain clears every ACS_* variable from the process environment before
// any test in this package runs: this package's tests start a real probe
// or check command in a "sh" subprocess, which otherwise inherits whatever
// ACS_* variables the process running "go test" happens to carry (for
// example, this repository's own ACS_LINK_PR, while its own hand-over
// check is running). A test that needs one of these variables sets it
// itself with t.Setenv.
func TestMain(m *testing.M) {
	testenv.ClearACS()
	os.Exit(m.Run())
}
