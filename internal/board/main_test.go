package board

import (
	"os"
	"strings"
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
	isolateGit()
	PushStarter = func(*Project) error { return nil }
	os.Exit(testenv.RunWithStateHome(m.Run))
}

// sessionOf returns a session ID that is t's own. The tests of the package
// share one session index, so two tests with one ID find each other's board.
func sessionOf(t testing.TB) string {
	return "s-" + strings.ReplaceAll(t.Name(), "/", "-")
}

// isolateGit isolates git from the global and system configuration of the
// user, and from the configuration that the shell passes in the environment,
// for every test of the package.
func isolateGit() {
	for _, k := range []string{"GIT_CONFIG_COUNT", "GIT_CONFIG_PARAMETERS"} {
		os.Unsetenv(k)
	}
	for k, v := range map[string]string{
		"GIT_CONFIG_GLOBAL":   os.DevNull,
		"GIT_CONFIG_NOSYSTEM": "1",
		"GIT_AUTHOR_NAME":     "acs test",
		"GIT_COMMITTER_NAME":  "acs test",
		"GIT_AUTHOR_EMAIL":    "acs@test",
		"GIT_COMMITTER_EMAIL": "acs@test",
	} {
		os.Setenv(k, v)
	}
}
