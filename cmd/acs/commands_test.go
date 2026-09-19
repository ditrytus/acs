package main

import (
	"slices"
	"testing"

	"github.com/ditrytus/acs/internal/board"
)

func TestParseSeqs(t *testing.T) {
	got, err := parseSeqs([]string{"3", "12"})
	if err != nil || !slices.Equal(got, []int{3, 12}) {
		t.Fatalf("parseSeqs = %v, %v", got, err)
	}
	if _, err := parseSeqs([]string{"x"}); err == nil {
		t.Error("a non-number must be an error")
	}
}

func TestAssumptionState(t *testing.T) {
	if got := assumptionState(nil); got != "open" {
		t.Errorf("assumptionState(nil) = %q, want open", got)
	}
	if got := assumptionState(&board.Assumption{}); got != "open" {
		t.Errorf("assumptionState(unacked) = %q, want open", got)
	}
	if got := assumptionState(&board.Assumption{Acked: true}); got != "acked" {
		t.Errorf("assumptionState(acked) = %q, want acked", got)
	}
}
