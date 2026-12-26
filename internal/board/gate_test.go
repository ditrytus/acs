package board

import (
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/ditrytus/acs/internal/eventlog"
)

func sequences(events []eventlog.Event) []int {
	out := make([]int, len(events))
	for i, e := range events {
		out[i] = e.Seq()
	}
	return out
}

func TestAStateDecodedWithNoRawEventsGivesTheEventsOfAFullReadWithOneDecode(t *testing.T) {
	t.Parallel()
	p, events := savedFixture(t)
	full, err := p.fold(events)
	if err != nil {
		t.Fatal(err)
	}
	for n := 1; n <= len(events); n++ {
		got := restored(t, p, savedAt(t, p, events, n))
		if want, have := sequences(mustEvents(t, full)), sequences(mustEvents(t, got)); !slices.Equal(want, have) {
			t.Fatalf("saved after %d events: state events = %v, want %v", n, have, want)
		}
		for _, id := range full.Order {
			want, have := sequences(mustEvents(t, full.Tasks[id])), sequences(mustEvents(t, got.Tasks[id]))
			if !slices.Equal(want, have) {
				t.Fatalf("saved after %d events: events of %s = %v, want %v", n, id, have, want)
			}
		}
		if got.src.loads > 1 {
			t.Fatalf("saved after %d events: the log was decoded %d times, want at most once", n, got.src.loads)
		}
	}
}

func TestAStateFromAFullReadAnswersFromMemory(t *testing.T) {
	t.Parallel()
	p, events := savedFixture(t)
	s, err := p.fold(events)
	if err != nil {
		t.Fatal(err)
	}
	if s.src != nil {
		t.Fatal("a full read has an event source, want none")
	}
	before := EventAsks()
	if got := len(mustEvents(t, s)); got != len(events) {
		t.Fatalf("events = %d, want %d", got, len(events))
	}
	if EventAsks() <= before {
		t.Error("the ask was not counted")
	}
}

func TestAnAskAfterTheLogWasCutIsAnErrorNotAnEmptyList(t *testing.T) {
	t.Parallel()
	p, events := savedFixture(t)
	n := len(events) - 3
	got := restored(t, p, savedAt(t, p, events, n))
	cover := coverOfLog(t, p, n)
	if err := os.Truncate(p.Log.Path(), cover.Offset-10); err != nil {
		t.Fatal(err)
	}
	all, err := got.Events()
	if !errors.Is(err, eventlog.ErrCoverLost) || all != nil {
		t.Errorf("State.Events() = %d events, %v; want no events and ErrCoverLost", len(all), err)
	}
	id := got.Order[0]
	taskEvents, err := got.Tasks[id].Events()
	if !errors.Is(err, eventlog.ErrCoverLost) || taskEvents != nil {
		t.Errorf("Task.Events() = %d events, %v; want no events and ErrCoverLost", len(taskEvents), err)
	}
}

func TestAnAskAfterTheLastCoveredLineChangedIsAnError(t *testing.T) {
	t.Parallel()
	p, events := savedFixture(t)
	n := len(events) - 2
	got := restored(t, p, savedAt(t, p, events, n))
	data, err := os.ReadFile(p.Log.Path())
	if err != nil {
		t.Fatal(err)
	}
	lines := logLines(data)
	lines[n-1] = strings.Repeat("x", len(lines[n-1])-1) + "\n"
	if err := os.WriteFile(p.Log.Path(), []byte(strings.Join(lines, "")), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := got.Events(); !errors.Is(err, eventlog.ErrCoverLost) {
		t.Errorf("State.Events() error = %v, want ErrCoverLost", err)
	}
}

func TestADecodedStateWithNoLogToReadFromAsksInVain(t *testing.T) {
	t.Parallel()
	p, events := savedFixture(t)
	s, _, err := DecodeState(savedAt(t, p, events, len(events)-1), savedVersion)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Events(); !errors.Is(err, ErrNoEventSource) {
		t.Errorf("State.Events() error = %v, want ErrNoEventSource", err)
	}
	if got, want := s.EventCount(), len(events)-1; got != want {
		t.Errorf("EventCount() = %d, want %d: the count needs no log", got, want)
	}
}

// TestNoCodeOutsideTheGateReadsTheRawEventFields reads the source of the
// package: the fields events and src of a state and of a task belong to the
// gate, the fold and the follower.
func TestNoCodeOutsideTheGateReadsTheRawEventFields(t *testing.T) {
	t.Parallel()
	allowed := map[string]bool{"gate.go": true, "state.go": true, "follow.go": true, "saved.go": true, "task_facts.go": true}
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") || allowed[name] {
			continue
		}
		f, err := parser.ParseFile(fset, name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(f, func(n ast.Node) bool {
			if sel, ok := n.(*ast.SelectorExpr); ok && (sel.Sel.Name == "events" || sel.Sel.Name == "src") {
				t.Errorf("%s reads the field %s of a state or a task; ask the gate", fset.Position(sel.Pos()), sel.Sel.Name)
			}
			return true
		})
	}
}

// TestTheEventTypesOfTheGateAreTheOnesTheFoldKeeps reads the fold: a case of
// [State.apply] keeps its event among the events of the task when its body
// appends to the field events, calls foldSessionClosed or builds the task with
// the event. The gate has to give the same set from the log.
func TestTheEventTypesOfTheGateAreTheOnesTheFoldKeeps(t *testing.T) {
	t.Parallel()
	f, err := parser.ParseFile(token.NewFileSet(), "state.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	kept := map[string]bool{}
	for _, decl := range f.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Name.Name != "apply" && fn.Name.Name != "fold" {
			continue
		}
		ast.Inspect(fn, func(n ast.Node) bool {
			clause, ok := n.(*ast.CaseClause)
			if !ok {
				return true
			}
			keeps := false
			for _, stmt := range clause.Body {
				ast.Inspect(stmt, func(n ast.Node) bool {
					switch n := n.(type) {
					case *ast.SelectorExpr:
						keeps = keeps || n.Sel.Name == "events" || n.Sel.Name == "record"
					case *ast.KeyValueExpr:
						if id, ok := n.Key.(*ast.Ident); ok && id.Name == "events" {
							keeps = true
						}
					case *ast.CallExpr:
						if id, ok := n.Fun.(*ast.Ident); ok && id.Name == "foldSessionClosed" {
							keeps = true
						}
					}
					return true
				})
			}
			if !keeps {
				return true
			}
			for _, expr := range clause.List {
				if id, ok := expr.(*ast.Ident); ok {
					kept[id.Name] = true
				}
			}
			return true
		})
	}
	values := map[string]string{}
	for _, decl := range f.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.CONST {
			continue
		}
		for _, spec := range gen.Specs {
			vs := spec.(*ast.ValueSpec)
			for i, name := range vs.Names {
				if lit, ok := vs.Values[i].(*ast.BasicLit); ok && strings.HasPrefix(name.Name, "Type") {
					values[name.Name] = strings.Trim(lit.Value, `"`)
				}
			}
		}
	}
	// [State.apply] keeps every old event.
	for name, value := range values {
		e := eventlog.Event{Type: eventlog.TypePrefix + value, Data: []byte(`{"kind":"decision"}`)}
		if old, err := legacyEvent(e, &Task{}); err != nil {
			t.Fatal(err)
		} else if old {
			kept[name] = true
		}
	}
	var fold []string
	for name := range kept {
		fold = append(fold, values[name])
	}
	var gate []string
	for typ := range taskEventTypes {
		gate = append(gate, typ)
	}
	slices.Sort(fold)
	slices.Sort(gate)
	if !slices.Equal(fold, gate) {
		t.Errorf("the fold keeps %v among the events of a task, the gate knows %v", fold, gate)
	}
}

func TestEveryReaderOfAStateDecodedWithNoRawEventsAnswersAsAfterAFullRead(t *testing.T) {
	t.Parallel()
	p, events := savedFixture(t)
	full, err := p.fold(events)
	if err != nil {
		t.Fatal(err)
	}
	now := p.Log.Now()
	for n := 1; n <= len(events); n += 3 {
		got := restored(t, p, savedAt(t, p, events, n))
		if want, have := unwrap(p.RenderState(full)), unwrap(p.RenderState(got)); want != have {
			t.Fatalf("saved after %d events: the board differs:\n%s\nwant:\n%s", n, have, want)
		}
		if want, have := p.NeedsYouView(full), p.NeedsYouView(got); !reflect.DeepEqual(want, have) {
			t.Fatalf("saved after %d events: the needs-you view = %+v, want %+v", n, have, want)
		}
		wantStale, wantNext := mustStale(t, p, full, now)
		haveStale, haveNext := mustStale(t, p, got, now)
		if !reflect.DeepEqual(wantStale, haveStale) || !wantNext.Equal(haveNext) {
			t.Fatalf("saved after %d events: stale = %+v, want %+v", n, haveStale, wantStale)
		}
		if want, have := full.AdoptedVersion(), got.AdoptedVersion(); want != have {
			t.Fatalf("saved after %d events: adopted version = %q, want %q", n, have, want)
		}
		if got.src.loads != 0 {
			t.Fatalf("saved after %d events: the log was decoded %d times, want none", n, got.src.loads)
		}
		// The history of a task is the one reader here that asks for raw events.
		for _, id := range full.Order {
			want := unwrap(p.TaskView(full, full.Tasks[id], nil))
			have := unwrap(p.TaskView(got, got.Tasks[id], nil))
			if !reflect.DeepEqual(want, have) {
				t.Fatalf("saved after %d events: the view of %s = %+v, want %+v", n, id, have, want)
			}
		}
	}
}

func TestTheFirstAskOnADecodedStateCountsOneLoadOfTheLog(t *testing.T) {
	t.Parallel()
	p, events := savedFixture(t)
	got := restored(t, p, savedAt(t, p, events, len(events)-2))
	before := EventLoads()
	mustEvents(t, got)
	if EventLoads() <= before {
		t.Error("the load of the log was not counted")
	}
	if got.src.loads != 1 {
		t.Errorf("loads = %d, want 1", got.src.loads)
	}
}

func TestRecentEventsOfADecodedStateAreTheLastOnesAndDecodeOnlyThem(t *testing.T) {
	t.Parallel()
	p, events := savedFixture(t)
	for n := 1; n <= len(events); n++ {
		got := restored(t, p, savedAt(t, p, events, n))
		wantAll := events
		before := p.Log.EventsRead()
		recent, err := got.RecentEvents(recentEvents)
		if err != nil {
			t.Fatal(err)
		}
		want := wantAll[max(0, len(wantAll)-recentEvents):]
		if !reflect.DeepEqual(recent, want) {
			t.Fatalf("saved after %d events: recent events end at %v, want %v", n, recent[len(recent)-1].Sequence, want[len(want)-1].Sequence)
		}
		if read := p.Log.EventsRead() - before; read > recentEvents {
			t.Fatalf("saved after %d events: the read decoded %d events, want at most %d", n, read, recentEvents)
		}
		if got.src.loads != 0 {
			t.Fatalf("saved after %d events: the log was decoded whole", n)
		}
	}
}

func TestTheAdoptedVersionAndTheUnwatchedActorsComeFromTheFold(t *testing.T) {
	t.Parallel()
	p, events := savedFixture(t)
	full, err := p.fold(events)
	if err != nil {
		t.Fatal(err)
	}
	if got := full.AdoptedVersion(); got != "v1" {
		t.Errorf("adopted version = %q, want v1", got)
	}
	if full.adoptedAt.IsZero() {
		t.Error("the time of the adoption is not folded")
	}
	seen := false
	for n := 1; n <= len(events); n++ {
		prefix, err := p.fold(events[:n])
		if err != nil {
			t.Fatal(err)
		}
		got, _, err := DecodeState(savedAt(t, p, events, n), savedVersion)
		if err != nil {
			t.Fatal(err)
		}
		if want, have := prefix.AdoptedVersion(), got.AdoptedVersion(); want != have {
			t.Fatalf("saved after %d events: adopted version = %q, want %q", n, have, want)
		}
		if want, have := p.unwatchedSince(prefix), p.unwatchedSince(got); !reflect.DeepEqual(want, have) {
			t.Fatalf("saved after %d events: unwatched = %v, want %v", n, have, want)
		}
		seen = seen || len(prefix.unwatched) > 0
	}
	if !seen {
		t.Fatal("the fixture has a session.unwatched event, and no prefix of it folds an unwatched actor")
	}
}

func TestAnAskForATaskOfADecodedStateParsesOnlyItsEvents(t *testing.T) {
	p, events := savedFixture(t)
	full, err := p.fold(events)
	if err != nil {
		t.Fatal(err)
	}
	got := restored(t, p, savedAt(t, p, events, len(events)))
	id := full.Order[0]
	own := 0
	for _, e := range events {
		if e.Subject == id {
			own++
		}
	}
	// Not parallel: the count of decoded events is one of the process.
	before := eventlog.EventsDecoded()
	if want, have := sequences(mustEvents(t, full.Tasks[id])), sequences(mustEvents(t, got.Tasks[id])); !slices.Equal(want, have) {
		t.Fatalf("events of %s = %v, want %v", id, have, want)
	}
	if n := eventlog.EventsDecoded() - before; n != int64(own) {
		t.Errorf("parsed %d events, want the %d of %s", n, own, id)
	}
	if got.src.loaded {
		t.Error("the source read the whole covered part")
	}
	want, err := full.ProjectEvents()
	if err != nil {
		t.Fatal(err)
	}
	have, err := got.ProjectEvents()
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(sequences(want), sequences(have)) || got.src.loaded {
		t.Errorf("project events = %v (whole read: %v), want %v and no whole read", sequences(have), got.src.loaded, sequences(want))
	}
}

func TestTheEventsOfASubjectAreTheSameBeforeAndAfterTheWholeRead(t *testing.T) {
	t.Parallel()
	p, events := savedFixture(t)
	full, err := p.fold(events)
	if err != nil {
		t.Fatal(err)
	}
	got := restored(t, p, savedAt(t, p, events, len(events)))
	first, last := full.Order[0], full.Order[len(full.Order)-1]
	if first == last {
		t.Fatal("the fixture has one task, want two")
	}
	check := func(subject string) {
		t.Helper()
		var want, have []eventlog.Event
		switch {
		case subject == "":
			want, have = unwrap(full.ProjectEvents()), unwrap(got.ProjectEvents())
		case full.Tasks[subject] == nil:
			have = mustEvents(t, &Task{ID: subject, src: got.src})
		default:
			want, have = mustEvents(t, full.Tasks[subject]), mustEvents(t, got.Tasks[subject])
		}
		if !slices.Equal(sequences(want), sequences(have)) {
			t.Errorf("events of %q = %v, want %v", subject, sequences(have), sequences(want))
		}
	}
	// A subject with no event takes one of the three reads.
	for _, subject := range []string{"", first, "T-none"} {
		check(subject)
	}
	if got.src.loaded {
		t.Fatal("the source read the whole covered part for three subjects")
	}
	check(last)
	if got.src.loads != 1 {
		t.Errorf("whole reads = %d, want 1 at the fourth subject", got.src.loads)
	}
	for _, subject := range []string{"", first} {
		check(subject)
	}
}

func TestTheProjectEventsOfADecodedStateAreThoseOfAFullReadAtEachCover(t *testing.T) {
	t.Parallel()
	p, events := savedFixture(t)
	full, err := p.fold(events)
	if err != nil {
		t.Fatal(err)
	}
	want := sequences(unwrap(full.ProjectEvents()))
	for n := 1; n <= len(events); n++ {
		got := restored(t, p, savedAt(t, p, events, n))
		if have := sequences(unwrap(got.ProjectEvents())); !slices.Equal(want, have) {
			t.Fatalf("saved after %d events: project events = %v, want %v", n, have, want)
		}
	}
}
