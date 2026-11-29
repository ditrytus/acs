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
	Workflow string          `json:"workflow,omitempty"`
	Data     json.RawMessage `json:"data,omitempty"`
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
	f, err := l.open()
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_SH); err != nil {
		return nil, fmt.Errorf("lock %s: %w", l.path, err)
	}
	defer func() { _ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN) }()
	return decode(f)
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
// that must not wait forever, such as a hook, uses [Log.TransactTimeout].
func (l *Log) Transact(fn func(events []Event) ([]Event, error)) ([]Event, error) {
	return l.transact(0, fn, Observer{})
}

// ErrLockTimeout means that a writer could not get the log's exclusive lock
// within the time that [Log.TransactTimeout] gave it. Something else is
// holding the lock, most likely a slow writer elsewhere.
var ErrLockTimeout = errors.New("timed out waiting for the log lock")

// TransactTimeout behaves like [Log.Transact], except that it gives up and
// returns [ErrLockTimeout] if it cannot get the log's exclusive lock within
// timeout, instead of waiting for as long as it takes. A hook must never
// hang the session that runs it because a different writer is slow.
func (l *Log) TransactTimeout(timeout time.Duration, fn func(events []Event) ([]Event, error)) ([]Event, error) {
	return l.transact(timeout, fn, Observer{})
}

// An Observer follows one write of [Log.TransactObserved]. The log calls
// each function that is set while it holds the exclusive lock.
type Observer struct {
	// Stamped gets the new events as the log will hold them, before the
	// write. If it returns an error, the log writes nothing.
	Stamped func(added []Event) error
	// Done gets the version of the file after a successful transaction,
	// also one that appended nothing.
	Done func(v Version)
}

// TransactObserved behaves like [Log.TransactTimeout], and tells o about the
// write. A timeout of zero or less waits with no limit.
func (l *Log) TransactObserved(timeout time.Duration, fn func(events []Event) ([]Event, error), o Observer) ([]Event, error) {
	return l.transact(timeout, fn, o)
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
// waits with no limit.
func (l *Log) transact(timeout time.Duration, fn func(events []Event) ([]Event, error), o Observer) ([]Event, error) {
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

	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}
	events, err := decode(f)
	if err != nil {
		return nil, err
	}
	added, err := fn(events)
	if err != nil {
		return nil, err
	}
	if len(added) == 0 {
		done(f, o)
		return nil, nil
	}

	var buf bytes.Buffer
	now := l.Now().UTC().Round(0)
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
	return added, nil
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

// decodes counts the calls of decode. It belongs to the process and not to
// one [Log], because one command can open the same log more than one time.
var decodes atomic.Int64

// Decodes returns the number of times that this process decoded a whole log.
// Tests use it to count the reads of one command.
func Decodes() int64 { return decodes.Load() }

func decode(r io.Reader) ([]Event, error) {
	decodes.Add(1)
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
