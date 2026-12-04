package main

import (
	"testing"

	"github.com/ditrytus/acs/internal/board"
	"github.com/ditrytus/acs/internal/harness"
)

func TestBackgroundText(t *testing.T) {
	scheduled := []harness.BackgroundWork{{Kind: harness.WorkScheduled, Text: "look again", Schedule: "*/5 * * * *"}}
	for _, tt := range []struct {
		in   board.SessionBackground
		want string
	}{
		{board.SessionBackground{}, "not known"},
		{board.SessionBackground{Known: true}, "none"},
		{board.SessionBackground{Known: true, BeforeTurn: true}, "none (from before this turn)"},
		{board.SessionBackground{Known: true, Work: scheduled}, `scheduled "look again" (*/5 * * * *)`},
	} {
		if got := backgroundText(tt.in); got != tt.want {
			t.Errorf("backgroundText(%+v) = %q, want %q", tt.in, got, tt.want)
		}
	}
}
