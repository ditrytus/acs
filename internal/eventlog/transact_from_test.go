package eventlog

import (
	"os"
	"strings"
	"testing"
)

func TestTransactFromAHeldCoverGivesTheTailAndAppendsAfterIt(t *testing.T) {
	t.Parallel()
	l := logOf(t, 6)
	data, err := os.ReadFile(l.Path())
	if err != nil {
		t.Fatal(err)
	}
	all, err := l.ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	read := l.EventsRead()

	var got []Event
	var from bool
	var left Cover
	added, err := l.TransactFrom(0, coverAfter(data, 4), func(events []Event, fromCover bool) ([]Event, error) {
		got, from = events, fromCover
		return []Event{mustNew(t, "task.noted", "T-1")}, nil
	}, Observer{Covered: func(c Cover) { left = c }})
	if err != nil {
		t.Fatal(err)
	}
	if !from || !eventsEqual(got, all[4:]) {
		t.Fatalf("fromCover=%v with %d events, want true with the last 2", from, len(got))
	}
	if n := l.EventsRead() - read; n != 2 {
		t.Errorf("the transaction read %d events, want 2", n)
	}
	if added[0].Sequence != FormatSeq(7) {
		t.Errorf("the new event is %s, want %s", added[0].Sequence, FormatSeq(7))
	}
	_, want, ok, err := l.ReadFrom(Cover{})
	if err != nil || !ok || left != want {
		t.Errorf("the cover left is %+v, a full read says %+v (ok=%v err=%v)", left, want, ok, err)
	}
}

func TestTransactFromACoverThatDoesNotFitReadsTheWholeLog(t *testing.T) {
	t.Parallel()
	l := logOf(t, 5)
	data, err := os.ReadFile(l.Path())
	if err != nil {
		t.Fatal(err)
	}
	cover := coverAfter(data, 3)
	cases := map[string]func(Cover) Cover{
		"the zero cover":    func(Cover) Cover { return Cover{} },
		"a byte past end":   func(c Cover) Cover { c.Offset += 1000; return c },
		"a changed hash":    func(c Cover) Cover { c.LastSum[0]++; return c },
		"a changed length":  func(c Cover) Cover { c.LastLen--; return c },
		"a count too small": func(c Cover) Cover { c.Count--; return c },
		"a count too large": func(c Cover) Cover { c.Count++; return c },
	}
	for name, change := range cases {
		var got []Event
		from := true
		added, err := l.TransactFrom(0, change(cover), func(events []Event, fromCover bool) ([]Event, error) {
			got, from = events, fromCover
			return nil, nil
		}, Observer{})
		if err != nil || len(added) != 0 {
			t.Fatalf("%s: err=%v added=%d", name, err, len(added))
		}
		if from || len(got) != 5 {
			t.Errorf("%s: fromCover=%v with %d events, want false with 5", name, from, len(got))
		}
	}
}

func TestTransactFromACoverAtTheEndOfTheLogGivesNoEvents(t *testing.T) {
	t.Parallel()
	l := logOf(t, 3)
	data, err := os.ReadFile(l.Path())
	if err != nil {
		t.Fatal(err)
	}
	var got []Event
	var from bool
	if _, err := l.TransactFrom(0, coverAfter(data, 3), func(events []Event, fromCover bool) ([]Event, error) {
		got, from = events, fromCover
		return nil, nil
	}, Observer{}); err != nil {
		t.Fatal(err)
	}
	if !from || len(got) != 0 {
		t.Errorf("fromCover=%v with %d events, want true with none", from, len(got))
	}
}

func TestTransactFromACountThatIsNotTheCoveredLinesSequenceReadsTheWholeLog(t *testing.T) {
	t.Parallel()
	l := logOf(t, 4)
	data, err := os.ReadFile(l.Path())
	if err != nil {
		t.Fatal(err)
	}
	for name, count := range map[string]int{"one too small": 3, "one too large": 5} {
		cover := coverAfter(data, 4)
		cover.Count = count
		var got []Event
		from := true
		added, err := l.TransactFrom(0, cover, func(events []Event, fromCover bool) ([]Event, error) {
			got, from = events, fromCover
			return []Event{mustNew(t, "task.noted", "T-1")}, nil
		}, Observer{})
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if from || len(got) != 4 || added[0].Sequence != FormatSeq(5) {
			t.Errorf("%s: fromCover=%v with %d events, new event %s; want false, 4 and %s", name, from, len(got), added[0].Sequence, FormatSeq(5))
		}
		data, err = os.ReadFile(l.Path())
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(l.Path(), []byte(strings.Join(strings.SplitAfter(string(data), "\n")[:4], "")), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestTransactFromReadsTheWholeLogInTheSameTransactionWhenFnAsksForIt(t *testing.T) {
	t.Parallel()
	l := logOf(t, 5)
	data, err := os.ReadFile(l.Path())
	if err != nil {
		t.Fatal(err)
	}
	var calls []bool
	var sizes []int
	added, err := l.TransactFrom(0, coverAfter(data, 3), func(events []Event, fromCover bool) ([]Event, error) {
		calls, sizes = append(calls, fromCover), append(sizes, len(events))
		if fromCover {
			return nil, ErrReadWhole
		}
		return []Event{mustNew(t, "task.noted", "T-1")}, nil
	}, Observer{})
	if err != nil {
		t.Fatal(err)
	}
	if len(calls) != 2 || !calls[0] || calls[1] || sizes[0] != 2 || sizes[1] != 5 {
		t.Errorf("fn got fromCover %v with %v events, want [true false] with [2 5]", calls, sizes)
	}
	if added[0].Sequence != FormatSeq(6) {
		t.Errorf("the new event is %s, want %s", added[0].Sequence, FormatSeq(6))
	}
}
