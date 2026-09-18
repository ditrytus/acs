package board

import (
	"context"
	"errors"
	"strings"
	"testing"
)

// workspaceListFixture is a synthetic `cmux list-workspaces` listing, in the
// exact two-space-separated format cmux prints, with a low, a high and a
// two-digit ref, a selected row, and a title that repeats a word to make
// sure the parser does not stop at the first match.
const workspaceListFixture = "* workspace:1  Group 1  [selected]\n" +
	"  workspace:9  Build Build\n" +
	"  workspace:12  T-1 developer\n"

func TestParseWorkspaces(t *testing.T) {
	got := parseWorkspaces(workspaceListFixture)
	want := []cmuxWorkspace{
		{Ref: "workspace:1", Title: "Group 1", Selected: true},
		{Ref: "workspace:9", Title: "Build Build", Selected: false},
		{Ref: "workspace:12", Title: "T-1 developer", Selected: false},
	}
	if len(got) != len(want) {
		t.Fatalf("parseWorkspaces returned %d rows, want %d: %+v", len(got), len(want), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("row %d = %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestParseWorkspacesIgnoresLinesItDoesNotUnderstand(t *testing.T) {
	got := parseWorkspaces("\nnot a workspace line\n  workspace:2  OK\n")
	if len(got) != 1 || got[0].Ref != "workspace:2" {
		t.Errorf("got = %+v", got)
	}
}

func TestCmuxBackendFind(t *testing.T) {
	b := CmuxBackend{run: func(_ context.Context, args ...string) (string, error) {
		if len(args) != 1 || args[0] != "list-workspaces" {
			t.Fatalf("Find ran %v, want [list-workspaces]", args)
		}
		return workspaceListFixture, nil
	}}

	ref, found, err := b.Find(context.Background(), "T-1 developer")
	if err != nil || !found || ref != "workspace:12" {
		t.Errorf("Find = %q, %v, %v", ref, found, err)
	}

	_, found, err = b.Find(context.Background(), "no such title")
	if err != nil || found {
		t.Errorf("Find of an unknown title = _, %v, %v", found, err)
	}
}

func TestCmuxBackendFindPropagatesAnError(t *testing.T) {
	b := CmuxBackend{run: func(context.Context, ...string) (string, error) {
		return "", errors.New("cmux is not running")
	}}
	if _, _, err := b.Find(context.Background(), "x"); err == nil {
		t.Error("Find must return the error that run returned")
	}
}

func TestCmuxBackendStart(t *testing.T) {
	var gotArgs []string
	b := CmuxBackend{run: func(_ context.Context, args ...string) (string, error) {
		gotArgs = args
		return "OK workspace:37", nil
	}}
	plan := SpawnPlan{Title: "T-1 developer", Cwd: "/work/T-1", ScriptFile: "/board/prompts/x.sh"}

	ref, err := b.Start(context.Background(), plan)
	if err != nil {
		t.Fatal(err)
	}
	if ref != "workspace:37" {
		t.Errorf("ref = %q", ref)
	}
	want := []string{"new-workspace", "--name", "T-1 developer", "--cwd", "/work/T-1", "--focus", "false", "--command", "sh " + shQuote("/board/prompts/x.sh")}
	if strings.Join(gotArgs, "\x00") != strings.Join(want, "\x00") {
		t.Errorf("args = %#v, want %#v", gotArgs, want)
	}
}

func TestCmuxBackendStartRefusesUnexpectedOutput(t *testing.T) {
	b := CmuxBackend{run: func(context.Context, ...string) (string, error) { return "something odd", nil }}
	if _, err := b.Start(context.Background(), SpawnPlan{}); err == nil {
		t.Error("Start must refuse output that does not start with \"OK \"")
	}
}

func TestCmuxBackendConfirmSucceedsAfterARetry(t *testing.T) {
	attempts := 0
	b := CmuxBackend{run: func(context.Context, ...string) (string, error) {
		attempts++
		if attempts < 3 {
			return "", errors.New("internal_error: Failed to read terminal text")
		}
		return "screen text", nil
	}}
	ok, err := b.Confirm(context.Background(), "workspace:1")
	if err != nil || !ok {
		t.Errorf("Confirm = %v, %v", ok, err)
	}
	if attempts != 3 {
		t.Errorf("attempts = %d, want 3", attempts)
	}
}

func TestCmuxBackendConfirmGivesUpAfterItsAttemptBudget(t *testing.T) {
	attempts := 0
	failure := errors.New("internal_error: Failed to read terminal text")
	b := CmuxBackend{run: func(context.Context, ...string) (string, error) {
		attempts++
		return "", failure
	}}
	ok, err := b.Confirm(context.Background(), "workspace:1")
	if ok || !errors.Is(err, failure) {
		t.Errorf("Confirm = %v, %v", ok, err)
	}
	if attempts != cmuxConfirmAttempts {
		t.Errorf("attempts = %d, want %d", attempts, cmuxConfirmAttempts)
	}
}
