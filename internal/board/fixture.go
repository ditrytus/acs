package board

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/ditrytus/acs/internal/eventlog"
	"github.com/ditrytus/acs/internal/version"
)

// allowLiveBoardEnv is the environment variable that lets a development
// build write to a project whose acs.yaml does not carry [Config.Fixture],
// for a proof the developer chooses to run against a live board.
const allowLiveBoardEnv = "ACS_ALLOW_LIVE_BOARD"

// ErrLiveBoard means that a development build refused to write to a
// project that is not a fixture. See [Project.checkLiveBoard].
var ErrLiveBoard = errors.New("a development build refuses to write to a board that is not a fixture")

// checkLiveBoard refuses a write from a development build ([version.Build]
// other than [version.Release]) against a project whose acs.yaml does not
// carry `fixture: true` ([Config.Fixture]), unless [allowLiveBoardEnv] is
// "1". A binary a developer builds in a worktree, with `make build`, `go
// build` or `go run`, can otherwise write to any board that ACS_BOARD or
// -C names, including a live one its own shell inherits by accident. A
// release build, `make install`, ignores this.
//
// [Project.transact] and [Project.transactTimeout] call checkLiveBoard
// before they take the log's lock, so a read, which never reaches either,
// is unaffected. [Project.Checkpoint], [Project.PushCheckpoint],
// [Project.Restore] and [Project.Repair], which change a ref, the remote or
// the log without a transaction, call it too. [CheckInit] calls it before
// the first file of a project. The cleanup of stale records that `acs check`
// does follows the same guard ([Project.KeepsStaleRecords]).
func (p *Project) checkLiveBoard() error {
	if version.Build == version.Release || p.Config.Fixture || os.Getenv(allowLiveBoardEnv) == "1" {
		return nil
	}
	return fmt.Errorf(`%w: %s; add "fixture: true" to it, or set %s=1 for this one command`,
		ErrLiveBoard, filepath.Join(p.Root, ConfigFile), allowLiveBoardEnv)
}

// KeepsStaleRecords reports whether [Project.PruneWaitRecords] and
// [Project.PruneSessionRecords] leave each stale record in place: the case
// of a development build on a board that is not a fixture, the same case in
// which a write to the log is refused.
func (p *Project) KeepsStaleRecords() bool {
	return p.checkLiveBoard() != nil
}

// fixtureNowEnv is the environment variable that sets the time of the events
// that a development build writes to a fixture project: an RFC 3339 time. A
// scenario uses it to give a log events on chosen days without waiting.
const fixtureNowEnv = "ACS_FIXTURE_NOW"

// fixtureClock returns the clock that [fixtureNowEnv] names, or nil when the
// build is a release build, the project is not a fixture, or the variable is
// unset or not an RFC 3339 time.
func fixtureClock(cfg Config) func() time.Time {
	if version.Build == version.Release || !cfg.Fixture {
		return nil
	}
	t, err := time.Parse(time.RFC3339, os.Getenv(fixtureNowEnv))
	if err != nil {
		return nil
	}
	return func() time.Time { return t }
}

// waitAheadEnv is the environment variable that names a file that holds a
// duration, by which the clock of [Project.Wait] runs ahead in a development
// build on a fixture project. A scenario writes the file while a wait runs, so
// that a time limit of minutes passes at once.
const waitAheadEnv = "ACS_FIXTURE_WAIT_AHEAD"

// waitClock returns the clock of [Project.Wait]: [time.Now], or the clock that
// [waitAheadEnv] moves ahead. A file that is absent or holds no duration moves
// it by nothing.
func (p *Project) waitClock() func() time.Time {
	path := os.Getenv(waitAheadEnv)
	if path == "" || version.Build == version.Release || !p.Config.Fixture {
		return time.Now
	}
	return func() time.Time {
		text, _ := os.ReadFile(path)
		ahead, _ := time.ParseDuration(strings.TrimSpace(string(text)))
		return time.Now().Add(ahead)
	}
}

// waitTraceEnv is the environment variable that names a file to which a
// development build on a fixture project appends one line in each turn of
// [Project.Wait]: the number of reads of the whole log that the process has
// made so far ([eventlog.Decodes]). A scenario uses it to see from outside
// whether a turn read the whole log.
const waitTraceEnv = "ACS_FIXTURE_WAIT_TRACE"

func (p *Project) traceWaitTurn() {
	p.traceLine(waitTraceEnv, strconv.FormatInt(eventlog.Decodes(), 10))
}

// traceLine appends line as one line to the file that the variable env names. It
// does nothing in a release build, on a project that is not a fixture, or with
// the variable unset.
func (p *Project) traceLine(env, line string) {
	path := os.Getenv(env)
	if path == "" || version.Build == version.Release || !p.Config.Fixture {
		return
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	_, _ = fmt.Fprintln(f, line)
}

// commandTraceEnv is the environment variable that names a file to which a
// development build on a fixture project appends one line at the end of each
// command of acs that does not run for a long time: the name of the command,
// the events that the process decoded, the reads of a whole log and the asks
// for the raw events of a state. A scenario uses it to see from outside what a
// command read.
const commandTraceEnv = "ACS_FIXTURE_COMMAND_TRACE"

// TraceCommandReads appends what the process read for the command name to the
// file that [commandTraceEnv] names. It does nothing in a release build, on a
// project that is not a fixture, or with the variable unset.
func (p *Project) TraceCommandReads(name string) {
	p.traceLine(commandTraceEnv, fmt.Sprintf("%s read=%d decodes=%d asks=%d", name, eventlog.EventsDecoded(), eventlog.Decodes(), EventAsks()))
}

// eventAsksEnv is the environment variable that names a file to which a
// development build on a fixture project appends one line when
// [Project.TraceEventAsks] runs: how many times code in the process asked for
// the raw events of a state or a task ([EventAsks]). A scenario uses it to see
// from outside whether a command needed the raw events.
const eventAsksEnv = "ACS_FIXTURE_EVENT_ASKS"

// TraceEventAsks appends the count of [EventAsks] to the file that
// [eventAsksEnv] names. It does nothing in a release build, on a project that
// is not a fixture, or with the variable unset.
func (p *Project) TraceEventAsks() { p.traceLine(eventAsksEnv, strconv.FormatInt(EventAsks(), 10)) }

// readerAsksEnv is the environment variable that names a file to which a
// development build on a fixture project appends one line for each render of
// the board file and one for the notices of a command: how many times the
// render, or the notices, asked for raw events ([TraceReaderAsks]).
const readerAsksEnv = "ACS_FIXTURE_READER_ASKS"

// TraceReaderAsks appends the number of times code asked for raw events since
// before, a value of [EventAsks], to the file that [readerAsksEnv] names. It
// does nothing in a release build, on a project that is not a fixture, or with
// the variable unset.
func (p *Project) TraceReaderAsks(before int64) {
	p.traceLine(readerAsksEnv, strconv.FormatInt(EventAsks()-before, 10))
}

// checkpointValidatedEnv is the environment variable that names a file to which a
// development build on a fixture project appends one line in each checkpoint:
// the number of events that the checkpoint validated ([CheckpointResult.Validated]).
// A scenario uses it to see from outside whether a checkpoint read the whole
// log.
const checkpointValidatedEnv = "ACS_FIXTURE_CHECKPOINT_VALIDATED"

// hookTraceEnv is the environment variable that names a file to which a
// development build on a fixture project appends one line at the end of each
// [Hook] that reached the log: the events that the process decoded, the reads
// of a whole log and the asks for the raw events of a state. A scenario uses it
// to see from outside what a hook read.
const hookTraceEnv = "ACS_FIXTURE_HOOK_TRACE"

func (p *Project) traceHook() {
	p.traceLine(hookTraceEnv, fmt.Sprintf("read=%d decodes=%d asks=%d", eventlog.EventsDecoded(), eventlog.Decodes(), EventAsks()))
}
