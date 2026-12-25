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
