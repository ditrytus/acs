// Package eventlog stores ACS events in an append-only file.
//
// Each line of the file is one event in the CloudEvents 1.0 JSON format.
// The file is the only source of truth for a project.
// A writer locks the file, reads the previous events, and appends the new
// events. Thus, a check on the current state and the write that comes after
// it cannot interleave with a different writer.
//
// Each event has a sequence number. The CloudEvents sequence extension
// specifies the number as a string that sorts lexicographically.
// The log gives the numbers 1, 2, 3 and so on, with zeros before them.
package eventlog

import (
	"bufio"
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"syscall"
	"time"
)

// SpecVersion is the CloudEvents version of each event.
const SpecVersion = "1.0"

// TypePrefix is the reverse-DNS prefix of each ACS event type.
const TypePrefix = "io.github.ditrytus.acs."

// An Event is one CloudEvents 1.0 event.
// Actor and ActorSession are extension attributes.
type Event struct {
	SpecVersion     string          `json:"specversion"`
	ID              string          `json:"id"`
	Source          string          `json:"source"`
	Type            string          `json:"type"`
	Subject         string          `json:"subject,omitempty"`
	Time            time.Time       `json:"time"`
	DataContentType string          `json:"datacontenttype,omitempty"`
	Sequence        string          `json:"sequence"`
	Actor           string          `json:"actor,omitempty"`
	ActorSession    string          `json:"actorsession,omitempty"`
	Data            json.RawMessage `json:"data,omitempty"`
}

// ShortType returns the event type without [TypePrefix].
func (e Event) ShortType() string {
	if len(e.Type) > len(TypePrefix) && e.Type[:len(TypePrefix)] == TypePrefix {
		return e.Type[len(TypePrefix):]
	}
	return e.Type
}

// Seq returns the sequence number as an integer.
func (e Event) Seq() int {
	n, _ := strconv.Atoi(e.Sequence)
	return n
}

// DecodeData decodes the event data into v.
func (e Event) DecodeData(v any) error {
	if len(e.Data) == 0 {
		return nil
	}
	return json.Unmarshal(e.Data, v)
}

// New returns an event of the short type t, with data encoded as JSON.
// The log sets the ID, the time and the sequence when it appends the event.
func New(t, subject string, data any) (Event, error) {
	e := Event{Type: TypePrefix + t, Subject: subject}
	if data != nil {
		raw, err := json.Marshal(data)
		if err != nil {
			return Event{}, err
		}
		e.Data = raw
		e.DataContentType = "application/json"
	}
	return e, nil
}

// A Log is one event log file.
// A Log is safe for concurrent use by goroutines and by processes,
// because each operation locks the file.
type Log struct {
	path string

	// Now returns the current time. Tests replace it.
	Now func() time.Time
}

// Open returns the log in the file at path. It does not touch the file.
func Open(path string) *Log {
	return &Log{path: path, Now: time.Now}
}

// Path returns the path of the log file.
func (l *Log) Path() string { return l.path }

// Exists reports whether there is a log file.
func (l *Log) Exists() bool {
	_, err := os.Stat(l.path)
	return err == nil
}

// ReadAll returns all the events in the log. It holds a shared lock while it
// reads.
func (l *Log) ReadAll() ([]Event, error) {
	f, err := os.Open(l.path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_SH); err != nil {
		return nil, fmt.Errorf("lock %s: %w", l.path, err)
	}
	defer syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
	return decode(f)
}

// WithSharedLock calls fn while it holds a shared lock on the log.
// Writers wait until fn returns, so fn sees only full events.
func (l *Log) WithSharedLock(fn func() error) error {
	f, err := os.Open(l.path)
	if err != nil {
		return err
	}
	defer f.Close()
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_SH); err != nil {
		return fmt.Errorf("lock %s: %w", l.path, err)
	}
	defer syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
	return fn()
}

// Transact locks the log, reads all the events, and calls fn with them.
// Then it appends the events that fn returns and releases the lock.
// Transact sets the spec version, the ID, the time and the sequence of each
// new event. If fn returns an error, Transact writes nothing.
// If there is no file, Transact makes it.
func (l *Log) Transact(fn func(events []Event) ([]Event, error)) ([]Event, error) {
	f, err := os.OpenFile(l.path, os.O_RDWR|os.O_APPEND|os.O_CREATE, 0o644)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		return nil, fmt.Errorf("lock %s: %w", l.path, err)
	}
	defer syscall.Flock(int(f.Fd()), syscall.LOCK_UN)

	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}
	events, err := decode(f)
	if err != nil {
		return nil, err
	}
	added, err := fn(events)
	if err != nil || len(added) == 0 {
		return nil, err
	}

	var buf bytes.Buffer
	now := l.Now().UTC()
	for i := range added {
		e := &added[i]
		e.SpecVersion = SpecVersion
		e.ID = newID()
		e.Time = now
		e.Sequence = FormatSeq(len(events) + i + 1)
		line, err := json.Marshal(e)
		if err != nil {
			return nil, err
		}
		buf.Write(line)
		buf.WriteByte('\n')
	}
	// One write for all the events, so that a crash cannot keep half a batch.
	if _, err := f.Write(buf.Bytes()); err != nil {
		return nil, err
	}
	if err := f.Sync(); err != nil {
		return nil, err
	}
	return added, nil
}

// Replace locks the log and calls fn with the full content of the file.
// Then it replaces the content with the result of fn. The result must be a
// correct log, with no gaps in its sequence. If there is no file, Replace
// makes it.
func (l *Log) Replace(fn func(current []byte) ([]byte, error)) error {
	f, err := os.OpenFile(l.path, os.O_RDWR|os.O_CREATE, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		return fmt.Errorf("lock %s: %w", l.path, err)
	}
	defer syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
	current, err := io.ReadAll(f)
	if err != nil {
		return err
	}
	next, err := fn(current)
	if err != nil {
		return err
	}
	if bytes.Equal(next, current) {
		return nil
	}
	if _, err := decode(bytes.NewReader(next)); err != nil {
		return fmt.Errorf("the new content is not a valid log: %w", err)
	}
	if err := f.Truncate(0); err != nil {
		return err
	}
	if _, err := f.WriteAt(next, 0); err != nil {
		return err
	}
	return f.Sync()
}

// FormatSeq returns the sequence string for the number n.
func FormatSeq(n int) string {
	return fmt.Sprintf("%010d", n)
}

// ErrPartialLine means that the log ends in a line without a newline.
// A writer that stopped during a write can cause it.
var ErrPartialLine = errors.New("the log ends in a partial line")

func decode(r io.Reader) ([]Event, error) {
	var events []Event
	br := bufio.NewReader(r)
	for n := 1; ; n++ {
		line, err := br.ReadBytes('\n')
		if len(line) > 0 && line[len(line)-1] != '\n' {
			return nil, fmt.Errorf("line %d: %w", n, ErrPartialLine)
		}
		if len(bytes.TrimSpace(line)) > 0 {
			var e Event
			if uerr := json.Unmarshal(line, &e); uerr != nil {
				return nil, fmt.Errorf("line %d: %w", n, uerr)
			}
			if e.Sequence != FormatSeq(len(events)+1) {
				return nil, fmt.Errorf("line %d: sequence %q, expected %q: the log is not contiguous", n, e.Sequence, FormatSeq(len(events)+1))
			}
			events = append(events, e)
		}
		if err == io.EOF {
			return events, nil
		}
		if err != nil {
			return nil, err
		}
	}
}

func newID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}
