package testenv

import (
	"os"
	"testing"
)

func TestClearACSKeepsTheGoldenSwitch(t *testing.T) {
	t.Setenv("ACS_UPDATE_GOLDEN", "1")
	t.Setenv("ACS_TASK", "x")

	ClearACS()

	if got := os.Getenv("ACS_UPDATE_GOLDEN"); got != "1" {
		t.Errorf("ACS_UPDATE_GOLDEN = %q, want %q", got, "1")
	}
	if got, ok := os.LookupEnv("ACS_TASK"); ok {
		t.Errorf("ACS_TASK = %q, want it unset", got)
	}
}
