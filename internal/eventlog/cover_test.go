package eventlog

import (
	"crypto/sha256"
	"errors"
	"os"
	"reflect"
	"strings"
	"testing"
)

func logOf(t *testing.T, n int) *Log {
	t.Helper()
	l := newLog(t)
	for i := 0; i < n; i++ {
		if _, err := l.Transact(func([]Event) ([]Event, error) {
			return []Event{mustNew(t, "task.noted", "T-1")}, nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	return l
}

// coverAfter returns the cover of the first k lines of data, which holds one
// event on each line.
func coverAfter(data []byte, k int) Cover {
	lines := strings.SplitAfter(string(data), "\n")[:k]
	c := Cover{Count: k, Lines: k}
	for _, line := range lines {
		c.Offset += int64(len(line))
		c.LastLen, c.LastSum = len(line), sha256.Sum256([]byte(line))
	}
	return c
}

func TestReadFromAByteReturnsTheTailOfAFullRead(t *testing.T) {
	l := logOf(t, 6)
	all, err := l.ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(l.Path())
	if err != nil {
		t.Fatal(err)
	}
	for k := 0; k <= len(all); k++ {
		at := coverAfter(data, k)
		tail, next, ok, err := l.ReadFrom(at)
		if err != nil || !ok {
			t.Fatalf("after %d events: ok=%v err=%v", k, ok, err)
		}
		if !eventsEqual(tail, all[k:]) {
			t.Fatalf("after %d events: the tail has %d events, want %d", k, len(tail), len(all)-k)
		}
		if want := coverAfter(data, len(all)); next != want {
			t.Fatalf("after %d events: next = %+v, want %+v", k, next, want)
		}
	}
}

func eventsEqual(a, b []Event) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].Sequence != b[i].Sequence || a[i].ID != b[i].ID || !reflect.DeepEqual(a[i].Data, b[i].Data) {
			return false
		}
	}
	return true
}

func TestReadFromRefusesACoverThatTheLogDoesNotHold(t *testing.T) {
	l := logOf(t, 4)
	data, err := os.ReadFile(l.Path())
	if err != nil {
		t.Fatal(err)
	}
	cover := coverAfter(data, 4)
	cases := map[string]func(Cover) Cover{
		"a byte past the end":     func(c Cover) Cover { c.Offset += 10; return c },
		"a changed length":        func(c Cover) Cover { c.LastLen--; return c },
		"a changed hash":          func(c Cover) Cover { c.LastSum[0]++; return c },
		"a byte inside a line":    func(c Cover) Cover { c.Offset -= 3; return c },
		"a covered line too long": func(c Cover) Cover { c.LastLen = int(c.Offset) + 1; return c },
	}
	for name, change := range cases {
		_, _, ok, err := l.ReadFrom(change(cover))
		if err != nil || ok {
			t.Errorf("%s: ok=%v err=%v, want not ok and no error", name, ok, err)
		}
	}
}

func TestReadFromTheEndOfTheLogReturnsNoEvents(t *testing.T) {
	l := logOf(t, 3)
	data, err := os.ReadFile(l.Path())
	if err != nil {
		t.Fatal(err)
	}
	cover := coverAfter(data, 3)
	events, next, ok, err := l.ReadFrom(cover)
	if err != nil || !ok || len(events) != 0 || next != cover {
		t.Fatalf("events=%d next=%+v cover=%+v ok=%v err=%v", len(events), next, cover, ok, err)
	}
}

func TestReadFromTheZeroCoverReadsTheWholeLog(t *testing.T) {
	l := logOf(t, 3)
	events, next, ok, err := l.ReadFrom(Cover{})
	if err != nil || !ok || len(events) != 3 || next.Count != 3 {
		t.Fatalf("events=%d next=%+v ok=%v err=%v", len(events), next, ok, err)
	}
}

func TestACoverCountsPhysicalLinesAndEventsApart(t *testing.T) {
	l := logOf(t, 3)
	data, err := os.ReadFile(l.Path())
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.SplitAfter(string(data), "\n")[:3]
	spaced := lines[0] + "\n" + lines[1] + "\n\n" + lines[2] + "\n"
	if err := os.WriteFile(l.Path(), []byte(spaced), 0o644); err != nil {
		t.Fatal(err)
	}
	all, next, ok, err := l.ReadFrom(Cover{})
	if err != nil || !ok || len(all) != 3 {
		t.Fatalf("events=%d ok=%v err=%v", len(all), ok, err)
	}
	if next.Count != 3 || next.Lines != 6 || next.Offset != int64(len(lines[0])+1+len(lines[1])+2+len(lines[2])) {
		t.Fatalf("next = %+v, want 3 events on 6 lines that end at the last event", next)
	}
	// A cover after the first event: one event and one line.
	first := Cover{Offset: int64(len(lines[0])), Count: 1, Lines: 1, LastLen: len(lines[0]), LastSum: sha256.Sum256([]byte(lines[0]))}
	tail, next2, ok, err := l.ReadFrom(first)
	if err != nil || !ok || len(tail) != 2 || tail[0].Sequence != FormatSeq(2) || next2 != next {
		t.Fatalf("tail=%d next=%+v want %+v ok=%v err=%v", len(tail), next2, next, ok, err)
	}
}

func TestATransactionReportsTheCoverOfTheLogItLeaves(t *testing.T) {
	t.Parallel()
	l := newLog(t)
	var got []Cover
	observe := Observer{Covered: func(c Cover) { got = append(got, c) }}
	for _, add := range []int{2, 0, 3} {
		if _, err := l.TransactObserved(0, func([]Event) ([]Event, error) {
			var added []Event
			for range add {
				added = append(added, mustNew(t, "task.noted", "T-1"))
			}
			return added, nil
		}, observe); err != nil {
			t.Fatal(err)
		}
	}
	if len(got) != 3 {
		t.Fatalf("got %d covers, want 3", len(got))
	}
	_, want, ok, err := l.ReadFrom(Cover{})
	if err != nil || !ok {
		t.Fatalf("read: ok=%v err=%v", ok, err)
	}
	if got[2] != want {
		t.Errorf("the cover after the last transaction is %+v, a full read says %+v", got[2], want)
	}
	if got[1].Count != 2 || got[0].Count != 2 {
		t.Errorf("the covers hold %d and %d events, want 2 and 2", got[0].Count, got[1].Count)
	}
}

func TestATransactionReportsNoCoverWhenTheFileEndsWithABlankLine(t *testing.T) {
	t.Parallel()
	l := newLog(t)
	if _, err := l.Transact(func([]Event) ([]Event, error) { return []Event{mustNew(t, "task.noted", "T-1")}, nil }); err != nil {
		t.Fatal(err)
	}
	f, err := os.OpenFile(l.Path(), os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString("\n"); err != nil {
		t.Fatal(err)
	}
	f.Close()
	called := false
	if _, err := l.TransactObserved(0, func([]Event) ([]Event, error) { return []Event{mustNew(t, "task.noted", "T-1")}, nil }, Observer{Covered: func(Cover) { called = true }}); err != nil {
		t.Fatal(err)
	}
	if called {
		t.Error("the log reported a cover for a file that holds a blank line after its last event")
	}
}

func TestReadCoveredReturnsTheCoveredEventsAndNoOthers(t *testing.T) {
	l := logOf(t, 5)
	data, err := os.ReadFile(l.Path())
	if err != nil {
		t.Fatal(err)
	}
	all, err := l.ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	before := Decodes()
	got, err := l.ReadCovered(coverAfter(data, 3))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, all[:3]) {
		t.Errorf("events = %v, want the first 3 of the log", got)
	}
	if n := Decodes() - before; n < 1 {
		t.Errorf("decodes = %d, want the read counted", n)
	}
	if got, err := l.ReadCovered(Cover{}); err != nil || got != nil {
		t.Errorf("zero cover = %v, %v; want nothing and no error", got, err)
	}
}

func TestReadCoveredRefusesALogThatDoesNotHoldTheCover(t *testing.T) {
	l := logOf(t, 4)
	data, err := os.ReadFile(l.Path())
	if err != nil {
		t.Fatal(err)
	}
	cover := coverAfter(data, 4)
	cases := map[string]func(Cover) Cover{
		"a byte past the end": func(c Cover) Cover { c.Offset += 10; return c },
		"a changed hash":      func(c Cover) Cover { c.LastSum[0]++; return c },
		"a changed count":     func(c Cover) Cover { c.Count++; return c },
	}
	for name, change := range cases {
		got, err := l.ReadCovered(change(cover))
		if !errors.Is(err, ErrCoverLost) || got != nil {
			t.Errorf("%s: events=%v err=%v, want no events and ErrCoverLost", name, got, err)
		}
	}
}

func TestReadTailReturnsTheLastEventsBeforeTheCoverAndDecodesOnlyThem(t *testing.T) {
	l := logOf(t, 40)
	data, err := os.ReadFile(l.Path())
	if err != nil {
		t.Fatal(err)
	}
	all, err := l.ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	cover := coverAfter(data, 30)
	before := l.EventsRead()
	got, err := l.ReadTail(cover, 5)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, all[25:30]) {
		t.Errorf("events = %v, want events 26 to 30", got)
	}
	if n := l.EventsRead() - before; n != 5 {
		t.Errorf("decoded %d events, want 5", n)
	}
	got, err = l.ReadTail(cover, 100)
	if err != nil || !reflect.DeepEqual(got, all[:30]) {
		t.Errorf("more than the cover holds = %d events, %v; want the first 30", len(got), err)
	}
	if got, err := l.ReadTail(Cover{}, 5); err != nil || got != nil {
		t.Errorf("zero cover = %v, %v; want nothing and no error", got, err)
	}
	bad := cover
	bad.LastSum[0]++
	if got, err := l.ReadTail(bad, 5); !errors.Is(err, ErrCoverLost) || got != nil {
		t.Errorf("a changed hash: events=%v err=%v, want no events and ErrCoverLost", got, err)
	}
}
