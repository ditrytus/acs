package board

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ditrytus/acs/internal/eventlog"
	"github.com/ditrytus/acs/internal/harness"
	"github.com/ditrytus/acs/internal/version"
)

// The tests of a hook that answers from the saved state count the reads of the
// whole process, so none of them runs in parallel.

// hookProject returns a project with a task, a saved state that covers the
// task and one note, and extra notes after it. It returns the task ID.
func hookProject(t *testing.T, extra int) (*Project, string) {
	t.Helper()
	p, id := taskInSavedState(t)
	for i := range extra {
		note(t, p, id, fmt.Sprintf("a later note %d", i))
	}
	return p, id
}

type hookReads struct {
	events, decodes, asks int64
}

// startTurn runs the turn-start hook of the developer's session on task, as
// the harness does, and returns what the process read to answer it.
func startTurn(t *testing.T, p *Project, task string) hookReads {
	t.Helper()
	events, decodes, asks := eventlog.EventsDecoded(), eventlog.Decodes(), EventAsks()
	stdin := fmt.Sprintf(`{"session_id":%q,"prompt":"go","prompt_id":"turn-1"}`, sessionOf(t))
	if _, err := Hook(hookEnv(fullHookEnv(t, p, task, "developer")), harness.HookTurnStart, []byte(stdin)); err != nil {
		t.Fatal(err)
	}
	return hookReads{eventlog.EventsDecoded() - events, eventlog.Decodes() - decodes, EventAsks() - asks}
}

// lastEvent returns the last event of the log of p without the fields that
// differ from one write to the next.
func lastEvent(t *testing.T, p *Project) string {
	t.Helper()
	events := mustRead(t, p)
	e := events[len(events)-1]
	data, err := json.Marshal(e.Data)
	if err != nil {
		t.Fatal(err)
	}
	return fmt.Sprintf("%s %s %s %s %s", e.Sequence, e.Type, e.Subject, e.Actor, data)
}

func TestAHookWithASavedStateReadsOnlyTheEventsAfterIt(t *testing.T) {
	p, id := hookProject(t, 3)
	covered := savedHeaderOf(t, p).Cover.Count
	before := logCount(t, p)

	got := startTurn(t, p, id)

	if got.decodes != 0 || got.events != int64(before-covered) {
		t.Errorf("the hook decoded the log %d times and read %d events, want 0 and %d", got.decodes, got.events, before-covered)
	}
	if got.asks != 0 {
		t.Errorf("the hook asked for raw events %d times, want 0", got.asks)
	}
	if n := logCount(t, p); n != before+1 {
		t.Fatalf("the log holds %d events, want %d", n, before+1)
	}
}

func TestAHookWritesTheSameEventWithTheSavedStatePresentAbsentAndBehind(t *testing.T) {
	var wrote []string
	for _, mode := range []string{"present", "absent", "behind"} {
		p, id := hookProject(t, 0)
		switch mode {
		case "present":
			if err := os.Remove(p.savedStatePath(SavedStateFile)); err != nil {
				t.Fatal(err)
			}
			note(t, p, id, "a later note")
		case "absent":
			note(t, p, id, "a later note")
			if err := os.Remove(p.savedStatePath(SavedStateFile)); err != nil {
				t.Fatal(err)
			}
		case "behind":
			note(t, p, id, "a later note")
		}
		startTurn(t, p, id)
		wrote = append(wrote, lastEvent(t, p))
	}
	if wrote[0] != wrote[1] || wrote[1] != wrote[2] {
		t.Errorf("the hook wrote different events:\n present: %s\n absent:  %s\n behind:  %s", wrote[0], wrote[1], wrote[2])
	}
}

func TestAHookReadsTheWholeLogWhenTheSavedStateDoesNotFit(t *testing.T) {
	cases := map[string]func(t *testing.T, p *Project){
		"a bad checksum": func(t *testing.T, p *Project) {
			path := p.savedStatePath(SavedStateFile)
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			data[len(data)/2] ^= 0xff
			if err := os.WriteFile(path, data, 0o644); err != nil {
				t.Fatal(err)
			}
		},
		"another version": func(t *testing.T, p *Project) {
			rewriteSaved(t, p, "another-version", func(h *SavedHeader) {})
		},
		"a byte past the end": func(t *testing.T, p *Project) {
			rewriteSaved(t, p, version.Version, func(h *SavedHeader) { h.Cover.Offset += 1 << 20 })
		},
		"a changed covered line": func(t *testing.T, p *Project) {
			rewriteSaved(t, p, version.Version, func(h *SavedHeader) { h.Cover.LastSum[0]++ })
		},
		"a tail that does not continue": func(t *testing.T, p *Project) {
			rewriteSaved(t, p, version.Version, func(h *SavedHeader) { h.Cover.Count-- })
		},
		"a switch-off file": func(t *testing.T, p *Project) {
			data, err := os.ReadFile(p.savedStatePath(SavedStateFile))
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(p.savedStatePath(SavedStateBadFile), data, 0o644); err != nil {
				t.Fatal(err)
			}
		},
		"a file that is not a saved state": func(t *testing.T, p *Project) {
			if err := os.WriteFile(p.savedStatePath(SavedStateFile), []byte("not a saved state"), 0o644); err != nil {
				t.Fatal(err)
			}
		},
	}
	for name, damage := range cases {
		t.Run(name, func(t *testing.T) {
			p, id := hookProject(t, 3)
			damage(t, p)
			before := logCount(t, p)

			got := startTurn(t, p, id)

			if got.decodes == 0 || got.events < int64(before) {
				t.Errorf("the hook decoded the log %d times and read %d events, want a read of all %d", got.decodes, got.events, before)
			}
			if n := logCount(t, p); n != before+1 {
				t.Fatalf("the log holds %d events, want %d", n, before+1)
			}
			if e := lastEvent(t, p); e[:10] != fmt.Sprintf("%010d", before+1) || !strings.Contains(e, "session.turn-started") || !strings.Contains(e, id) || !strings.Contains(e, "developer") {
				t.Errorf("the hook wrote %s", e)
			}
		})
	}
}

// rewriteSaved replaces the saved state of p with the same state under a
// header that change edited, written for the acs version v.
func rewriteSaved(t *testing.T, p *Project, v string, change func(h *SavedHeader)) {
	t.Helper()
	path := filepath.Join(p.Root, SavedStateFile)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	s, h, err := DecodeState(data, version.Version)
	if err != nil {
		t.Fatal(err)
	}
	h.Version = v
	change(&h)
	out, err := EncodeState(s, h)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, out, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestAHookReadsTheWholeLogWhenTheSavedStateDoesNotAgreeWithTheProfile(t *testing.T) {
	p, id := hookProject(t, 1)
	path := p.savedStatePath(SavedStateFile)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	s, h, err := DecodeState(data, version.Version)
	if err != nil {
		t.Fatal(err)
	}
	s.Tasks[id].Status = "a status that the profile does not have"
	if data, err = EncodeState(s, h); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	before := logCount(t, p)

	got := startTurn(t, p, id)

	if got.decodes != 1 || logCount(t, p) != before+1 {
		t.Errorf("the hook decoded the whole log %d times and the log holds %d events, want 1 and %d", got.decodes, logCount(t, p), before+1)
	}
}
