package checks

import (
	"os"
	"testing"

	"github.com/ditrytus/acs/internal/testenv"
)

// TestMain clears every ACS_* variable but ACS_UPDATE_GOLDEN from the
// process environment before any test in this package runs:
// pr-merged-or-none.sh reads ACS_LINK_PR
// straight from its environment, which otherwise inherits whatever value
// the process running "go test" happens to carry. A test that needs the
// variable sets it itself, through runPRMergedOrNone's link parameter.
func TestMain(m *testing.M) {
	testenv.ClearACS()
	os.Exit(m.Run())
}
