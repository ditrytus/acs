package otel

import (
	"bytes"
	"encoding/json"
	"sort"
	"time"

	"go.opentelemetry.io/otel/attribute"

	"github.com/ditrytus/acs/internal/board"
	"github.com/ditrytus/acs/internal/eventlog"
)

// A LogRecord is one event of a task, sent as an OTLP log record in the
// trace of the task.
type LogRecord struct {
	TraceID [16]byte
	// SpanID is the span the event falls in.
	SpanID [8]byte
	// Seq is the sequence of the event. The exporter sends a record once
	// the cursor is below it.
	Seq   int
	Time  time.Time
	Body  string
	Attrs []attribute.KeyValue
}

func newLogRecord(e eventlog.Event, trace [16]byte, span [8]byte) LogRecord {
	attrs := []attribute.KeyValue{
		attribute.Int("acs.event.seq", e.Seq()),
		attribute.String("acs.event.type", e.ShortType()),
		attribute.String("acs.actor", e.Actor),
		attribute.String("acs.task.id", e.Subject),
	}
	taken := map[string]bool{}
	for _, a := range attrs {
		taken[string(a.Key)] = true
	}
	for _, a := range flatten(e.Data) {
		if !taken[string(a.Key)] {
			attrs = append(attrs, a)
		}
	}
	return LogRecord{TraceID: trace, SpanID: span, Seq: e.Seq(), Time: e.Time, Body: e.ShortType(), Attrs: attrs}
}

// flatten turns the JSON data of an event into attributes named acs.<path>,
// the keys of nested objects joined with dots in sorted order. A list
// becomes one attribute holding its JSON text.
func flatten(data json.RawMessage) []attribute.KeyValue {
	if len(data) == 0 {
		return nil
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil
	}
	var out []attribute.KeyValue
	flattenValue("acs", v, &out)
	return out
}

func flattenValue(key string, v any, out *[]attribute.KeyValue) {
	switch x := v.(type) {
	case map[string]any:
		keys := make([]string, 0, len(x))
		for k := range x {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			flattenValue(key+"."+k, x[k], out)
		}
	case string:
		*out = append(*out, attribute.String(key, x))
	case bool:
		*out = append(*out, attribute.Bool(key, x))
	case json.Number:
		if n, err := x.Int64(); err == nil {
			*out = append(*out, attribute.Int64(key, n))
		} else if f, err := x.Float64(); err == nil {
			*out = append(*out, attribute.Float64(key, f))
		}
	case nil:
	default:
		b, _ := json.Marshal(x)
		*out = append(*out, attribute.String(key, string(b)))
	}
}

// spanBefore returns the span an event falls in when the event ends it, so
// that only the state before the event can name it.
func (t *taskTrace) spanBefore(e eventlog.Event) ([8]byte, bool) {
	switch e.ShortType() {
	case board.TypeTaskAnswered:
		if t.interrupt != nil {
			return t.interrupt.id, true
		}
		if w := t.waits[t.asked]; w != nil {
			return w.id, true
		}
	case board.TypeItemClosed:
		var d board.ItemClosed
		if e.DecodeData(&d) == nil && t.waits[d.Item] != nil {
			return t.waits[d.Item].id, true
		}
	case board.TypeSessionEnded, board.TypeSessionStopped, board.TypeSessionPromptQueued, board.TypeSessionWaiting:
		var d struct {
			SessionID string `json:"session_id"`
		}
		_ = e.DecodeData(&d)
		if s := t.openSession(e.Actor, d.SessionID); s != nil {
			return s.innermost(), true
		}
	case board.TypeSessionClosed:
		var d board.SessionClosed
		_ = e.DecodeData(&d)
		for _, s := range t.sessions {
			if s.backend == d.Backend && s.ref == d.Ref {
				return s.innermost(), true
			}
		}
	}
	return [8]byte{}, false
}

// spanAfter returns the span an event falls in once the task has folded it.
func (t *taskTrace) spanAfter(e eventlog.Event) [8]byte {
	switch e.ShortType() {
	case board.TypeSessionSpawned:
		if n := len(t.sessions); n > 0 && !t.closed {
			return t.sessions[n-1].id
		}
	case board.TypeSessionStarted:
		var d board.SessionStarted
		_ = e.DecodeData(&d)
		if s := t.openSession(e.Actor, d.SessionID); s != nil {
			return s.innermost()
		}
	case board.TypeSessionCommandRefused:
		var d board.SessionCommandRefused
		_ = e.DecodeData(&d)
		if s := t.openSession(e.Actor, d.SessionID); s != nil {
			return s.innermost()
		}
	case board.TypeSessionTurnStarted:
		var d board.SessionTurnStarted
		_ = e.DecodeData(&d)
		if s := t.openSession(e.Actor, d.SessionID); s != nil {
			return s.innermost()
		}
	case board.TypeTaskAsked, board.TypeItemOpened:
		if w := t.waits[e.Seq()]; w != nil {
			return w.id
		}
		if t.interrupt != nil && e.ShortType() == board.TypeTaskAsked {
			return t.interrupt.id
		}
	}
	if t.stay != nil {
		return t.stay.id
	}
	return t.rootID
}

// innermost is the open turn of s, else s itself.
func (s *session) innermost() [8]byte {
	if s.turn != nil {
		return s.turn.id
	}
	return s.id
}
