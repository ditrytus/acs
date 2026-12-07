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

		sameValue(t, at+": the sessions", sessionViews(task), sessionViewsOf(events))

		seq, actor, question, kind := task.LastAsk()
		wseq, wactor, wquestion, wkind := askFromEvents(events)
		if seq != wseq || actor != wactor || question != wquestion || kind != wkind {
			t.Fatalf("%s: the last ask is %d %q %q %q, want %d %q %q %q", at, seq, actor, question, kind, wseq, wactor, wquestion, wkind)
		}

		if note, want := lastVisibleNote(task), noteFromEvents(events); note != want {
			t.Fatalf("%s: the last note is %q, want %q", at, note, want)
		}

		if len(events) == 0 {
			if task.LastSeq() != 0 || task.facts.hasLast {
				t.Fatalf("%s: a task with no event has a last event", at)
			}
			continue
		}
		last := events[len(events)-1]
		if !task.facts.hasLast || task.LastSeq() != last.Seq() || !task.facts.lastTime.Equal(last.Time) {
			t.Fatalf("%s: the last event is %d at %s, want %d at %s", at, task.LastSeq(), task.facts.lastTime, last.Seq(), last.Time)
		}
		if sv, _, ok := p.staleOf(task, far); ok && (sv.Seq != last.Seq() || !sv.Since.Equal(last.Time)) {
			t.Fatalf("%s: the stale mark is of event %d at %s, want %d at %s", at, sv.Seq, sv.Since, last.Seq(), last.Time)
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
