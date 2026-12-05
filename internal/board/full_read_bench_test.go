package board

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/ditrytus/acs/internal/eventlog"
)

// BenchmarkFullRead reads and folds a whole log, as each command that needs
// the state does. BENCH_LOG names the log to read; the default is a made log
// of notes and session turns.
func BenchmarkFullRead(b *testing.B) {
	path := os.Getenv("BENCH_LOG")
	if path == "" {
		path = benchLog(b, 5000)
	}
	log := eventlog.Open(path)
	b.ReportAllocs()
	for b.Loop() {
		events, err := log.ReadAll()
		if err != nil {
			b.Fatal(err)
		}
		if _, err := Fold(events); err != nil {
			b.Fatal(err)
		}
	}
}

// benchLog makes a log of one task with the given number of rounds, each a
// turn, a stop and a note.
func benchLog(b *testing.B, turns int) string {
	path := filepath.Join(b.TempDir(), "BOARD.log")
	log := eventlog.Open(path)
	if err := log.Create(); err != nil {
		b.Fatal(err)
	}
	var events []eventlog.Event
	add := func(typ string, data any) {
		e, err := eventlog.New(typ, "T-1", data)
		if err != nil {
			b.Fatal(err)
		}
		e.Actor, e.ActorSession = "developer", "s"
		events = append(events, e)
	}
	add(TypeTaskCreated, TaskCreated{ID: "T-1", Title: "a", Type: "feature", Workflow: "delivery", Status: "new"})
	text := strings.Repeat("a line of a note\n", 20)
	for i := range turns {
		turn := strconv.Itoa(i)
		add(TypeSessionTurnStarted, SessionTurnStarted{SessionID: "s", TurnID: turn, Text: text})
		add(TypeSessionStopped, SessionStopped{SessionID: "s", MessageTail: text})
		add(TypeTaskNoted, TaskNoted{Text: text})
	}
	if _, err := log.Transact(func([]eventlog.Event) ([]eventlog.Event, error) { return events, nil }); err != nil {
		b.Fatal(err)
	}
	return path
}
