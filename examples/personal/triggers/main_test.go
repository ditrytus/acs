// Package triggers tests the example trigger probes in this directory.
package triggers

import (
	"os"
	"testing"

	"github.com/ditrytus/acs/internal/testenv"
)

// TestMain clears every ACS_* variable but ACS_UPDATE_GOLDEN from the
// process environment: the probes read ACS_LINK_PR straight from it.
func TestMain(m *testing.M) {
	testenv.ClearACS()
	os.Exit(m.Run())
}
