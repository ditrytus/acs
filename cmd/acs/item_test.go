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

func TestItemHelpPrintsWhatATypeHolds(t *testing.T) {
	stop := &profile.ItemType{Holds: []profile.Hold{
		{Leave: &profile.StatusSet{Current: true}},
		{Enter: &profile.StatusSet{Category: profile.CategoryActive}},
	}}
	help := func() string {
		var b strings.Builder
		writeItemHelp(&b, &profile.Profile{Items: map[string]*profile.ItemType{"stop": stop}}, "stop")
		return b.String()
	}
	for hold, want := range map[string][]string{
		"": {
			"\nacs item open ID stop\n", "  holds: leave current\n", "  holds: enter category active\n",
		},
		profile.ItemHoldOpener: {
			"\nacs item open ID stop [--hold]\n", "  holds with --hold: leave current\n",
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

func TestItemHelpAsksForAnOptionOfTheOpener(t *testing.T) {
	var b strings.Builder
	writeItemHelp(&b, &profile.Profile{Items: map[string]*profile.ItemType{"pick": {
		Args:     map[string]profile.ItemArg{"colors": {Kind: profile.ItemArgOptions, Required: true}},
		Open:     profile.ItemOpen{Restrict: profile.Actors{profile.ActorAny}},
		Response: profile.ItemResponseChoice,
		Outcomes: map[string]profile.ItemOutcome{"picked": {Restrict: profile.Actors{profile.ActorHuman}}},
	}}}, "pick")
	if want := "Close: acs item close ID ITEM OPTION [NOTE]"; !strings.Contains(b.String(), want) {
		t.Errorf("help = %q, want %q", b.String(), want)
	}
}
