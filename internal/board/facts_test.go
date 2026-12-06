package board

import (
	"testing"
	"time"
)

// The reader must name the same facts as the views, or a client that merges
// what changed drifts from the whole list.
func checkFacts(t *testing.T, p *Project, r *FactsReader, step string) {
	t.Helper()
	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	got := mustFactsRead(t, r, p, s)
	for _, id := range s.Order {
		if want := mustTaskView(t, p, s, s.Tasks[id], nil).OutsideFacts(); got[id] != want {
			t.Errorf("%s: %s\ngot  %s\nwant %s", step, id, got[id], want)
		}
	}
}

func TestFactsReaderAgreesWithTheViews(t *testing.T) {
	t.Parallel()
	p := personal(t)
	now := staleClock(p)
	base, id := staleTask(t, p, "in-progress"), staleTask(t, p, "in-progress")
	other := staleTask(t, p, "in-progress")
	r := &FactsReader{}
	checkFacts(t, p, r, "start")

	human := Actor{Name: "human"}
	if _, err := p.EditTask(human, Edit{ID: id, AddBlockedBy: []string{base}, AddAfter: []string{other}}); err != nil {
		t.Fatal(err)
	}
	checkFacts(t, p, r, "blocker and after")
	if _, err := p.EditTask(human, Edit{ID: other, SetStackedOn: true, StackedOn: base}); err != nil {
		t.Fatal(err)
	}
	checkFacts(t, p, r, "stacked")

	spawn := func(task, ref, hash string) {
		injectEvent(t, p, "coordinator", TypeSessionSpawned, task, SessionSpawned{
			Agent: "developer", Name: "n", Backend: "cmux", Ref: ref, PromptHash: hash,
		})
	}
	composed, err := p.ComposePrompt("developer", "in-progress", nil)
	if err != nil {
		t.Fatal(err)
	}
	spawn(id, "surface:1", PromptHash(composed.Text))
	spawn(base, "surface:2", "an older prompt")
	checkFacts(t, p, r, "spawned with a prompt")
	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	for task, want := range map[string]string{id: PromptCurrent, base: PromptStale} {
		if v := mustSessionViews(t, p, s.Tasks[task])[0]; v.Prompt != want || !p.CanFocus(v.Backend) {
			t.Fatalf("%s: prompt %q, can focus %v; want %q and true", task, v.Prompt, p.CanFocus(v.Backend), want)
		}
	}

	injectEvent(t, p, "developer", TypeSessionStarted, id, SessionStarted{SessionID: sessionOf(t)})
	injectEvent(t, p, "developer", TypeSessionStopped, id, SessionStopped{SessionID: sessionOf(t)})
	checkFacts(t, p, r, "stopped session")
	*now = now.Add(time.Minute)
	if err := p.RecordToolUse(Actor{Name: "developer", Session: sessionOf(t)}, id, "Read", "", ""); err != nil {
		t.Fatal(err)
	}
	checkFacts(t, p, r, "tool use")
	*now = now.Add(24 * time.Hour)
	checkFacts(t, p, r, "stale")
	if _, err := p.EditTask(human, Edit{ID: id, RemoveBlockedBy: []string{base}}); err != nil {
		t.Fatal(err)
	}
	checkFacts(t, p, r, "blocker removed")
}
