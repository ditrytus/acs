package board

import (
	"errors"
	"fmt"
	"time"

	"github.com/ditrytus/acs/internal/eventlog"
	"github.com/ditrytus/acs/internal/harness"
)

// HookLockTimeout is how long [Hook] waits for the log's exclusive lock
// before it gives up. A hook must never hang the session that runs it.
const HookLockTimeout = 5 * time.Second

// hookMessageTailMax is the most characters of the last assistant message
// that a session.stopped event keeps.
const hookMessageTailMax = 500

// recommendedWaitPoll is the --poll value that [armWaitReason] suggests, as
// the flag itself spells it: --poll parses "60s" as a duration, but
// (60*time.Second).String() would print "1m0s" instead.
const recommendedWaitPoll = "60s"

// Hook does everything that `acs hook KIND` needs, from the environment that
// getenv reads and a harness hook's raw JSON on standard input: it detects
// the harness, asks it to parse stdin for kind, and appends the ACS event
// that kind maps to. output is the bytes, if any, that the caller must write
// to its own standard output: nil in every case except a watching session's
// Stop hook, which the caller must otherwise never print anything for (see
// [Project.stopGuard]).
//
// Hook does nothing, and returns nil, nil, unless ACS_BOARD and ACS_AGENT
// are both set. ACS_TASK is optional: with it set, the event's subject is
// the task it names, and a stale one that no longer exists is quietly out
// of scope, like before; with no ACS_TASK, the caller is a project session
// (the coordinator, or another project-scope agent type), and the event's
// subject is the project.
func Hook(getenv func(string) string, kind harness.HookKind, stdin []byte) ([]byte, error) {
	boardDir, task, agent := getenv("ACS_BOARD"), getenv("ACS_TASK"), getenv("ACS_AGENT")
	if boardDir == "" || agent == "" {
		return nil, nil
	}
	h, sessionID, found := harness.Detect(getenv)
	if !found {
		return nil, fmt.Errorf("acs hook: no registered harness recognizes this session")
	}
	data, err := h.ParseHook(kind, stdin)
	if err != nil {
		return nil, fmt.Errorf("acs hook: parsing the %s hook input: %w", kind, err)
	}
	if data.SessionID == "" {
		data.SessionID = sessionID
	}

	root, err := FindRoot(boardDir, getenv)
	if err != nil {
		return nil, err
	}
	p, err := Load(root)
	if err != nil {
		return nil, err
	}
	if !p.Profile.IsActor(agent) {
		return nil, fmt.Errorf("acs hook: ACS_AGENT %q is not known", agent)
	}
	a := Actor{Name: agent, Session: data.SessionID}

	if kind == harness.HookStop && p.Profile.Agents[agent].Watch {
		return p.recordWatchedStop(h, a, task, data, stdin)
	}
	return nil, p.RecordHook(a, task, kind, data)
}

// recordWatchedStop handles a Stop hook for a session whose agent type
// watches: it asks [Project.stopGuard] whether to refuse the stop, and
// either returns the refusal output with nothing recorded, or records the
// stop normally and, if the session already tried once this turn and still
// has no live wait, also records session.unwatched.
func (p *Project) recordWatchedStop(h harness.Harness, a Actor, task string, data harness.HookData, stdin []byte) ([]byte, error) {
	output, unwatched, err := p.stopGuard(h, a, stdin)
	if err != nil {
		return nil, err
	}
	if output != nil {
		return output, nil // refused: the turn does not really end, so there is nothing to record yet
	}
	if err := p.RecordHook(a, task, harness.HookStop, data); err != nil {
		return nil, err
	}
	if unwatched {
		if err := p.RecordUnwatched(a); err != nil {
			return nil, err
		}
	}
	return nil, nil
}

// stopGuard decides how a's Stop hook, whose agent type watches, treats a
// turn ending with no live wait armed.
//
// A live wait for a.Session passes the stop through untouched: output is
// nil and unwatched is false.
//
// With no live wait, stopGuard asks h to refuse the stop, with the reason
// [armWaitReason] gives. A harness that refuses it ([harness.Harness.RefuseStop]
// returns output and continuation false) makes stopGuard return that output,
// so the caller prints it instead of recording anything: the turn does not
// really end. Otherwise — h reports that this stop is already a continuation
// after an earlier refusal, or [harness.ErrStopRefusalNotSupported] means it
// never could refuse one — stopGuard returns unwatched true: the turn is
// left to end, and the caller records session.unwatched alongside the
// ordinary stop.
func (p *Project) stopGuard(h harness.Harness, a Actor, stdin []byte) (output []byte, unwatched bool, err error) {
	live, err := p.LiveWait(a.Session)
	if err != nil {
		return nil, false, err
	}
	if live {
		return nil, false, nil
	}
	out, continuation, err := h.RefuseStop(stdin, p.armWaitReason())
	switch {
	case errors.Is(err, harness.ErrStopRefusalNotSupported):
		return nil, true, nil
	case err != nil:
		return nil, false, err
	case continuation:
		return nil, true, nil
	default:
		return out, false, nil
	}
}

// armWaitReason returns the text that tells a watching session what to run
// before it ends its turn. It names no sequence: the session's stored
// [WaitCursor] (see [Project.ReadCursor]) already tells a plain `acs wait`
// where to continue, and proposing the log's current end here would be
// wrong the moment an event lands between this hook and the session's next
// wait. --poll is suggested only when the profile has a trigger for it to
// poll for.
func (p *Project) armWaitReason() string {
	cmd := "acs wait"
	if len(p.Profile.Triggers) > 0 {
		cmd += " --poll " + recommendedWaitPoll
	}
	return "Arm your wait before you end the turn: " + cmd
}

// RecordHook appends the ACS event that kind maps to, from data. With task
// empty, the caller is a project session (no ACS_TASK): the event's subject
// is the project, like a project.created event. With task set, RecordHook
// does nothing, quietly, if it does not name a task that still exists: a
// stale ACS_TASK must not corrupt the log with an event for a task that
// nothing can fold. It also does nothing, quietly, if kind is
// [harness.HookWaiting] and data.WaitMessage is empty: the harness itself
// classified the notification as not a moment that needs a human, and there
// is nothing to record. It gives up after [HookLockTimeout] if it cannot get
// the log's lock.
func (p *Project) RecordHook(a Actor, task string, kind harness.HookKind, data harness.HookData) error {
	timeout := p.hookLockTimeout
	if timeout <= 0 {
		timeout = HookLockTimeout
	}
	_, err := p.Log.TransactTimeout(timeout, func(events []eventlog.Event) ([]eventlog.Event, error) {
		s, err := p.fold(events)
		if err != nil {
			return nil, err
		}
		if task != "" {
			if _, err := s.Task(task); err != nil {
				return nil, nil
			}
		}
		typ, hdata, err := hookEvent(kind, data)
		if err != nil {
			return nil, err
		}
		if typ == "" {
			return nil, nil
		}
		e, err := p.event(a, typ, task, hdata)
		if err != nil {
			return nil, err
		}
		return []eventlog.Event{e}, nil
	})
	return p.explain(err)
}

// RecordUnwatched appends a session.unwatched event for a: a's session's
// Stop hook already refused its stop once for having no live wait armed,
// and it ended its turn again with still none. Its subject is the project,
// like [Project.RecordHook] with no task.
func (p *Project) RecordUnwatched(a Actor) error {
	timeout := p.hookLockTimeout
	if timeout <= 0 {
		timeout = HookLockTimeout
	}
	_, err := p.Log.TransactTimeout(timeout, func(events []eventlog.Event) ([]eventlog.Event, error) {
		e, err := p.event(a, TypeSessionUnwatched, "", SessionUnwatched{SessionID: a.Session})
		if err != nil {
			return nil, err
		}
		return []eventlog.Event{e}, nil
	})
	return p.explain(err)
}

// hookEvent returns the ACS event type and data that kind and data map to.
// It returns an empty type, and no error, for a [harness.HookWaiting] that
// data.WaitMessage marks as filtered: [Project.RecordHook] then records
// nothing.
func hookEvent(kind harness.HookKind, data harness.HookData) (string, any, error) {
	switch kind {
	case harness.HookSessionStart:
		return TypeSessionStarted, SessionStarted{SessionID: data.SessionID, Cwd: data.Cwd}, nil
	case harness.HookStop:
		return TypeSessionStopped, SessionStopped{
			SessionID:   data.SessionID,
			Cwd:         data.Cwd,
			MessageTail: tailRunes(data.MessageTail, hookMessageTailMax),
		}, nil
	case harness.HookSessionEnd:
		return TypeSessionEnded, SessionEnded{SessionID: data.SessionID, Cwd: data.Cwd, Reason: data.Reason}, nil
	case harness.HookWaiting:
		if data.WaitMessage == "" {
			return "", nil, nil
		}
		return TypeSessionWaiting, SessionWaiting{SessionID: data.SessionID, Cwd: data.Cwd, Message: data.WaitMessage}, nil
	default:
		return "", nil, fmt.Errorf("hook kind %q is not known", kind)
	}
}

// tailRunes returns the last max runes of s, so that a long message is cut
// on a character boundary rather than a byte one.
func tailRunes(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[len(r)-max:])
}
