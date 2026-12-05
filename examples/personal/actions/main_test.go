// Package actions holds the tests of the example profile's action scripts.
package actions

import (
	"os"
	"testing"

	"github.com/ditrytus/acs/internal/testenv"
)

func TestMain(m *testing.M) {
	testenv.ClearACS()
	os.Exit(m.Run())
}
