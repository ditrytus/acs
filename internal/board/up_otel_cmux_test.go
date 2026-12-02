package board

import (
	"context"
	"slices"
	"testing"

	"github.com/ditrytus/acs/internal/harness"
)

func TestUpOtelIsATabOfTheProjectWorkspaceInCmux(t *testing.T) {
	t.Parallel()
	f := newCmuxFake(t)
	p := upProject(t)
	p.processTableFunc = func() ([]harness.Process, error) { return nil, nil }
	o := UpOtel{Command: "/bin/acs", Configured: true}
	workspace := p.projectPlace(OtelAgent).Workspace

	if line := p.upOtel(context.Background(), &f.CmuxBackend, o, false); line.Failed || line.Outcome != UpStarted {
		t.Fatalf("line = %+v, want otel started", line)
	}
	if got := f.tabs(t, workspace); !slices.Equal(got, []string{OtelAgent}) {
		t.Fatalf("tabs of %q = %v, want [otel]", workspace, got)
	}

	if line := p.upOtel(context.Background(), &f.CmuxBackend, o, false); line.Failed || line.Outcome != UpStarted {
		t.Fatalf("second line = %+v, want otel started again: no process runs", line)
	}
	if got := f.tabs(t, workspace); !slices.Equal(got, []string{OtelAgent}) {
		t.Errorf("tabs of %q = %v, want the old otel tab closed and one new one", workspace, got)
	}
}
