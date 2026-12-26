package board

import (
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ditrytus/acs/internal/eventlog"
	"github.com/ditrytus/acs/internal/harness"
	"github.com/ditrytus/acs/internal/profile"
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
	if err := assumeTask(p, developer, "", first.ID, "a default"); err != nil {
		t.Fatal(err)
	}
	if err := assumeTask(p, developer, "", first.ID, "another default"); err != nil {
		t.Fatal(err)
	}
	s, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	open := s.Tasks[first.ID].OpenItems()
	if err := ackTask(p, human, first.ID, []int{open[0].Seq}); err != nil {
		t.Fatal(err)
	}
	if err := withdrawAssumption(p, human, "", first.ID, open[1].Seq, "no longer holds"); err != nil {
		t.Fatal(err)
	}
	// The same closes as a log of an earlier version holds them.
	if _, err := p.Log.Transact(func([]eventlog.Event) ([]eventlog.Event, error) {
		acked, err := eventlog.New(TypeTaskAssumptionAcked, first.ID, TaskAssumptionAcked{Sequences: []int{open[0].Seq}})
		if err != nil {
			return nil, err
		}
		withdrawn, err := eventlog.New(TypeTaskAssumptionWithdrawn, first.ID, TaskAssumptionWithdrawn{Sequence: open[1].Seq, Note: "gone"})
		acked.Actor, withdrawn.Actor = human.Name, human.Name
		return []eventlog.Event{acked, withdrawn}, err
	}); err != nil {
		t.Fatal(err)
	}
	// Hook events of a session on a task and of a session with no task, each
	// twice, so that a later one changes what an earlier one recorded.
	for _, task := range []string{first.ID, ""} {
		for _, kind := range []harness.HookKind{harness.HookSessionStart, harness.HookTurnStart, harness.HookWaiting} {
			if err := p.RecordHook(developer, task, kind, harness.HookData{SessionID: "s-dev", Prompt: "go"}); err != nil {
				t.Fatal(err)
			}
		}
	}
	mustCreate(t, p, "third")
	if err := p.NoteTask(human, second.ID, "after all"); err != nil {
		t.Fatal(err)
	}
}

// A new field of the state needs a decision: [Project.advance], [Task.clone]
// and [hookFold.clone] copy every field that [State.apply] changes in place.
func TestEveryFieldOfTheStateIsKnownToTheCopy(t *testing.T) {
	t.Parallel()
	want := map[reflect.Type]int{
		reflect.TypeOf(State{}):    10,
		reflect.TypeOf(hookFold{}): 3,
		reflect.TypeOf(Task{}):     38,
	}
	for typ, n := range want {
		if typ.NumField() != n {
			t.Errorf("%s has %d fields, want %d: copy the new field in follow.go if apply changes it, add it to the mirror types in saved.go, then change this number", typ.Name(), typ.NumField(), n)
		}
	}
}

// legacyAssumptions is the legacy map of a test profile whose log holds old
// assumption events.
var legacyAssumptions = map[string]string{profile.LegacyAssumption: assumptionType, profile.LegacyQuestion: "question"}

func followProject(t *testing.T) *Project {
	t.Helper()
	p := personal(t)
	p.spawnBackend = &fakeBackend{name: "fake", startRef: "workspace:1"}
	p.Profile.Legacy = legacyAssumptions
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

func TestFollowerContinuesAfterARepairOfALineItNeverRead(t *testing.T) {
	t.Parallel()
	p := followProject(t)
	scenarioLog(t, p)
	f := p.Follow()
	if _, err := f.Next(); err != nil {
		t.Fatal(err)
	}
	appendRaw(t, p, `{"specversion":"1.0","id":"x"`)
	if _, err := p.Log.Repair(); err != nil {
		t.Fatal(err)
	}
	if err := p.NoteTask(human, "T-1", "after the repair"); err != nil {
		t.Fatal(err)
	}
	before := p.Log.EventsRead()
	got, err := f.Next()
	if err != nil {
		t.Fatal(err)
	}
	if read := p.Log.EventsRead() - before; read != 1 {
		t.Errorf("the read after the repair decoded %d events, want 1", read)
	}
	want, err := p.State()
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Error("the followed state differs from a fold from the start")
	}
}

func TestFollowerReadsTheWholeLogWhenTheLogGotShorter(t *testing.T) {
	t.Parallel()
	p := followProject(t)
	scenarioLog(t, p)
	f := p.Follow()
	read, err := f.Next()
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(p.Log.Path())
	if err != nil {
		t.Fatal(err)
	}
	lines := logLines(data)
	kept := len(lines) - 3
	if err := os.WriteFile(p.Log.Path(), []byte(strings.Join(lines[:kept], "")), 0o644); err != nil {
		t.Fatal(err)
	}
	before := p.Log.EventsRead()
	got, err := f.Next()
	if err != nil {
		t.Fatal(err)
	}
	if n := p.Log.EventsRead() - before; n != int64(kept) {
		t.Errorf("the read of a shorter log decoded %d events, want all %d", n, kept)
	}
	want, err := p.State()
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("the followed state differs from a fold from the start (err %v)", err)
	}
	if len(got.events) != kept || len(read.events) != len(lines) {
		t.Errorf("events = %d (was %d), want %d", len(got.events), len(read.events), kept)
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
	mustRawEvent(t, p, human, time.Now(), "task.noted", "T-404", map[string]string{"text": "x"})
	for i := 0; i < 2; i++ {
		if _, err := f.Next(); err == nil {
			t.Fatalf("read %d of a note on a task that does not exist did not fail", i+1)
		}
		if f.state != good || f.cursor.Count() != len(good.events) {
			t.Fatalf("after the failed read %d the follower did not keep its state and cursor", i+1)
		}
	}
}

func TestFollowerSeesAnEditInPlaceAfterAReadThatFoundNoEvent(t *testing.T) {
	t.Parallel()
	p := followProject(t)
	scenarioLog(t, p)
	f := p.Follow()
	if _, err := f.Next(); err != nil {
		t.Fatal(err)
	}
	appendRaw(t, p, "\n")
	if _, err := f.Next(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(p.Log.Path())
	if err != nil {
		t.Fatal(err)
	}
	edited := strings.ReplaceAll(string(data), "a note", "A NOTE")
	if err := os.WriteFile(p.Log.Path(), []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}
	later := time.Now().Add(time.Minute)
	if err := os.Chtimes(p.Log.Path(), later, later); err != nil {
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
}

func logLines(data []byte) []string {
	lines := strings.SplitAfter(string(data), "\n")
	return lines[:len(lines)-1]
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
