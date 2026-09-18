package eventlog

import (
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func newLog(t *testing.T) *Log {
	t.Helper()
	return Open(filepath.Join(t.TempDir(), "BOARD.log"))
}

func mustNew(t *testing.T, typ, subject string) Event {
	t.Helper()
	e, err := New(typ, subject, map[string]string{"k": "v"})
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func TestTransactStampsEvents(t *testing.T) {
	l := newLog(t)
	for i := 0; i < 3; i++ {
		_, err := l.Transact(func(events []Event) ([]Event, error) {
			return []Event{mustNew(t, "task.noted", "T-1")}, nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	events, err := l.ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 3 {
		t.Fatalf("got %d events, want 3", len(events))
	}
	for i, e := range events {
		if e.Sequence != FormatSeq(i+1) || e.Seq() != i+1 {
			t.Errorf("event %d: sequence %q", i, e.Sequence)
		}
		if e.SpecVersion != "1.0" || e.ID == "" || e.Time.IsZero() {
			t.Errorf("event %d is not stamped: %+v", i, e)
		}
		if e.ShortType() != "task.noted" || e.Type != TypePrefix+"task.noted" {
			t.Errorf("event %d: type %q", i, e.Type)
		}
	}
	if events[0].ID == events[1].ID {
		t.Error("two events have the same ID")
	}
}

func TestTransactErrorWritesNothing(t *testing.T) {
	l := newLog(t)
	boom := errors.New("boom")
	_, err := l.Transact(func([]Event) ([]Event, error) {
		return []Event{mustNew(t, "x", "")}, boom
	})
	if !errors.Is(err, boom) {
		t.Fatalf("err = %v, want boom", err)
	}
	events, err := l.ReadAll()
	if err != nil || len(events) != 0 {
		t.Fatalf("got %d events, %v; want none", len(events), err)
	}
}

func TestConcurrentTransactsStayContiguous(t *testing.T) {
	l := newLog(t)
	const writers, each = 20, 5
	var wg sync.WaitGroup
	for w := 0; w < writers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			// A separate Log value opens the file separately, like a
			// different process.
			own := Open(l.Path())
			for i := 0; i < each; i++ {
				if _, err := own.Transact(func([]Event) ([]Event, error) {
					return []Event{mustNew(t, "x", ""), mustNew(t, "y", "")}, nil
				}); err != nil {
					t.Error(err)
				}
			}
		}()
	}
	wg.Wait()
	events, err := l.ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != writers*each*2 {
		t.Errorf("got %d events, want %d", len(events), writers*each*2)
	}
}

func TestPartialLineIsAnError(t *testing.T) {
	l := newLog(t)
	if _, err := l.Transact(func([]Event) ([]Event, error) {
		return []Event{mustNew(t, "x", "")}, nil
	}); err != nil {
		t.Fatal(err)
	}
	f, err := os.OpenFile(l.Path(), os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	f.WriteString(`{"specversion":"1.0"`)
	f.Close()
	if _, err := l.ReadAll(); !errors.Is(err, ErrPartialLine) {
		t.Errorf("err = %v, want ErrPartialLine", err)
	}
}

func TestGapInSequenceIsAnError(t *testing.T) {
	l := newLog(t)
	line := `{"specversion":"1.0","id":"a","source":"/acs/t","type":"x","time":"2026-01-01T00:00:00Z","sequence":"0000000002"}` + "\n"
	if err := os.WriteFile(l.Path(), []byte(line), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := l.ReadAll(); err == nil {
		t.Error("a log that starts at sequence 2 must be an error")
	}
}

func TestReplaceRefusesInvalidContent(t *testing.T) {
	l := newLog(t)
	err := l.Replace(func([]byte) ([]byte, error) { return []byte("not json\n"), nil })
	if err == nil {
		t.Error("Replace must refuse content that is not a log")
	}
}
