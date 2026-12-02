package eventlog

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

func newLog(t *testing.T) *Log {
	t.Helper()
	l := Open(filepath.Join(t.TempDir(), "BOARD.log"))
	if err := l.Create(); err != nil {
		t.Fatal(err)
	}
	return l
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

// holdExclusiveLock locks path exclusively until the test ends, standing in
// for a different, slow writer.
func holdExclusiveLock(t *testing.T, path string) {
	t.Helper()
	f, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
		f.Close()
	})
}

func TestATimedTransactionGivesUpWhenTheLockIsHeld(t *testing.T) {
	l := newLog(t)
	holdExclusiveLock(t, l.Path())

	start := time.Now()
	_, err := l.TransactObserved(100*time.Millisecond, func([]Event) ([]Event, error) {
		t.Fatal("fn must not run: the lock is held")
		return nil, nil
	}, Observer{})
	if !errors.Is(err, ErrLockTimeout) {
		t.Fatalf("err = %v, want ErrLockTimeout", err)
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Errorf("TransactObserved took %s, want it to give up near its timeout", elapsed)
	}
}

func TestATimedTransactionSucceedsWhenTheLockIsFree(t *testing.T) {
	l := newLog(t)
	_, err := l.TransactObserved(time.Second, func([]Event) ([]Event, error) {
		return []Event{mustNew(t, "task.noted", "T-1")}, nil
	}, Observer{})
	if err != nil {
		t.Fatal(err)
	}
	events, err := l.ReadAll()
	if err != nil || len(events) != 1 {
		t.Fatalf("events = %v, %v", events, err)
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

func TestExtendRefusesInvalidContent(t *testing.T) {
	l := newLog(t)
	err := l.Extend(func([]byte) ([]byte, error) { return []byte("not json\n"), nil })
	if err == nil {
		t.Error("Extend must refuse content that is not a log")
	}
}

func TestTransactNeedsAnExistingLog(t *testing.T) {
	l := Open(filepath.Join(t.TempDir(), "BOARD.log"))
	_, err := l.Transact(func([]Event) ([]Event, error) { return []Event{mustNew(t, "x", "")}, nil })
	if !errors.Is(err, ErrNoLog) {
		t.Errorf("err = %v, want ErrNoLog", err)
	}
	if _, err := l.ReadAll(); !errors.Is(err, ErrNoLog) {
		t.Errorf("ReadAll err = %v, want ErrNoLog", err)
	}
	if l.Exists() {
		t.Error("Transact made the file")
	}
}

func appendOne(t *testing.T, l *Log) {
	t.Helper()
	if _, err := l.Transact(func([]Event) ([]Event, error) {
		return []Event{mustNew(t, "x", "")}, nil
	}); err != nil {
		t.Fatal(err)
	}
}

func TestExtendOnlyAppends(t *testing.T) {
	l := newLog(t)
	appendOne(t, l)
	first, _ := os.ReadFile(l.Path())
	appendOne(t, l)
	both, _ := os.ReadFile(l.Path())

	shorter := Open(filepath.Join(t.TempDir(), "BOARD.log"))
	if err := shorter.Extend(func([]byte) ([]byte, error) { return first, nil }); err != nil {
		t.Fatal(err)
	}
	if err := shorter.Extend(func([]byte) ([]byte, error) { return both, nil }); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(shorter.Path()); string(got) != string(both) {
		t.Errorf("after Extend the log is %q", got)
	}
	if err := shorter.Extend(func([]byte) ([]byte, error) { return first, nil }); err == nil {
		t.Error("Extend must refuse a shorter log")
	}
}

func TestRepairRemovesOnlyAPartialLastLine(t *testing.T) {
	l := newLog(t)
	appendOne(t, l)
	appendOne(t, l)
	f, _ := os.OpenFile(l.Path(), os.O_APPEND|os.O_WRONLY, 0)
	f.WriteString(`{"specversion":"1.0","id":"z"`)
	f.Close()
	cut, err := l.Repair()
	if err != nil || string(cut) != `{"specversion":"1.0","id":"z"` {
		t.Fatalf("Repair = %q, %v", cut, err)
	}
	events, err := l.ReadAll()
	if err != nil || len(events) != 2 {
		t.Errorf("after Repair: %d events, %v", len(events), err)
	}
	if cut, err := l.Repair(); err != nil || cut != nil {
		t.Errorf("a second Repair = %q, %v; want nothing", cut, err)
	}
}

// TestLineNumberMatchesSequenceWithNoBlankLines proves the ordinary case: a
// log that only [Log.Transact] ever wrote to has no blank lines, so the
// seq-th event sits on physical line seq.
func TestLineNumberMatchesSequenceWithNoBlankLines(t *testing.T) {
	l := newLog(t)
	appendOne(t, l)
	appendOne(t, l)
	appendOne(t, l)
	for seq := 1; seq <= 3; seq++ {
		line, err := l.LineNumber(seq)
		if err != nil {
			t.Fatalf("LineNumber(%d): %v", seq, err)
		}
		if line != seq {
			t.Errorf("LineNumber(%d) = %d, want %d", seq, line, seq)
		}
	}
}

// TestLineNumberSkipsAHandWrittenBlankLine proves that LineNumber names the
// true physical line, not the event's own count, once a hand edit has left
// a blank line among real ones: the two numbers then differ.
func TestLineNumberSkipsAHandWrittenBlankLine(t *testing.T) {
	l := newLog(t)
	appendOne(t, l)
	f, err := os.OpenFile(l.Path(), os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString("\n"); err != nil {
		t.Fatal(err)
	}
	f.Close()
	appendOne(t, l)

	line, err := l.LineNumber(2)
	if err != nil {
		t.Fatal(err)
	}
	if line != 3 {
		t.Errorf("LineNumber(2) = %d, want 3 (line 2 is the blank one)", line)
	}
}

// TestLineNumberOfAnAbsentSequenceIsAnError proves LineNumber refuses a
// sequence the log does not have, instead of returning a wrong line.
func TestLineNumberOfAnAbsentSequenceIsAnError(t *testing.T) {
	l := newLog(t)
	appendOne(t, l)
	if _, err := l.LineNumber(2); err == nil {
		t.Error("LineNumber of a sequence past the end of the log must be an error")
	}
}

func appendEvents(t *testing.T, l *Log, n int) {
	t.Helper()
	for i := 0; i < n; i++ {
		appendOne(t, l)
	}
}

func TestReadSinceReadsOnlyTheEventsAfterTheCursor(t *testing.T) {
	l := newLog(t)
	appendEvents(t, l, 3)
	events, cur, ok, err := l.ReadSince(Cursor{})
	if err != nil || !ok || len(events) != 3 || cur.Count() != 3 {
		t.Fatalf("first read: %d events, count %d, ok %v, err %v", len(events), cur.Count(), ok, err)
	}
	appendEvents(t, l, 1)
	before := l.EventsRead()
	events, cur, ok, err = l.ReadSince(cur)
	if err != nil || !ok {
		t.Fatalf("second read: ok %v, err %v", ok, err)
	}
	if len(events) != 1 || events[0].Seq() != 4 {
		t.Fatalf("second read events = %+v, want only event 4", events)
	}
	if got := l.EventsRead() - before; got != 1 {
		t.Errorf("a change of one event decoded %d events, want 1", got)
	}
	if cur.Count() != 4 {
		t.Errorf("count = %d, want 4", cur.Count())
	}
	events, _, ok, err = l.ReadSince(cur)
	if err != nil || !ok || len(events) != 0 {
		t.Errorf("read with nothing new: %d events, ok %v, err %v", len(events), ok, err)
	}
}

func TestReadSinceRefusesALogThatDoesNotContinueTheCursor(t *testing.T) {
	l := newLog(t)
	appendEvents(t, l, 3)
	_, cur, _, err := l.ReadSince(Cursor{})
	if err != nil {
		t.Fatal(err)
	}

	t.Run("a log that is shorter", func(t *testing.T) {
		data, _ := os.ReadFile(l.Path())
		short := Open(filepath.Join(t.TempDir(), "BOARD.log"))
		if err := os.WriteFile(short.Path(), data[:len(data)/2], 0o644); err != nil {
			t.Fatal(err)
		}
		if _, _, ok, err := short.ReadSince(cur); ok || err != nil {
			t.Errorf("ok %v, err %v, want not ok and no error", ok, err)
		}
	})

	t.Run("a log that was replaced by one of the same size", func(t *testing.T) {
		data, _ := os.ReadFile(l.Path())
		other := Open(filepath.Join(t.TempDir(), "BOARD.log"))
		changed := append([]byte(nil), data...)
		i := len(changed) - 5
		changed[i] ^= 1
		if err := os.WriteFile(other.Path(), changed, 0o644); err != nil {
			t.Fatal(err)
		}
		if _, _, ok, err := other.ReadSince(cur); ok || err != nil {
			t.Errorf("ok %v, err %v, want not ok and no error", ok, err)
		}
	})
}

func TestReadSinceRefusesAnEditInPlaceAndAReplacedFile(t *testing.T) {
	l := newLog(t)
	appendEvents(t, l, 3)
	_, cur, _, err := l.ReadSince(Cursor{})
	if err != nil {
		t.Fatal(err)
	}

	t.Run("an earlier line edited with the same size", func(t *testing.T) {
		data, _ := os.ReadFile(l.Path())
		edited := bytes.Replace(data, []byte(`"id":"`), []byte(`"ID":"`), 1)
		if err := os.WriteFile(l.Path(), edited, 0o644); err != nil {
			t.Fatal(err)
		}
		later := time.Now().Add(time.Minute)
		if err := os.Chtimes(l.Path(), later, later); err != nil {
			t.Fatal(err)
		}
		if _, _, ok, err := l.ReadSince(cur); ok || err != nil {
			t.Errorf("ok %v, err %v, want not ok and no error", ok, err)
		}
		if err := os.WriteFile(l.Path(), data, 0o644); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("a file with the same content in its place", func(t *testing.T) {
		data, _ := os.ReadFile(l.Path())
		other := l.Path() + ".new"
		if err := os.WriteFile(other, data, 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(other, l.Path()); err != nil {
			t.Fatal(err)
		}
		if _, _, ok, err := l.ReadSince(cur); ok || err != nil {
			t.Errorf("ok %v, err %v, want not ok and no error", ok, err)
		}
	})
}

func TestReadSinceNamesThePhysicalLineOfAnError(t *testing.T) {
	l := newLog(t)
	appendOne(t, l)
	data, _ := os.ReadFile(l.Path())
	if err := os.WriteFile(l.Path(), append([]byte("\n\n"), data...), 0o644); err != nil {
		t.Fatal(err)
	}
	// Event 1 is on line 3 now.
	_, cur, ok, err := l.ReadSince(Cursor{})
	if err != nil || !ok || cur.Count() != 1 {
		t.Fatalf("ok %v, err %v, count %d", ok, err, cur.Count())
	}
	f, err := os.OpenFile(l.Path(), os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString("not json\n"); err != nil {
		t.Fatal(err)
	}
	f.Close()
	_, _, _, err = l.ReadSince(cur)
	if err == nil || !strings.Contains(err.Error(), "line 4:") {
		t.Errorf("error = %v, want one that names line 4", err)
	}
}
