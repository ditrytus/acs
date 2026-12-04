package board

import (
	"errors"
	"os"
	"slices"
	"testing"

	"github.com/ditrytus/acs/internal/version"
)

func TestPruneOfStaleRecordsFollowsTheLiveBoardGuard(t *testing.T) {
	// Not parallel: it sets an environment variable of the process; it changes version.Version or version.Build.
	tests := []struct {
		name    string
		build   string
		fixture bool
		allow   string
		kept    bool
	}{
		{name: "release build", build: version.Release},
		{name: "fixture board", build: version.Dev, fixture: true},
		{name: "live board allowed", build: version.Dev, allow: "1"},
		{name: "development build on a live board", build: version.Dev, kept: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := personal(t)
			injectEvent(t, p, "developer", TypeSessionStarted, "", SessionStarted{SessionID: sessionOf(t) + "-ended"})
			injectEvent(t, p, "developer", TypeSessionEnded, "", SessionEnded{SessionID: sessionOf(t) + "-ended"})
			if err := p.writeSessionRecord(Actor{Name: "developer", Session: sessionOf(t) + "-ended"}, ""); err != nil {
				t.Fatal(err)
			}
			writeRawWaitRecord(t, p, "s-gone", WaitRecord{Agent: "coordinator", Session: "s-gone"})
			s, err := p.State()
			if err != nil {
				t.Fatal(err)
			}
			withBuild(t, tt.build)
			t.Setenv(allowLiveBoardEnv, tt.allow)
			p.Config.Fixture = tt.fixture

			if got := p.KeepsStaleRecords(); got != tt.kept {
				t.Errorf("KeepsStaleRecords() = %v, want %v", got, tt.kept)
			}
			sessions, err := p.PruneSessionRecords(s)
			if err != nil {
				t.Fatal(err)
			}
			waits, err := p.PruneWaitRecords()
			if err != nil {
				t.Fatal(err)
			}

			if want := []string{sessionOf(t) + "-ended.json"}; !slices.Equal(sessions, want) {
				t.Errorf("stale session records = %v, want %v", sessions, want)
			}
			if want := []string{"s-gone.json"}; !slices.Equal(waits, want) {
				t.Errorf("stale wait records = %v, want %v", waits, want)
			}
			for _, path := range []string{sessionRecordPath(p.Root, sessionOf(t)+"-ended"), p.waitRecordPath("s-gone")} {
				_, err := os.Stat(path)
				if gone := errors.Is(err, os.ErrNotExist); gone == tt.kept {
					t.Errorf("%s: gone = %v, want %v", path, gone, !tt.kept)
				}
			}
		})
	}
}
