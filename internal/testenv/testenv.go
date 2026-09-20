// Package testenv gives a package's test suite one way to start from a
// known environment, instead of whatever ACS_* variables the process that
// runs "go test" happens to carry — for example, this repository's own
// ACS_LINK_PR while its own hand-over check is running.
package testenv

import (
	"os"
	"strings"
)

// ClearACS unsets every environment variable named ACS_*. A package's
// TestMain calls it once, before any test in the package runs; a test that
// needs one of these variables sets it itself with [testing.T.Setenv].
func ClearACS() {
	for _, kv := range os.Environ() {
		name, _, _ := strings.Cut(kv, "=")
		if strings.HasPrefix(name, "ACS_") {
			os.Unsetenv(name)
		}
	}
}
