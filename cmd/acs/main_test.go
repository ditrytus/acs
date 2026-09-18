package main

import (
	"slices"
	"testing"
)

func TestParse(t *testing.T) {
	fs := newFlags("t")
	title := fs.String("title", "", "")
	pos, err := parse(fs, []string{"ID", "--title", "x", "--", "Remove", "the", "--body", "flag"})
	if err != nil {
		t.Fatal(err)
	}
	if *title != "x" || !slices.Equal(pos, []string{"ID", "Remove", "the", "--body", "flag"}) {
		t.Errorf("title %q, pos %q", *title, pos)
	}
}

func TestParseNoneRefusesArguments(t *testing.T) {
	fs := newFlags("t")
	fs.Bool("push", true, "")
	if err := parseNone(fs, []string{"--push", "false"}); err == nil {
		t.Error("an unexpected argument must be an error")
	}
}
