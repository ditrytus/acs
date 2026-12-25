package main

import (
	"strings"
	"testing"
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
