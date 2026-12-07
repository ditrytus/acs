package board

import (
	"reflect"
	"testing"
	"time"

	"github.com/ditrytus/acs/internal/eventlog"
)

// noteFromEvents is what [lastVisibleNote] must give, read from raw events.
func noteFromEvents(events []eventlog.Event) string {
	for i := len(events) - 1; i >= 0; i-- {
		if text, ok := noteText(events[i]); ok {
			return text
		}
	}
	return ""
}

// askFromEvents is what [lastAsk] must give, read from raw events.
func askFromEvents(events []eventlog.Event) (int, string, string, string) {
	for i := len(events) - 1; i >= 0; i-- {
		if events[i].ShortType() != TypeTaskAsked {
			continue
		}
		var d TaskAsked
		if err := events[i].DecodeData(&d); err != nil {
			continue
		}
		return events[i].Seq(), events[i].Actor, d.Question, d.Kind
	}
	return 0, "", "", ""
}

func sameValue(t *testing.T, where string, got, want any) {
	t.Helper()
	if path, a, b, same := diffValue(reflect.ValueOf(got), reflect.ValueOf(want), "", func(string) bool { return false }); !same {
		t.Fatalf("%s: %s differs: %s, want %s", where, path, a, b)
	}
}

// checkReaders proves that each reader of the facts of a task gives what the
// raw events of the task give.
func checkReaders(t *testing.T, p *Project, where string, s *State, raw map[string][]eventlog.Event) {
	t.Helper()
	far := time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC)
	for _, id := range s.Order {
		task, events := s.Tasks[id], raw[id]
		at := where + " " + id

		views, err := sessionViews(task)
		if err != nil {
			t.Fatalf("%s: the sessions: %v", at, err)
		}
		sameValue(t, at+": the sessions", views, sessionViewsOf(events))

		seq, actor, question, err := lastAsk(task)
		if err != nil {
			t.Fatalf("%s: the last ask: %v", at, err)
		}
		wseq, wactor, wquestion, wkind := askFromEvents(events)
		if seq != wseq || actor != wactor || question != wquestion {
			t.Fatalf("%s: the last ask is %d %q %q, want %d %q %q", at, seq, actor, question, wseq, wactor, wquestion)
		}
		if got := task.lastAskKind(); got != wkind {
			t.Fatalf("%s: the kind of the last ask is %q, want %q", at, got, wkind)
		}

		note, err := lastVisibleNote(task)
		if err != nil {
			t.Fatalf("%s: the last note: %v", at, err)
		}
		if want := noteFromEvents(events); note != want {
			t.Fatalf("%s: the last note is %q, want %q", at, note, want)
		}

		sv, _, ok, err := p.staleOf(task, far)
		if err != nil {
			t.Fatalf("%s: the stale mark: %v", at, err)
		}
		if ok && len(events) == 0 {
			t.Fatalf("%s: a task with no event is stale", at)
		}
		if ok {
			last := events[len(events)-1]
			if sv.Seq != last.Seq() || !sv.Since.Equal(last.Time) {
				t.Fatalf("%s: the stale mark is of event %d at %s, want %d at %s", at, sv.Seq, sv.Since, last.Seq(), last.Time)
			}
		}
	}
}

func rawByTask(s *State) map[string][]eventlog.Event {
	out := map[string][]eventlog.Event{}
	for id, task := range s.Tasks {
		out[id] = task.events
	}
	return out
}

func TestTheFactsOfATaskGiveWhatItsRawEventsGiveAtEachPrefix(t *testing.T) {
	t.Parallel()
	p, events := savedFixture(t)
	for n := 0; n <= len(events); n++ {
		s, err := p.fold(events[:n:n])
		if err != nil {
			t.Fatal(err)
		}
		checkReaders(t, p, "after "+lastType(events, n), s, rawByTask(s))
	}
}

func TestAStateWithNoRawEventsAndNoLogGivesTheSameFactsAtEachPrefix(t *testing.T) {
	t.Parallel()
	p, events := savedFixture(t)
	for n := 0; n <= len(events); n++ {
		full, err := p.fold(events[:n:n])
		if err != nil {
			t.Fatal(err)
		}
		saved, _, err := DecodeState(savedAt(t, p, events, n), savedVersion)
		if err != nil {
			t.Fatal(err)
		}
		if err := p.settleTasks(saved, saved.Order); err != nil {
			t.Fatal(err)
		}
		checkReaders(t, p, "saved after "+lastType(events, n), saved, rawByTask(full))
	}
}
