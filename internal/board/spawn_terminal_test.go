package board

import (
	"context"
	"strings"
	"testing"
)

func TestTerminalBackendFindAlwaysReportsNoMatch(t *testing.T) {
	t.Parallel()
	b := NewTerminalBackend()
	if _, found, err := b.Find(context.Background(), Place{}); found || err != nil {
		t.Errorf("Find = _, %v, %v, want false, nil", found, err)
	}
}

func TestTerminalBackendCallerRefAlwaysReportsItCannotTell(t *testing.T) {
	t.Parallel()
	b := NewTerminalBackend()
	if _, ok := b.CallerRef(); ok {
		t.Error("CallerRef must report false: a Terminal.app window carries no reference to itself")
	}
}

func TestTerminalBackendConfirmAlwaysReportsNotConfirmed(t *testing.T) {
	t.Parallel()
	b := NewTerminalBackend()
	if ok, err := b.Confirm(context.Background(), "anything"); ok || err != nil {
		t.Errorf("Confirm = %v, %v, want false, nil", ok, err)
	}
}

func TestTerminalBackendStart(t *testing.T) {
	t.Parallel()
	var gotArgs []string
	b := TerminalBackend{run: func(_ context.Context, args ...string) (string, error) {
		gotArgs = args
		return "", nil
	}}
	started, err := b.Start(context.Background(), SpawnPlan{SessionName: "acs-test-T-1-developer", ScriptFile: "/board/prompts/x.sh"})
	if err != nil {
		t.Fatal(err)
	}
	if started.Ref != "terminal:acs-test-T-1-developer" {
		t.Errorf("ref = %q", started.Ref)
	}
	if len(gotArgs) != 2 || gotArgs[0] != "-e" {
		t.Fatalf("args = %#v", gotArgs)
	}
	want := `tell application "Terminal" to do script "sh " & quoted form of "/board/prompts/x.sh"`
	if gotArgs[1] != want {
		t.Errorf("script = %q, want %q", gotArgs[1], want)
	}
}

func TestAppleScriptQuoteEscapesQuotesAndBackslashes(t *testing.T) {
	t.Parallel()
	got := appleScriptQuote(`/a "weird" \path`)
	want := `"/a \"weird\" \\path"`
	if got != want {
		t.Errorf("appleScriptQuote = %q, want %q", got, want)
	}
	if !strings.HasPrefix(got, `"`) || !strings.HasSuffix(got, `"`) {
		t.Errorf("appleScriptQuote must wrap its result in double quotes: %q", got)
	}
}
