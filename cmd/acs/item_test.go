package main

import (
	"strings"
	"testing"

	"github.com/ditrytus/acs/internal/profile"
)

func TestAnArgumentOfAnItemIsGuardedAsItsText(t *testing.T) {
	err := runItemOpen(t.TempDir(), []string{"T-1", "assumption", "--arg", "text=-"})
	if err == nil || !strings.Contains(err.Error(), "--arg text") {
		t.Errorf("err = %v, want a refusal of the argument", err)
	}
}

func TestItemHelpPrintsTheSentenceOfARole(t *testing.T) {
	var b strings.Builder
	writeRoles(&b, "  ", map[string]string{"developer": "Say why."})
	if got := b.String(); got != "  for developer: Say why.\n" {
		t.Errorf("writeRoles = %q", got)
	}
}

func TestItemHelpPrintsWhatATypeHolds(t *testing.T) {
	stop := &profile.ItemType{Holds: []profile.Hold{
		{Leave: &profile.StatusSet{Current: true}},
		{Enter: &profile.StatusSet{Category: profile.CategoryActive}},
	}}
	help := func() string {
		var b strings.Builder
		writeItemHelp(&b, "stop", stop)
		return b.String()
	}
	for hold, want := range map[string][]string{
		"": {
			"acs item open ID stop [--arg NAME=VALUE] [TEXT]", "  holds: leave current\n", "  holds: enter category active\n",
		},
		profile.ItemHoldOpener: {
			"acs item open ID stop [--arg NAME=VALUE] [--hold] [TEXT]", "  holds with --hold: leave current\n",
		},
	} {
		stop.Open.Hold = hold
		for _, line := range want {
			if got := help(); !strings.Contains(got, line) {
				t.Errorf("hold %q: help =\n%s\nwant %q", hold, got, line)
			}
		}
	}
}
