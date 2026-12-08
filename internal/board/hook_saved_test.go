package board

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/ditrytus/acs/internal/eventlog"
	"github.com/ditrytus/acs/internal/harness"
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
	cases := []struct {
		name string
		// extra is the number of events after the saved state.
		extra int
		// damage changes the project so that the saved state does not fit.
		damage func(t *testing.T, p *Project)
		// kept is true when the hook leaves the file as it was.
		kept bool
	}{
		{name: "a bad checksum", extra: 3, damage: func(t *testing.T, p *Project) {
			path := p.savedStatePath(SavedStateFile)
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			data[len(data)/2] ^= 0xff
			if err := os.WriteFile(path, data, 0o644); err != nil {
				t.Fatal(err)
			}
		}},
		{name: "another version", extra: 3, damage: func(t *testing.T, p *Project) {
			editSaved(t, p, func(_ *State, h *SavedHeader) { h.Version = "another-version" })
		}},
		{name: "a byte past the end", extra: 3, damage: func(t *testing.T, p *Project) {
			editSaved(t, p, func(_ *State, h *SavedHeader) { h.Cover.Offset += 1 << 20 })
		}},
		{name: "a changed covered line", extra: 3, damage: func(t *testing.T, p *Project) {
			editSaved(t, p, func(_ *State, h *SavedHeader) { h.Cover.LastSum[0]++ })
		}},
		{name: "a tail that does not continue", extra: 3, damage: func(t *testing.T, p *Project) {
			editSaved(t, p, func(_ *State, h *SavedHeader) { h.Cover.Count-- })
		}},
		{name: "a count that is not the sequence of the covered line, with no tail", damage: func(t *testing.T, p *Project) {
			editSaved(t, p, func(_ *State, h *SavedHeader) { h.Cover.Count-- })
		}},
		{name: "a state that the profile does not accept", extra: 1, damage: func(t *testing.T, p *Project) {
			editSaved(t, p, func(s *State, _ *SavedHeader) { s.Tasks[s.Order[0]].Status = "a status that the profile does not have" })
		}},
		{name: "a file that is not a saved state", extra: 3, damage: func(t *testing.T, p *Project) {
			if err := os.WriteFile(p.savedStatePath(SavedStateFile), []byte("not a saved state"), 0o644); err != nil {
				t.Fatal(err)
			}
		}},
		{name: "a switch-off file", extra: 3, kept: true, damage: func(t *testing.T, p *Project) {
			data, err := os.ReadFile(p.savedStatePath(SavedStateFile))
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(p.savedStatePath(SavedStateBadFile), data, 0o644); err != nil {
				t.Fatal(err)
			}
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			p, id := hookProject(t, c.extra)
			c.damage(t, p)
			before := logCount(t, p)

			got := startTurn(t, p, id)

			if got.decodes != 1 || got.events != int64(before) {
				t.Errorf("the hook decoded the log %d times and read %d events, want 1 and %d", got.decodes, got.events, before)
			}
			if n := logCount(t, p); n != before+1 {
				t.Fatalf("the log holds %d events, want %d", n, before+1)
			}
			if e := lastEvent(t, p); e[:10] != fmt.Sprintf("%010d", before+1) || !strings.Contains(e, "session.turn-started") || !strings.Contains(e, id) || !strings.Contains(e, "developer") {
				t.Errorf("the hook wrote %s", e)
			}
			if c.kept {
				return
			}
			if again := startTurn(t, p, id); again.decodes != 0 || again.events != 0 {
				t.Errorf("the next hook decoded the log %d times and read %d events, want 0 and 0: the hook did not write a new saved state", again.decodes, again.events)
			}
		})
	}
}
