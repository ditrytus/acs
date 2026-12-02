// Package testenv gives a package's test suite one way to start from a
// known environment, instead of whatever ACS_* variables the process that
// runs "go test" happens to carry — for example, this repository's own
// ACS_LINK_PR while its own hand-over check is running.
package testenv

import (
	"os"
	"strings"
)

// ClearACS unsets every environment variable named ACS_*, but not
// ACS_UPDATE_GOLDEN. That variable controls the test run itself: the person
// who runs "go test" sets it to write the golden files again. A package's
// TestMain calls ClearACS once, before any test in the package runs; a test
// that needs one of the other variables sets it itself with
// [testing.T.Setenv].
func ClearACS() {
	for _, kv := range os.Environ() {
		name, _, _ := strings.Cut(kv, "=")
		if strings.HasPrefix(name, "ACS_") && name != "ACS_UPDATE_GOLDEN" {
			_ = os.Unsetenv(name)
		}
	}
}

// Clear unsets every environment variable named in names. testenv names
// none of these itself; a package's TestMain passes in the names a
// registered harness exports for this purpose. A test then starts as if
// no harness found its own session in the environment, not with whatever
// this process inherited — this repository's own tasks run inside real
// sessions, which already carry these variables. A test that needs a
// harness session sets the variables itself with [testing.T.Setenv].
func Clear(names []string) {
	for _, name := range names {
		_ = os.Unsetenv(name)
	}
}

// RunWithStateHome calls run with XDG_STATE_HOME set to a new directory, and
// removes the directory after it. A package's TestMain calls it, so that no
// test writes into the state directory of the person who runs it.
func RunWithStateHome(run func() int) int {
	dir, err := os.MkdirTemp("", "acs-state-")
	if err != nil {
		panic(err)
	}
	defer func() { _ = os.RemoveAll(dir) }()
	if err := os.Setenv("XDG_STATE_HOME", dir); err != nil {
		panic(err)
	}
	return run()
}
