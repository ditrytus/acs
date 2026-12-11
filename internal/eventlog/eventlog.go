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
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"strconv"
	"sync/atomic"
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
	SpecVersion     string    `json:"specversion"`
	ID              string    `json:"id"`
	Source          string    `json:"source"`
	Type            string    `json:"type"`
	Subject         string    `json:"subject,omitempty"`
	Time            time.Time `json:"time"`
	DataContentType string    `json:"datacontenttype,omitempty"`
	Sequence        string    `json:"sequence"`
	Actor           string    `json:"actor,omitempty"`
	ActorSession    string    `json:"actorsession,omitempty"`
	// Workflow is an extension attribute. A task event carries it when the
	// profile renamed the workflow of the task after the log recorded it:
	// it holds the current name.
	Workflow string `json:"workflow,omitempty"`
	// Data is the data as JSON. Do not change it in an event from a read or a
	// write of a log: [Event.DecodeData] can return the value of the old data.
	Data json.RawMessage `json:"data,omitempty"`

	// kept points to the value of Data in its registered type, or is nil. Do
	// not change Data of an event that has a kept value: [Event.DecodeData]
	// returns the kept value.
	kept any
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

	// eventsRead counts the events that a read or a transaction of this Log
	// decoded.
	eventsRead atomic.Int64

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
	f, err := l.open()
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_SH); err != nil {
		return nil, fmt.Errorf("lock %s: %w", l.path, err)
	}
	defer func() { _ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN) }()
	events, err := decode(f)
	l.countRead(len(events))
	return events, err
}

// EventsRead returns the number of events that the reads and the transactions
// of this Log decoded. Tests use it to count how many events a read looks at.
func (l *Log) EventsRead() int64 { return l.eventsRead.Load() }

// eventsDecoded counts the events that every Log of this process decoded.
var eventsDecoded atomic.Int64

// EventsDecoded returns the number of events that all the logs of this process
// decoded, so that a test or a trace sees the reads of a command that opens
// the log more than once.
func EventsDecoded() int64 { return eventsDecoded.Load() }

// countRead adds n to the events that l, and the process, decoded.
func (l *Log) countRead(n int) {
	l.eventsRead.Add(int64(n))
	eventsDecoded.Add(int64(n))
}

// A Cursor marks the end of the events that a reader has read: the byte
// where the next event starts, the physical line and the number of events
// before it, the last line that was read, and the identity, size and
// modification time of the file when it was read. The zero Cursor is the
// start of the log.
type Cursor struct {
	offset   int64
	lines    int
	count    int
	last     []byte
	device   uint64
	inode    uint64
	size     int64
	modified int64
}

// Count returns the number of events before the cursor.
func (c Cursor) Count() int { return c.count }

// ReadSince returns the events that follow c, and the cursor after them. It
// holds a shared lock while it reads.
//
// ok is false in these cases, and the caller then reads the whole log again
// with the zero Cursor:
//   - The file is a different file, for example after a replacement.
//   - The last line that c read is not at its place: the file ends before it,
//     an older line changed its length, or that line changed.
//   - The size is the size at the last read, and the modification time is
//     different, as after an edit in place.
//
// One change is not seen: older lines are edited with no change in their total
// length, and events are added before the next read. The reader then keeps the
// old text of those lines until it reads the whole log again.
func (l *Log) ReadSince(c Cursor) (events []Event, next Cursor, ok bool, err error) {
	f, err := l.open()
	if err != nil {
		return nil, Cursor{}, false, err
	}
	defer f.Close()
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_SH); err != nil {
		return nil, Cursor{}, false, fmt.Errorf("lock %s: %w", l.path, err)
	}
	defer func() { _ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN) }()
	info, err := f.Stat()
	if err != nil {
		return nil, Cursor{}, false, err
	}
	stamp := c
	stamp.size, stamp.modified = info.Size(), info.ModTime().UnixNano()
	if st, isStat := info.Sys().(*syscall.Stat_t); isStat {
		stamp.device, stamp.inode = uint64(st.Dev), st.Ino //nolint:unconvert // the type of Dev differs by platform
	}
	if c.offset > 0 {
		if stamp.device != c.device || stamp.inode != c.inode ||
			stamp.size == c.size && stamp.modified != c.modified {
			return nil, Cursor{}, false, nil
		}
		// A file that ends before c.offset makes the ReadAt below fail.
		before := make([]byte, len(c.last))
		if _, err := f.ReadAt(before, c.offset-int64(len(c.last))); err != nil || !bytes.Equal(before, c.last) {
			return nil, Cursor{}, false, nil
		}
		if _, err := f.Seek(c.offset, io.SeekStart); err != nil {
			return nil, Cursor{}, false, err
		}
	}
	if c.offset == 0 {
		decodes.Add(1)
	}
	events, end, lines, last, err := decodeFrom(f, c.count, c.lines)
	if err != nil {
		return nil, Cursor{}, false, err
	}
	l.countRead(len(events))
	next = stamp
	if len(events) > 0 {
		next.offset, next.lines, next.count, next.last = c.offset+end, lines, c.count+len(events), last
	}
	return events, next, true, nil
}

// A Cover says which part of a log a saved state holds: the byte where the
// next event starts, the number of events and of physical lines before that
// byte, and the length and the SHA-256 of the last line before it. The zero
// Cover is the start of the log.
type Cover struct {
	Offset  int64
	Count   int
	Lines   int
	LastLen int
	LastSum [sha256.Size]byte
}

// ReadFrom returns the events that follow c, and the cover after them. It holds
// a shared lock while it reads, and decodes only the bytes after c.
//
// ok is false when the log does not hold c: the file ends before c.Offset, or
// the line that ends at c.Offset has another length or another hash. The
// caller then reads the whole log. A change to an older line that keeps the
// last covered line as it was is not seen.
func (l *Log) ReadFrom(c Cover) (events []Event, next Cover, ok bool, err error) {
	f, err := l.open()
	if err != nil {
		return nil, Cover{}, false, err
	}
	defer f.Close()
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_SH); err != nil {
		return nil, Cover{}, false, fmt.Errorf("lock %s: %w", l.path, err)
	}
	defer func() { _ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN) }()
	if c.Offset > 0 {
		if holds, err := coverHeld(f, c); err != nil || !holds {
			return nil, Cover{}, false, err
		}
		if _, err := f.Seek(c.Offset, io.SeekStart); err != nil {
			return nil, Cover{}, false, err
		}
	} else {
		c = Cover{}
		decodes.Add(1)
	}
	events, end, lines, last, err := decodeFrom(f, c.Count, c.Lines)
	if err != nil {
		return nil, Cover{}, false, err
	}
	l.countRead(len(events))
	next = c
	if len(events) > 0 {
		next = Cover{Offset: c.Offset + end, Count: c.Count + len(events), Lines: lines, LastLen: len(last), LastSum: sha256.Sum256(last)}
	}
	return events, next, true, nil
}

// ErrCoverLost is the error of [Log.ReadCovered] for a log that does not hold
// the cover: the log was cut, or the last covered line is another line.
var ErrCoverLost = errors.New("the log does not hold the part that the saved state covers")

// ReadCovered returns the events that c covers, the first c.Count events of the
// log, after it checks under a shared lock that the log still holds c. It
// decodes the log from its start, and counts one decode of a whole log. The
// error wraps [ErrCoverLost] when the log does not hold c.
func (l *Log) ReadCovered(c Cover) ([]Event, error) {
	return l.readCovered(c, false)
}

// ReadCoveredLocked is [Log.ReadCovered] for a caller that holds the lock of the log,
// as the function of a transaction does. It takes no lock of its own, because
// that lock would wait for the caller's.
func (l *Log) ReadCoveredLocked(c Cover) ([]Event, error) {
	return l.readCovered(c, true)
}

func (l *Log) readCovered(c Cover, locked bool) ([]Event, error) {
	if c.Count == 0 && c.Offset == 0 {
		return nil, nil
	}
	f, err := l.open()
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if !locked {
		if err := syscall.Flock(int(f.Fd()), syscall.LOCK_SH); err != nil {
			return nil, fmt.Errorf("lock %s: %w", l.path, err)
		}
		defer func() { _ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN) }()
	}
	holds, err := coverHeld(f, c)
	if err != nil {
		return nil, err
	}
	if !holds {
		return nil, fmt.Errorf("%w: %s", ErrCoverLost, l.path)
	}
	events, err := decode(io.NewSectionReader(f, 0, c.Offset))
	if err != nil {
		return nil, err
	}
	l.countRead(len(events))
	if len(events) != c.Count {
		return nil, fmt.Errorf("%w: %s holds %d events before byte %d, the state counts %d", ErrCoverLost, l.path, len(events), c.Offset, c.Count)
	}
	return events, nil
}

// ReadSubject returns the events that c covers whose subject is subject, in
// log order, after it checks under a shared lock that the log still holds c.
// The empty subject names the events with no subject. It skips each line whose
// members before the data show another subject, as the log writes them, and
// parses every other line. It thus does not validate the lines that it skips,
// takes the data of each for its last member, and does not count as a decode of
// the log ([Decodes]). The error wraps [ErrCoverLost] when
// the log does not hold c.
func (l *Log) ReadSubject(c Cover, subject string) ([]Event, error) {
	return l.readSubject(c, subject, false)
}

// ReadSubjectLocked is [Log.ReadSubject] for a caller that holds the lock of
// the log, as the function of a transaction does. It takes no lock of its own,
// because that lock would wait for the caller's.
func (l *Log) ReadSubjectLocked(c Cover, subject string) ([]Event, error) {
	return l.readSubject(c, subject, true)
}

func (l *Log) readSubject(c Cover, subject string, locked bool) ([]Event, error) {
	if c.Count == 0 && c.Offset == 0 {
		return nil, nil
	}
	f, err := l.open()
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if !locked {
		if err := syscall.Flock(int(f.Fd()), syscall.LOCK_SH); err != nil {
			return nil, fmt.Errorf("lock %s: %w", l.path, err)
		}
		defer func() { _ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN) }()
	}
	holds, err := coverHeld(f, c)
	if err != nil {
		return nil, err
	}
	if !holds {
		return nil, fmt.Errorf("%w: %s", ErrCoverLost, l.path)
	}
	data := make([]byte, c.Offset)
	if _, err := f.ReadAt(data, 0); err != nil {
		return nil, fmt.Errorf("read %s: %w", l.path, err)
	}
	var events []Event
	lines, count := 0, 0
	for len(data) > 0 {
		end := bytes.IndexByte(data, '\n')
		if end < 0 {
			return nil, fmt.Errorf("line %d: %w", lines+1, ErrPartialLine)
		}
		line := data[:end+1]
		data = data[end+1:]
		lines++
		if len(bytes.TrimSpace(line)) == 0 {
			continue
		}
		count++
		if namesAnotherSubject(line, subject) {
			continue
		}
		e, err := parseLine(line)
		if err != nil {
			return nil, fmt.Errorf("line %d: %w", lines, err)
		}
		l.countRead(1)
		if e.Subject == subject {
			events = append(events, e)
		}
	}
	if count != c.Count {
		return nil, fmt.Errorf("%w: %s holds %d events before byte %d, the state counts %d", ErrCoverLost, l.path, count, c.Offset, c.Count)
	}
	return events, nil
}

// ReadTail returns the last n events that c covers, in log order, after it
// checks under a shared lock that the log still holds c. It reads backward
// from c.Offset and decodes only those events, fewer than n when c covers
// fewer. The error wraps [ErrCoverLost] when the log does not hold c, or when
// the last line that c covers is not the event that c counts last.
func (l *Log) ReadTail(c Cover, n int) ([]Event, error) {
	return l.readTail(c, n, false)
}

// ReadTailLocked is [Log.ReadTail] for a caller that holds the lock of the log,
// as the function of a transaction does. It takes no lock of its own, because
// that lock would wait for the caller's.
func (l *Log) ReadTailLocked(c Cover, n int) ([]Event, error) {
	return l.readTail(c, n, true)
}

func (l *Log) readTail(c Cover, n int, locked bool) ([]Event, error) {
	if n <= 0 || c.Count == 0 && c.Offset == 0 {
		return nil, nil
	}
	f, err := l.open()
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if !locked {
		if err := syscall.Flock(int(f.Fd()), syscall.LOCK_SH); err != nil {
			return nil, fmt.Errorf("lock %s: %w", l.path, err)
		}
		defer func() { _ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN) }()
	}
	holds, err := coverHeld(f, c)
	if err != nil {
		return nil, err
	}
	if !holds {
		return nil, fmt.Errorf("%w: %s", ErrCoverLost, l.path)
	}
	lines, err := lastLines(f, c.Offset, n)
	if err != nil {
		return nil, err
	}
	events := make([]Event, 0, len(lines))
	for _, line := range lines {
		e, err := parseLine(line)
		if err != nil {
			return nil, err
		}
		events = append(events, e)
	}
	l.eventsRead.Add(int64(len(events)))
	if last := events[len(events)-1]; last.Sequence != FormatSeq(c.Count) {
		return nil, fmt.Errorf("%w: %s holds the event %q before byte %d, the state counts %d", ErrCoverLost, l.path, last.Sequence, c.Offset, c.Count)
	}
	return events, nil
}

// lastLines returns the last n lines of f that hold text, among its first end
// bytes, in file order. It reads backward in blocks.
func lastLines(f *os.File, end int64, n int) ([][]byte, error) {
	const block = 64 << 10
	var tail []byte
	pos := end
	var lines [][]byte
	for pos > 0 {
		size := min(int64(block), pos)
		pos -= size
		buf := make([]byte, size, size+int64(len(tail)))
		if _, err := f.ReadAt(buf, pos); err != nil {
			return nil, err
		}
		tail = append(buf, tail...)
		lines = splitLines(tail, pos == 0)
		if len(lines) > n || pos == 0 {
			break
		}
	}
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return lines, nil
}

// splitLines returns the lines of data that hold text, each with its newline.
// Unless whole is true, data may start inside a line: the bytes before the
// first newline are left out.
func splitLines(data []byte, whole bool) [][]byte {
	if !whole {
		i := bytes.IndexByte(data, '\n')
		if i < 0 {
			return nil
		}
		data = data[i+1:]
	}
	var out [][]byte
	for len(data) > 0 {
		i := bytes.IndexByte(data, '\n')
		if i < 0 {
			break
		}
		if line := data[:i+1]; len(bytes.TrimSpace(line)) > 0 {
			out = append(out, line)
		}
		data = data[i+1:]
	}
	return out
}

// HoldsCover reports whether the log still holds c: the line that ends at
// c.Offset has the length and the hash of c, and the sequence number of
// c.Count. It decodes no event. A zero cover is always held.
func (l *Log) HoldsCover(c Cover) (bool, error) {
	if c.Count == 0 && c.Offset == 0 {
		return true, nil
	}
	f, err := l.open()
	if err != nil {
		return false, err
	}
	defer f.Close()
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_SH); err != nil {
		return false, fmt.Errorf("lock %s: %w", l.path, err)
	}
	defer func() { _ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN) }()
	return coverHeld(f, c)
}

// coverHeld reports whether the line of f that ends at c.Offset has the
// length and the hash of c, and is the event whose sequence number is c.Count.
func coverHeld(f *os.File, c Cover) (bool, error) {
	if c.LastLen <= 0 || int64(c.LastLen) > c.Offset {
		return false, nil
	}
	line := make([]byte, c.LastLen)
	if _, err := f.ReadAt(line, c.Offset-int64(c.LastLen)); err != nil {
		if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
			return false, nil
		}
		return false, err
	}
	if line[len(line)-1] != '\n' || sha256.Sum256(line) != c.LastSum {
		return false, nil
	}
	if last, err := parseLine(line); err != nil || last.Sequence != FormatSeq(c.Count) {
		return false, nil
	}
	if start := c.Offset - int64(c.LastLen); start > 0 {
		before := make([]byte, 1)
		if _, err := f.ReadAt(before, start-1); err != nil || before[0] != '\n' {
			return false, nil
		}
	}
	return true, nil
}

// WithSharedLock calls fn while it holds a shared lock on the log.
// Writers wait until fn returns, so fn sees only full events.
func (l *Log) WithSharedLock(fn func() error) error {
	f, err := l.open()
	if err != nil {
		return err
	}
	defer f.Close()
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_SH); err != nil {
		return fmt.Errorf("lock %s: %w", l.path, err)
	}
	defer func() { _ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN) }()
	return fn()
}

// open opens the log file to read it.
func (l *Log) open() (*os.File, error) {
	f, err := os.Open(l.path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("%s: %w", l.path, ErrNoLog)
	}
	return f, err
}

// ErrNoLog means that the log file is not there. Only [Log.Create] and
// [Log.Extend] make the file, so that a write in the wrong directory cannot
// start a different history.
var ErrNoLog = errors.New("the log file is not there")

// Create makes an empty log file if there is no log file.
func (l *Log) Create() error {
	f, err := os.OpenFile(l.path, os.O_WRONLY|os.O_CREATE, 0o644)
	if err != nil {
		return err
	}
	return f.Close()
}

// Transact locks the log, reads all the events, and calls fn with them.
// Then it appends the events that fn returns and releases the lock.
// Transact sets the spec version, the ID, the time and the sequence of each
// new event. If fn returns an error, Transact writes nothing. If the write
// is not successful, Transact removes the part that it wrote.
// If there is no log file, Transact returns [ErrNoLog].
//
// Transact waits as long as it takes to get the exclusive lock. A caller
// that must not wait forever, such as a hook, uses [Log.TransactObserved].
func (l *Log) Transact(fn func(events []Event) ([]Event, error)) ([]Event, error) {
	return l.transact(0, Cover{}, func(events []Event, _ bool) ([]Event, error) { return fn(events) }, Observer{})
}

// ErrLockTimeout means that a writer could not get the log's exclusive lock
// within the time that [Log.TransactObserved] gave it. Something else is
// holding the lock, most likely a slow writer elsewhere.
var ErrLockTimeout = errors.New("timed out waiting for the log lock")

// An Observer follows one write of [Log.TransactObserved]. The log calls
// each function that is set while it holds the exclusive lock.
type Observer struct {
	// Stamped gets the new events as the log will hold them, before the
	// write. If it returns an error, the log writes nothing.
	Stamped func(added []Event) error
	// Done gets the version of the file after a successful transaction,
	// also one that appended nothing.
	Done func(v Version)
	// Covered gets the [Cover] of all the events that the log holds after a
	// successful transaction, also one that appended nothing. It is not
	// called when the file holds anything after its last event, such as a
	// blank line, because a cover that ends there would not name the end of
	// the file.
	Covered func(c Cover)
}

// TransactObserved behaves like [Log.Transact], and tells o about the write.
// With a timeout of more than zero, it gives up and returns [ErrLockTimeout]
// if it cannot get the log's exclusive lock in that time, so that a hook never
// hangs the session that runs it. A timeout of zero or less waits with no
// limit.
func (l *Log) TransactObserved(timeout time.Duration, fn func(events []Event) ([]Event, error), o Observer) ([]Event, error) {
	return l.transact(timeout, Cover{}, func(events []Event, _ bool) ([]Event, error) { return fn(events) }, o)
}

// ErrReadWhole is the error that fn of [Log.TransactFrom] returns when the
// events after the cover do not give it a state. TransactFrom then reads the
// whole log under the same lock, and calls fn again with all the events.
var ErrReadWhole = errors.New("read the whole log")

// TransactFrom behaves like [Log.TransactObserved], but it decodes only the
// events after c when the log holds c. Then fn gets those events and true. The
// new events get the sequence numbers that follow the whole log, and o gets
// the cover of the whole log.
//
// When the log does not hold c, or the bytes after c are not whole lines of
// events that continue the count of c, TransactFrom reads the whole log, and fn
// gets all the events and false. The zero cover is never held. The checks run
// under the exclusive lock, so no writer changes the log between them and the
// append. When fn returns [ErrReadWhole] for the events after c, the whole log
// is read in the same transaction and fn is called again. fn holds the lock: it
// must not read the log through another descriptor.
func (l *Log) TransactFrom(timeout time.Duration, c Cover, fn func(events []Event, fromCover bool) ([]Event, error), o Observer) ([]Event, error) {
	return l.transact(timeout, c, fn, o)
}

// A Version identifies the content of a log file. Two equal versions of one
// log mean that no event was added between them.
type Version struct {
	size, modified int64
}

// Version returns the version of the log file now. It does not lock or read
// the file.
func (l *Log) Version() (Version, error) {
	info, err := os.Stat(l.path)
	if errors.Is(err, fs.ErrNotExist) {
		return Version{}, fmt.Errorf("%s: %w", l.path, ErrNoLog)
	}
	if err != nil {
		return Version{}, err
	}
	return versionOf(info), nil
}

func versionOf(info fs.FileInfo) Version {
	return Version{size: info.Size(), modified: info.ModTime().UnixNano()}
}

// transact implements each exported transaction. A timeout of zero or less
// waits with no limit. It reads only the events after from when the log holds
// from, and the whole log otherwise.
func (l *Log) transact(timeout time.Duration, from Cover, fn func(events []Event, fromCover bool) ([]Event, error), o Observer) ([]Event, error) {
	f, err := os.OpenFile(l.path, os.O_RDWR|os.O_APPEND, 0)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("%s: %w", l.path, ErrNoLog)
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if err := l.lockExclusive(f, timeout); err != nil {
		return nil, err
	}
	defer func() { _ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN) }()

	events, now, fromCover, err := l.readUnderLock(f, from)
	if err != nil {
		return nil, err
	}
	added, err := fn(events, fromCover)
	if errors.Is(err, ErrReadWhole) && fromCover {
		if events, now, err = l.readWhole(f); err != nil {
			return nil, err
		}
		added, err = fn(events, false)
	}
	if err != nil {
		return nil, err
	}
	if len(added) == 0 {
		done(f, o)
		covered(f, o, now)
		return nil, nil
	}

	var buf bytes.Buffer
	var lastLine []byte
	// Round(0) drops the monotonic clock reading, so that the time of an
	// event here equals the time that a later read decodes.
	stamp := l.Now().UTC().Round(0)
	for i := range added {
		e := &added[i]
		e.SpecVersion = SpecVersion
		e.ID = newID()
		e.Time = stamp
		e.Sequence = FormatSeq(now.Count + i + 1)
		line, err := json.Marshal(e)
		if err != nil {
			return nil, err
		}
		line = append(line, '\n')
		buf.Write(line)
		lastLine = line
		// The caller gets the same event as a read of this line gives.
		e.keep()
	}
	if o.Stamped != nil {
		if err := o.Stamped(added); err != nil {
			return nil, err
		}
	}
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	// One write for all the events, so that a crash cannot keep half a batch.
	// A write that stops part of the way leaves a partial line, which makes
	// the log unreadable, so the partial write is removed.
	if _, err := f.Write(buf.Bytes()); err != nil {
		_ = f.Truncate(info.Size())
		return nil, err
	}
	if err := f.Sync(); err != nil {
		_ = f.Truncate(info.Size())
		return nil, err
	}
	done(f, o)
	if info.Size() == now.Offset {
		covered(f, o, Cover{Offset: now.Offset + int64(buf.Len()), Count: now.Count + len(added), Lines: now.Lines + len(added), LastLen: len(lastLine), LastSum: sha256.Sum256(lastLine)})
	}
	return added, nil
}

// readUnderLock reads the events that a transaction of f shows to its caller,
// and returns them with the cover of the log up to the end of the last of them.
// With a cover that f holds, those are the events after the cover and fromCover
// is true; if reading them fails, or they do not continue the count of the
// cover, it reads the whole log. The caller holds the exclusive lock.
func (l *Log) readUnderLock(f *os.File, from Cover) (events []Event, now Cover, fromCover bool, err error) {
	if from.Offset > 0 {
		if held, herr := coverHeld(f, from); herr == nil && held {
			if _, serr := f.Seek(from.Offset, io.SeekStart); serr == nil {
				tail, end, lines, last, derr := decodeFrom(f, from.Count, from.Lines)
				if derr == nil {
					l.countRead(len(tail))
					now = from
					if len(tail) > 0 {
						now = Cover{Offset: from.Offset + end, Count: from.Count + len(tail), Lines: lines, LastLen: len(last), LastSum: sha256.Sum256(last)}
					}
					return tail, now, true, nil
				}
			}
		}
	}
	events, now, err = l.readWhole(f)
	return events, now, false, err
}

// readWhole decodes the whole log in f, and returns the events with the cover
// of the log up to the end of the last of them.
func (l *Log) readWhole(f *os.File) ([]Event, Cover, error) {
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return nil, Cover{}, err
	}
	decodes.Add(1)
	events, end, lines, last, err := decodeFrom(f, 0, 0)
	if err != nil {
		return nil, Cover{}, err
	}
	l.countRead(len(events))
	return events, Cover{Offset: end, Count: len(events), Lines: lines, LastLen: len(last), LastSum: sha256.Sum256(last)}, nil
}

// covered gives o the cover that a transaction left, when the file ends where
// the cover does.
func covered(f *os.File, o Observer, c Cover) {
	if o.Covered == nil {
		return
	}
	if info, err := f.Stat(); err == nil && info.Size() == c.Offset {
		o.Covered(c)
	}
}

// done gives o the version of f. With no version, o learns nothing, and the
// caller reads the log again.
func done(f *os.File, o Observer) {
	if o.Done == nil {
		return
	}
	if info, err := f.Stat(); err == nil {
		o.Done(versionOf(info))
	}
}

// lockRetryInterval is how often [Log.lockExclusive] retries a non-blocking
// lock attempt while it waits for a timeout.
const lockRetryInterval = 20 * time.Millisecond

// lockExclusive takes the exclusive lock on f. A timeout of zero or less
// waits with no limit, like a plain [syscall.LOCK_EX]. A positive timeout
// polls a non-blocking lock attempt instead, so that it can give up with
// [ErrLockTimeout] instead of waiting forever.
func (l *Log) lockExclusive(f *os.File, timeout time.Duration) error {
	if timeout <= 0 {
		if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
			return fmt.Errorf("lock %s: %w", l.path, err)
		}
		return nil
	}
	deadline := time.Now().Add(timeout)
	for {
		err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if err == nil {
			return nil
		}
		if !errors.Is(err, syscall.EWOULDBLOCK) {
			return fmt.Errorf("lock %s: %w", l.path, err)
		}
		if !time.Now().Before(deadline) {
			return fmt.Errorf("lock %s: %w", l.path, ErrLockTimeout)
		}
		time.Sleep(lockRetryInterval)
	}
}

// Extend locks the log and calls fn with the full content of the file.
// The result must start with the current content, and it must be a correct
// log. Extend appends only the new part, so that a crash cannot make the log
// shorter. If there is no log file, Extend makes it.
func (l *Log) Extend(fn func(current []byte) ([]byte, error)) error {
	f, err := os.OpenFile(l.path, os.O_RDWR|os.O_APPEND|os.O_CREATE, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		return fmt.Errorf("lock %s: %w", l.path, err)
	}
	defer func() { _ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN) }()
	current, err := io.ReadAll(f)
	if err != nil {
		return err
	}
	next, err := fn(current)
	if err != nil {
		return err
	}
	if !bytes.HasPrefix(next, current) {
		return errors.New("the new content does not start with the current log")
	}
	if len(next) == len(current) {
		return nil
	}
	if _, err := Validate(next); err != nil {
		return fmt.Errorf("the new content is not a correct log: %w", err)
	}
	if _, err := f.Write(next[len(current):]); err != nil {
		_ = f.Truncate(int64(len(current)))
		return err
	}
	return f.Sync()
}

// Repair removes a partial last line from the log. A writer that stopped
// during a write can leave one. Repair returns the bytes that it removed.
func (l *Log) Repair() ([]byte, error) {
	f, err := os.OpenFile(l.path, os.O_RDWR, 0)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("%s: %w", l.path, ErrNoLog)
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		return nil, fmt.Errorf("lock %s: %w", l.path, err)
	}
	defer func() { _ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN) }()
	data, err := io.ReadAll(f)
	if err != nil {
		return nil, err
	}
	keep := bytes.LastIndexByte(data, '\n') + 1
	if keep == len(data) {
		return nil, nil
	}
	if _, err := Validate(data[:keep]); err != nil {
		return nil, fmt.Errorf("the log has a fault before its last line: %w", err)
	}
	if err := f.Truncate(int64(keep)); err != nil {
		return nil, err
	}
	return data[keep:], f.Sync()
}

// Validate decodes data as a log and returns the number of events in it.
func Validate(data []byte) (int, error) {
	events, err := decode(bytes.NewReader(data))
	return len(events), err
}

// ValidateTail validates data, the lines of a log after its first part, and
// returns the number of events in data. It checks each line of data as
// [Validate] does, and that the sequence goes on from the events of the first
// part. have is the number of events, and lines the number of physical lines,
// of the first part; the two differ when it has blank lines, which
// [CountLines] counts. With
// have and lines both zero, data is the whole log, and the call counts as one
// read of it in [Decodes].
func ValidateTail(data []byte, have, lines int) (int, error) {
	if have == 0 && lines == 0 {
		decodes.Add(1)
	}
	events, _, _, _, err := decodeFrom(bytes.NewReader(data), have, lines)
	return len(events), err
}

// CountLines returns the number of physical lines of data and the number of
// them that are not blank, without parsing them.
func CountLines(data []byte) (lines, events int) {
	for len(data) > 0 {
		i := bytes.IndexByte(data, '\n')
		line := data
		if i >= 0 {
			line, data = data[:i+1], data[i+1:]
		} else {
			data = nil
		}
		lines++
		if len(bytes.TrimSpace(line)) > 0 {
			events++
		}
	}
	return lines, events
}

// LineNumber returns the 1-based physical line, in the log file, that holds
// the seq-th event in log order (1-based, the same number [Event.Seq] gives
// once [Log.ReadAll] returns the event). A blank line, which a hand edit
// can leave behind, is still a physical line but never an event, so the
// two numbers can differ; LineNumber re-reads the file to find the true
// one instead of assuming they match.
func (l *Log) LineNumber(seq int) (int, error) {
	f, err := l.open()
	if err != nil {
		return 0, err
	}
	defer f.Close()
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_SH); err != nil {
		return 0, fmt.Errorf("lock %s: %w", l.path, err)
	}
	defer func() { _ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN) }()

	br := bufio.NewReader(f)
	count := 0
	for n := 1; ; n++ {
		line, err := br.ReadBytes('\n')
		if len(bytes.TrimSpace(line)) > 0 {
			count++
			if count == seq {
				return n, nil
			}
		}
		if err == io.EOF {
			return 0, fmt.Errorf("%s: no event with sequence %d", l.path, seq)
		}
		if err != nil {
			return 0, err
		}
	}
}

// FormatSeq returns the sequence string for the number n.
func FormatSeq(n int) string {
	return fmt.Sprintf("%010d", n)
}

// ErrPartialLine means that the log ends in a line without a newline.
// A writer that stopped during a write can cause it.
var ErrPartialLine = errors.New("the log ends in a partial line")

// decodes counts the reads of the whole log. It belongs to the process and
// not to one [Log], because one command can open the same log more than one
// time.
var decodes atomic.Int64

// Decodes returns the number of times that this process decoded a whole log.
// Tests use it to count the reads of one command.
func Decodes() int64 { return decodes.Load() }

func decode(r io.Reader) ([]Event, error) {
	decodes.Add(1)
	events, _, _, _, err := decodeFrom(r, 0, 0)
	return events, err
}

// decodeFrom decodes the events of r, which starts after the first have
// events and the first lines physical lines of the log, so the sequence of its
// first event is have+1. It returns the events, the number of bytes of r up to
// the end of the last event, the physical line number of that last event, and
// the bytes of its line.
func decodeFrom(r io.Reader, have, lines int) (events []Event, end int64, endLine int, last []byte, err error) {
	br := bufio.NewReader(r)
	var read int64
	for n := lines + 1; ; n++ {
		line, rerr := br.ReadBytes('\n')
		if len(line) > 0 && line[len(line)-1] != '\n' {
			return nil, 0, 0, nil, fmt.Errorf("line %d: %w", n, ErrPartialLine)
		}
		read += int64(len(line))
		if len(bytes.TrimSpace(line)) > 0 {
			e, uerr := parseLine(line)
			if uerr != nil {
				return nil, 0, 0, nil, fmt.Errorf("line %d: %w", n, uerr)
			}
			if e.Sequence != FormatSeq(have+len(events)+1) {
				return nil, 0, 0, nil, fmt.Errorf("line %d: sequence %q, expected %q: the log is not contiguous", n, e.Sequence, FormatSeq(have+len(events)+1))
			}
			events = append(events, e)
			end, endLine, last = read, n, line
		}
		if rerr == io.EOF {
			return events, end, endLine, last, nil
		}
		if rerr != nil {
			return nil, 0, 0, nil, rerr
		}
	}
}

func newID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}
