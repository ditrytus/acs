package main

import (
	"slices"
	"testing"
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

func TestStateWord(t *testing.T) {
	for state, want := range map[string]string{"open": "open", "acknowledged": "acked", "rejected": "rejected"} {
		if got := stateWord(state); got != want {
			t.Errorf("stateWord(%q) = %q, want %q", state, got, want)
		}
	}
}
