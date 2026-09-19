package board

import (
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

// Hook does everything that `acs hook KIND` needs, from the environment that
// getenv reads and a harness hook's raw JSON on standard input: it detects
// the harness, asks it to parse stdin for kind, and appends the ACS event
// that kind maps to.
//
// Hook does nothing, and returns nil, unless ACS_BOARD, ACS_TASK and
// ACS_AGENT are all set, and ACS_TASK names a task that still exists: a
// session with no task, or a stale one, is out of scope.
func Hook(getenv func(string) string, kind harness.HookKind, stdin []byte) error {
	boardDir, task, agent := getenv("ACS_BOARD"), getenv("ACS_TASK"), getenv("ACS_AGENT")
	if boardDir == "" || task == "" || agent == "" {
		return nil
	}
	h, sessionID, found := harness.Detect(getenv)
	if !found {
		return fmt.Errorf("acs hook: no registered harness recognizes this session")
	}
	data, err := h.ParseHook(kind, stdin)
	if err != nil {
		return fmt.Errorf("acs hook: parsing the %s hook input: %w", kind, err)
	}
	if data.SessionID == "" {
		data.SessionID = sessionID
	}

	root, err := FindRoot(boardDir, getenv)
	if err != nil {
		return err
	}
	p, err := Load(root)
	if err != nil {
		return err
	}
	if !p.Profile.IsActor(agent) {
		return fmt.Errorf("acs hook: ACS_AGENT %q is not known", agent)
	}
	return p.RecordHook(Actor{Name: agent, Session: data.SessionID}, task, kind, data)
}

// RecordHook appends the ACS event that kind maps to for task, from data.
// It does nothing, quietly, if task does not name a task that still exists:
// a stale ACS_TASK must not corrupt the log with an event for a task that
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
		if _, err := s.Task(task); err != nil {
			return nil, nil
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
