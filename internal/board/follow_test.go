package board

import (
	"os"
	"reflect"
	"slices"
	"testing"

	"github.com/ditrytus/acs/internal/eventlog"
)

// scenarioLog writes events of many types to p: tasks created, moved, noted,
// edited, linked, labeled, asked, answered, assumed, acknowledged and
// withdrawn.
func scenarioLog(t *testing.T, p *Project) {
	t.Helper()
	first := mustCreate(t, p, "first")
	second := mustCreate(t, p, "second")
	mustMove(t, p, coordinator, first.ID, "in-progress")
	if err := p.NoteTask(developer, first.ID, "a note"); err != nil {
		t.Fatal(err)
	}
	if err := p.LinkTask(developer, first.ID, "pr", "https://example.com/1"); err != nil {
		t.Fatal(err)
	}
	if _, err := p.EditTask(human, Edit{ID: second.ID, Title: "second, edited", SetTitle: true}); err != nil {
		t.Fatal(err)
	}
	mustAsk(t, p, developer, first.ID, "which colour?")
	if _, err := p.AnswerTask(human, Answer{ID: first.ID, Text: "green"}); err != nil {
		t.Fatal(err)
	}
	if err := p.AssumeTask(developer, first.ID, "a default"); err != nil {
		t.Fatal(err)
	}
	if err := p.AssumeTask(developer, first.ID, "another default"); err != nil {
		t.Fatal(err)
	}
	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	open := s.Tasks[first.ID].OpenAssumptions()
	if err := p.AckTask(human, first.ID, []int{open[0].Seq}); err != nil {
		t.Fatal(err)
	}
	if err := p.WithdrawAssumption(human, "", first.ID, open[1].Seq, "no longer holds"); err != nil {
		t.Fatal(err)
	}
	mustCreate(t, p, "third")
	if err := p.NoteTask(human, second.ID, "after all"); err != nil {
		t.Fatal(err)
	}
}

func followProject(t *testing.T) *Project {
	t.Helper()
	p := personal(t)
	p.spawnBackend = &fakeBackend{name: "fake", startRef: "workspace:1"}
	return p
}

func TestFollowerEqualsAFoldFromTheStartAfterEachEvent(t *testing.T) {
	t.Parallel()
	p := followProject(t)
	scenarioLog(t, p)
	events, err := p.Log.ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	types := map[string]bool{}
	for _, e := range events {
		types[e.ShortType()] = true
	}
	if len(types) < 10 {
		t.Fatalf("the scenario holds %d event types, want at least 10: %v", len(types), types)
	}
	data, err := os.ReadFile(p.Log.Path())
	if err != nil {
		t.Fatal(err)
	}

	// The log grows one line at a time, and the follower reads after each.
	grown := followProject(t)
	emptyLog(t, grown)
	f := grown.Follow()
	lines := logLines(data)
	for i, line := range lines {
		appendRaw(t, grown, line)
		got, err := f.Next()
		if err != nil {
			t.Fatalf("after event %d: %v", i+1, err)
		}
		want, err := grown.fold(mustRead(t, grown))
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("after event %d (%s) the followed state differs from a fold from the start", i+1, events[i].ShortType())
		}
	}
}

func TestFollowerDoesNotChangeTheStateItReturnedBefore(t *testing.T) {
	t.Parallel()
	p := followProject(t)
	scenarioLog(t, p)
	data, err := os.ReadFile(p.Log.Path())
	if err != nil {
		t.Fatal(err)
	}
	lines := logLines(data)
	for cut := 1; cut < len(lines); cut++ {
		grown := followProject(t)
		emptyLog(t, grown)
		for _, line := range lines[:cut] {
			appendRaw(t, grown, line)
		}
		f := grown.Follow()
		before, err := f.Next()
		if err != nil {
			t.Fatal(err)
		}
		snapshot, err := grown.fold(mustRead(t, grown))
		if err != nil {
			t.Fatal(err)
		}
		for _, line := range lines[cut:] {
			appendRaw(t, grown, line)
		}
		if _, err := f.Next(); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(before, snapshot) {
			t.Fatalf("the state after %d events changed when the follower read the events after it", cut)
		}
	}
}

func TestFollowerReadsOneEventForAChangeOfOneEvent(t *testing.T) {
	t.Parallel()
	p := followProject(t)
	scenarioLog(t, p)
	f := p.Follow()
	if _, err := f.Next(); err != nil {
		t.Fatal(err)
	}
	task := mustCreate(t, p, "late")
	if _, err := f.Next(); err != nil {
		t.Fatal(err)
	}
	if err := p.NoteTask(human, task.ID, "one more"); err != nil {
		t.Fatal(err)
	}
	afterWrite := p.Log.EventsRead()
	s, err := f.Next()
	if err != nil {
		t.Fatal(err)
	}
	if got := p.Log.EventsRead() - afterWrite; got != 1 {
		t.Errorf("a change of one event decoded %d events, want 1", got)
	}
	if s.Tasks[task.ID].LastNote != "one more" {
		t.Errorf("last note = %q", s.Tasks[task.ID].LastNote)
	}
}

func TestFollowerReadsTheWholeLogAfterARepair(t *testing.T) {
	t.Parallel()
	p := followProject(t)
	scenarioLog(t, p)
	f := p.Follow()
	if _, err := f.Next(); err != nil {
		t.Fatal(err)
	}
	// A partial line, and then a repair that removes it, while the follower
	// read nothing in between: the log is the one that the follower read.
	file, err := os.OpenFile(p.Log.Path(), os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.WriteString(`{"specversion":"1.0","id":"x"`); err != nil {
		t.Fatal(err)
	}
	file.Close()
	if _, err := p.Log.Repair(); err != nil {
		t.Fatal(err)
	}
	if err := p.NoteTask(human, "T-1", "after the repair"); err != nil {
		t.Fatal(err)
	}
	got, err := f.Next()
	if err != nil {
		t.Fatal(err)
	}
	want, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Error("the followed state differs from a fold from the start")
	}

	// A log that a repair made shorter than what the follower read.
	data, _ := os.ReadFile(p.Log.Path())
	lines := logLines(data)
	if err := os.WriteFile(p.Log.Path(), []byte(joinLogLines(lines[:len(lines)-3])), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err = f.Next()
	if err != nil {
		t.Fatal(err)
	}
	if want, err = p.State(); err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("after the log got shorter, the followed state differs from a fold from the start (err %v)", err)
	}
	if len(got.Events) != len(lines)-3 {
		t.Errorf("events = %d, want %d", len(got.Events), len(lines)-3)
	}
}

func TestFollowerKeepsItsStateOnAnError(t *testing.T) {
	t.Parallel()
	p := followProject(t)
	scenarioLog(t, p)
	f := p.Follow()
	good, err := f.Next()
	if err != nil {
		t.Fatal(err)
	}
	appendRaw(t, p, `{"specversion":"1.0","id":"bad","source":"s","type":"`+eventlog.TypePrefix+`task.noted","subject":"T-404","time":"2026-01-01T00:00:00Z","sequence":"`+eventlog.FormatSeq(len(good.Events)+1)+`","data":{"text":"x"}}`+"\n")
	if _, err := f.Next(); err == nil {
		t.Fatal("a note on a task that does not exist did not fail")
	}
	again, err := f.Next()
	if err == nil {
		t.Fatalf("the second read gave %d events and no error", len(again.Events))
	}
}

func logLines(data []byte) []string {
	var out []string
	start := 0
	for i, b := range data {
		if b == '\n' {
			out = append(out, string(data[start:i+1]))
			start = i + 1
		}
	}
	return out
}

func joinLogLines(lines []string) string {
	var out []byte
	for _, l := range lines {
		out = append(out, l...)
	}
	return string(out)
}

func appendRaw(t *testing.T, p *Project, line string) {
	t.Helper()
	f, err := os.OpenFile(p.Log.Path(), os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err := f.WriteString(line); err != nil {
		t.Fatal(err)
	}
}

func mustRead(t *testing.T, p *Project) []eventlog.Event {
	t.Helper()
	events, err := p.Log.ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	return slices.Clone(events)
}

// emptyLog removes the events that starting p wrote, so that the test can
// write the events of a different log to it.
func emptyLog(t *testing.T, p *Project) {
	t.Helper()
	if err := os.WriteFile(p.Log.Path(), nil, 0o644); err != nil {
		t.Fatal(err)
	}
}
