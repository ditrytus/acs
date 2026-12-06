package eventlog

import (
	"crypto/sha256"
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
