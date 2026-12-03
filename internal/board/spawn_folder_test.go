package board

import (
	"context"
	"errors"
	"runtime"
	"slices"
	"testing"
)

func TestCmuxBackendOpenTerminalMakesAWorkspaceAtTheFolderWithNoCommand(t *testing.T) {
	t.Parallel()
	var calls [][]string
	var raised []string
	b := CmuxBackend{
		run: func(_ context.Context, args ...string) (string, error) {
			calls = append(calls, args)
			return "OK workspace:7", nil
		},
		activate: func(_ context.Context, id string) (string, error) { raised = append(raised, id); return "", nil },
		getenv:   func(string) string { return "" },
	}
	if err := b.OpenTerminal(context.Background(), "T-1 folder", "/work/T-1"); err != nil {
		t.Fatal(err)
	}
	want := []string{"new-workspace", "--name", "T-1 folder", "--cwd", "/work/T-1", "--focus", "true"}
	if len(calls) != 1 || !slices.Equal(calls[0], want) {
		t.Errorf("cmux calls = %q, want one: %q", calls, want)
	}
	wantRaised := []string(nil)
	if runtime.GOOS == "darwin" {
		wantRaised = []string{cmuxDefaultBundleID}
	}
	if !slices.Equal(raised, wantRaised) {
		t.Errorf("applications brought to the front = %q, want %q", raised, wantRaised)
	}
}

func TestCmuxBackendOpenTerminalReportsAFailure(t *testing.T) {
	t.Parallel()
	b := CmuxBackend{run: func(context.Context, ...string) (string, error) { return "", errors.New("boom") }}
	if err := b.OpenTerminal(context.Background(), "T-1 folder", "/work/T-1"); err == nil {
		t.Error("OpenTerminal hid the failure of cmux")
	}
}

func TestProjectOpenTerminalNeedsABackendThatCan(t *testing.T) {
	t.Parallel()
	p := &Project{spawnBackend: NewNoneBackend()}
	if err := p.OpenTerminal(context.Background(), "T-1 folder", "/work/T-1"); !errors.Is(err, ErrNoTerminal) {
		t.Errorf("OpenTerminal on the none backend = %v, want ErrNoTerminal", err)
	}
	if p.CanOpenTerminal() {
		t.Error("CanOpenTerminal is true for the none backend")
	}
	if err := (&Project{spawnBackend: guardBackend{}}).OpenTerminal(context.Background(), "x", "/x"); !errors.Is(err, ErrNoTerminal) {
		t.Errorf("OpenTerminal on a backend with no terminal = %v, want ErrNoTerminal", err)
	}
	p.spawnBackend = CmuxBackend{}
	if !p.CanOpenTerminal() {
		t.Error("CanOpenTerminal is false for the cmux backend")
	}
}
