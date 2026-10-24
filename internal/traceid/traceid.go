// Package traceid derives the OpenTelemetry trace and span IDs of a task. The
// trace ID comes from the project name and the task ID. A span ID comes from
// the trace ID, the kind of the span, and a number: the sequence of the log
// event that opened the span, or, for a stay, its ordinal. The exporter
// (package otel) and the session launcher (package board) both use it, so the
// IDs they write cannot differ.
package traceid

import (
	"crypto/sha256"
	"encoding/binary"
)

// Span kinds, as they enter the hash of a span ID.
const (
	KindRoot      = "root"
	KindStay      = "stay"
	KindInterrupt = "interrupt"
	KindSession   = "session"
	KindTurn      = "turn"
)

// Trace returns the trace ID of a task of the project called project.
func Trace(project, task string) [16]byte {
	sum := sha256.Sum256([]byte(project + "/" + task))
	return [16]byte(sum[:16])
}

// Span returns the ID of the span of the given kind and number n in trace. For
// a stay, n is its ordinal; for every other kind, n is the sequence of the log
// event that opened the span.
func Span(trace [16]byte, kind string, n int) [8]byte {
	h := sha256.New()
	h.Write(trace[:])
	h.Write([]byte(kind))
	_ = binary.Write(h, binary.BigEndian, int64(n))
	return [8]byte(h.Sum(nil)[:8])
}

// StayParent returns the trace ID of a task and the span ID of its stay
// number ordinal, counted from 1: the parent of a session that is spawned in
// that stay. A stay is counted, not keyed by the sequence of the event that
// opened it, because a launcher is written before the move into the stay is
// logged.
func StayParent(project, task string, ordinal int) (trace [16]byte, span [8]byte) {
	trace = Trace(project, task)
	return trace, Span(trace, KindStay, ordinal)
}
