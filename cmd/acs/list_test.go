package main

import (
	"testing"

	"github.com/ditrytus/acs/internal/board"
)

func TestListDescribesNoEventOfAHistory(t *testing.T) {
	root := logReadsProject(t)
	asHuman(t)

	for _, args := range [][]string{
		{"list"},
		{"list", "-o", "json"},
		{"list", "-o", "yaml"},
		{"list", "-o", "csv"},
		{"list", "-o", "mermaid"},
		{"list", "--stale"},
		{"list", "--where", "status=in-progress"},
	} {
		if got := countOf(t, root, board.Descriptions, args...); got != 0 {
			t.Errorf("acs %v described %d events, want 0", args, got)
		}
	}
	if got := countOf(t, root, board.Descriptions, "list", "-o", "json", "--full"); got == 0 {
		t.Error("acs list --full described no event, want the history of each task")
	}
}
