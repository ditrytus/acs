package dashboard

import (
	"testing"

	"github.com/ditrytus/acs/internal/board"
)

// TestProjectViewCarriesBothVersions proves that `GET /api/project` names
// the running binary's own version and, separately, the version this
// project adopted, and that the latter moves once [board.Project.Adopt]
// records a different one.
func TestProjectViewCarriesBothVersions(t *testing.T) {
	s, _ := newFixtureServer(t)

	state := func() *board.State {
		st, err := s.hub.project().State()
		if err != nil {
			t.Fatal(err)
		}
		return st
	}

	v, err := s.projectView(state())
	if err != nil {
		t.Fatal(err)
	}
	if v.Version == "" {
		t.Error("projectView.Version is empty, want the running binary's own version")
	}
	if v.AdoptedVersion != v.Version {
		t.Errorf("AdoptedVersion = %q, want %q: a fresh project adopts the version that created it", v.AdoptedVersion, v.Version)
	}

	if _, err := s.hub.project().Adopt(board.Actor{Name: "human"}, "v9.9.9"); err != nil {
		t.Fatal(err)
	}
	v, err = s.projectView(state())
	if err != nil {
		t.Fatal(err)
	}
	if v.AdoptedVersion != "v9.9.9" {
		t.Errorf("AdoptedVersion after Adopt = %q, want %q", v.AdoptedVersion, "v9.9.9")
	}
	if v.Version == "v9.9.9" {
		t.Error("Version changed along with AdoptedVersion; they must be independent")
	}
}
