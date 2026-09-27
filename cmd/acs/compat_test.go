package main

import (
	"path/filepath"
	"testing"
)

// TestCompatibilityFrozenProfilesStillCheck proves the compatibility rule
// D37 states: a newer binary reads an older profile. testdata/compat/ is a
// frozen copy, taken once, of the library profile (examples/personal) and
// a project profile that extends it (examples/child.yaml, "the documented
// example of a child profile") — never updated when examples/ changes, so
// a later schema change cannot silently keep this test passing by moving
// the goalposts with it. Both must still pass `acs check` however far the
// engine moves past the day this copy was taken.
func TestCompatibilityFrozenProfilesStillCheck(t *testing.T) {
	compat := filepath.Join("testdata", "compat")

	t.Run("library profile", func(t *testing.T) {
		if _, err := captureStdout(t, func() error {
			return checkProfileFile(filepath.Join(compat, "personal", "profile.yaml"))
		}); err != nil {
			t.Errorf("acs check of the frozen library profile: %v", err)
		}
	})

	t.Run("a project profile that extends it", func(t *testing.T) {
		if _, err := captureStdout(t, func() error {
			return checkProfileFile(filepath.Join(compat, "child.yaml"))
		}); err != nil {
			t.Errorf("acs check of the frozen project profile: %v", err)
		}
	})
}
