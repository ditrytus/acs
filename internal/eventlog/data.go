package eventlog

import (
	"bytes"
	"encoding/json"
	"reflect"
	"sync/atomic"
)

// dataTypes makes an empty value for the data of each registered event type.
// The key is the full type. Only [RegisterData] writes the map, before the
// first read.
var dataTypes = map[string]func() any{}

// RegisterData tells the log that the data of each event of the short type t
// is a T. A read then parses that data into a T, and [Event.DecodeData] uses
// that value. Call RegisterData only from an init function.
func RegisterData[T any](t string) {
	dataTypes[TypePrefix+t] = func() any { return new(T) }
}

// dataParses counts the parses of event data in this process.
var dataParses atomic.Int64

// DataParses returns the number of parses of event data into a Go value that
// this process did. A parse by [Event.DecodeData] counts, and so does a parse
// in a read or a write of a log. A copy of a kept value does not count.
func DataParses() int64 { return dataParses.Load() }

// DecodeData decodes the event data into v, which points to a zero value.
//
// A read of the log keeps the data of an event as a value of its registered
// type. If v points to that type, DecodeData copies the value and does not
// parse the data again. The copy is shallow, and all readers of the event share
// the contents of its slices, maps and pointers. Do not change them. A caller
// that keeps one of them in a state that changes must copy it first.
func (e Event) DecodeData(v any) error {
	if len(e.Data) == 0 {
		return nil
	}
	if e.kept != nil {
		from, to := reflect.ValueOf(e.kept), reflect.ValueOf(v)
		if from.Type() == to.Type() && !to.IsNil() {
			to.Elem().Set(from.Elem())
			return nil
		}
	}
	dataParses.Add(1)
	return json.Unmarshal(e.Data, v)
}

// parseLine returns the event of one line of a log.
func parseLine(line []byte) (Event, error) {
	if e, ok := parseTyped(line); ok {
		return e, nil
	}
	var e Event
	err := json.Unmarshal(line, &e)
	return e, err
}

// dataKey starts the data of an event, which is the last member of each line
// that the log writes. A quote in a JSON string has a backslash before it, so
// these bytes are never part of a string.
var dataKey = []byte(`,"data":`)

// parseTyped parses a line as two documents: the members before the data, and
// the data. The data is parsed one time, into its registered type.
//
// ok is false for a line that has a different shape, and for data that does not
// fit the type. [parseLine] then parses the whole line, and gives its error.
func parseTyped(line []byte) (e Event, ok bool) {
	body := bytes.TrimRight(line, " \t\r\n")
	i := bytes.Index(body, dataKey)
	if i < 0 || body[len(body)-1] != '}' {
		return Event{}, false
	}
	// The comma becomes the end of the first document for this parse only. A
	// data member in that document loses to the one after it, as in a parse of
	// the whole line.
	line[i] = '}'
	err := json.Unmarshal(line[:i+1], &e)
	line[i] = ','
	if err != nil {
		return Event{}, false
	}
	e.Data = bytes.TrimSpace(body[i+len(dataKey) : len(body)-1])
	if !e.keep() {
		return Event{}, false
	}
	e.Data = bytes.Clone(e.Data)
	return e, true
}

// keep parses the data of e into the registered type of e, and keeps the value.
// It reports whether e now has a value: not for a type that is not registered,
// and not for data that does not fit the type.
func (e *Event) keep() bool {
	e.kept = nil
	newData := dataTypes[e.Type]
	if newData == nil || len(e.Data) == 0 {
		return false
	}
	value := newData()
	dataParses.Add(1)
	if json.Unmarshal(e.Data, value) != nil {
		return false
	}
	e.kept = value
	return true
}

// subjectKey is the name of the subject member of a line.
var subjectKey = []byte(`"subject"`)

// mayHaveSubject reports whether the event of line can have subject, where
// member is the subject member of that subject as the log writes it. It is
// false only for a line that cannot: one whose members before the data, which
// the log writes last, name another subject or, for a subject that is not
// empty, no subject, and which holds member nowhere. A line of another shape
// can have any subject.
func mayHaveSubject(line []byte, subject string, member []byte) bool {
	i := bytes.Index(line, dataKey)
	if i < 0 || bytes.Contains(line, member) {
		return true
	}
	head := line[:i]
	at := bytes.Index(head, subjectKey)
	if at < 0 {
		return subject == ""
	}
	value, ok := bytes.CutPrefix(head[at+len(subjectKey):], []byte(`:"`))
	if !ok {
		return true
	}
	end := bytes.IndexByte(value, '"')
	return end < 0 || bytes.IndexByte(value[:end], '\\') >= 0
}
