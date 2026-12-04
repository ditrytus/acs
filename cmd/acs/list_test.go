package main

import (
	"testing"

	"github.com/ditrytus/acs/internal/board"
)

// descriptionsOf runs the command args, which must succeed, and returns how
// many summaries of events it made.
func descriptionsOf(t *testing.T, root string, args ...string) int64 {
	t.Helper()
	var code int
	before := board.Descriptions()
	stderr, _ := captureStderr(t, func() error {
		captureStdout(t, func() error {
			code = runCommand(root, args)
			return nil
		})
		return nil
	})
	if code != 0 {
		t.Fatalf("acs %v: exit code = %d: %s", args, code, stderr)
	}
	return board.Descriptions() - before
}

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
		if got := descriptionsOf(t, root, args...); got != 0 {
			t.Errorf("acs %v described %d events, want 0", args, got)
		}
	}
	if got := descriptionsOf(t, root, "list", "-o", "json", "--full"); got == 0 {
		t.Error("acs list --full described no event, want the history of each task")
	}
}
