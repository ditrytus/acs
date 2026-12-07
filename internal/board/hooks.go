package board

import (
	"cmp"
	"errors"
	"fmt"
	"os"
	"strconv"
	"time"

	"github.com/ditrytus/acs/internal/eventlog"
	"github.com/ditrytus/acs/internal/harness"
	"github.com/ditrytus/acs/internal/version"
)

// HookLockTimeout is how long [Hook] waits for the log's exclusive lock
// before it gives up. A hook must never hang the session that runs it.
const HookLockTimeout = 5 * time.Second

// hookMessageTailMax is the most characters of the last assistant message
// that a session.stopped event keeps.
const hookMessageTailMax = 500

// refusedCommandMax is the most characters of a command that a
// session.command-refused event keeps.
const refusedCommandMax = 2000

// recommendedWaitPoll is the --poll value that [Project.armWaitReason]
// suggests, as the flag itself spells it: --poll parses "60s" as a
// duration, but (60*time.Second).String() would print "1m0s" instead.
const recommendedWaitPoll = "60s"

// maxConsecutiveRefusals is the most times in a row that [Project.stopGuard]
// refuses one session's Stop hook. Real progress can keep it refusing past
// a single try (see [Project.stopGuard]), but a ceiling stops a defect
// elsewhere from turning that into a refusal that never ends.
const maxConsecutiveRefusals = 10

// Hook does everything that `acs hook KIND` needs, from the environment that
// getenv reads and a harness hook's raw JSON on standard input: it detects
// the harness, asks it to parse stdin for kind, and appends the ACS event
// that kind maps to. output is the bytes, if any, that the caller must write
// to its own standard output: nil in every case except a watching session's
// Stop hook that gets refused ([Project.stopGuard]), a SessionStart hook
// that continues a conversation the session already had
// ([Project.recordSessionStart]), and a tool start whose shell command the
// profile forbids ([profile.Profile.Forbidding]); for any other hook the
// caller must print nothing. output can hold such a refusal also when err is
// not nil, and the caller must then write it.
//
// With ACS_BOARD and ACS_AGENT both set, the event's actor is ACS_AGENT and
// its session the harness's own session ID, exactly as always; ACS_TASK is
// optional, the same way it always was: set, the event's subject is the
// task it names, and a stale one that no longer exists is quietly out of
// scope; empty, the caller is a project session, and the event's subject is
// the project.
//
// With either one unset — a session resumed by hand, outside the launcher
// that exports them — Hook instead reads the session ID from the hook's own
// input and looks for a [SessionRecord] that a fresh start of the same
// session already wrote while its own environment was present
// ([findRecordedSession]): found, Hook acts as that record's own agent and
// task, against its own board, in place of the caller's environment; not
// found, Hook does nothing and returns nil, nil, the same as it always has
// for a hook with nothing to go on.
func Hook(getenv func(string) string, kind harness.HookKind, stdin []byte) ([]byte, error) {
	boardDir, task, agent := getenv("ACS_BOARD"), getenv("ACS_TASK"), getenv("ACS_AGENT")
	h, sessionID, found := harness.Detect(getenv)
	if !found {
		if boardDir == "" || agent == "" {
			return nil, nil
		}
		return nil, fmt.Errorf("acs hook: no registered harness recognizes this session")
	}
	data, err := h.ParseHook(kind, stdin)
	if err != nil {
		return nil, fmt.Errorf("acs hook: parsing the %s hook input: %w", kind, err)
	}
	if data.SessionID == "" {
		data.SessionID = sessionID
	}

	envPresent := boardDir != "" && agent != ""
	root := boardDir
	if !envPresent {
		rec, ok, err := findRecordedSession(getenv, boardDir, data.Cwd, data.SessionID)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, nil
		}
		root, agent, task = rec.Board, rec.Agent, rec.Task
	}

	root, err = FindRoot(root, getenv)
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
	p.fromSaved = true
	defer p.traceHook(getenv)
	a := Actor{Name: agent, Session: data.SessionID}
	return p.dispatchHook(h, getenv, kind, a, task, data, stdin, envPresent)
}

// dispatchHook records what kind says for a, or nothing when this hook runs
// in a nested harness run ([Project.nestedRun]). With ACS_DEBUG set in
// getenv, a nested run prints one line to stderr. A tool start whose shell
// command the profile forbids returns the refusal, also in a nested run.
func (p *Project) dispatchHook(h harness.Harness, getenv func(string) string, kind harness.HookKind, a Actor, task string, data harness.HookData, stdin []byte, envPresent bool) ([]byte, error) {
	own, outer, nested := p.nestedRun(a.Name)
	if kind == harness.HookToolStart {
		if name, rule, ok := p.Profile.Forbidding(data.Command); ok {
			output, err := h.RefuseToolCall(rule.Message)
			switch {
			case errors.Is(err, harness.ErrToolRefusalNotSupported):
				// The call runs, so it is recorded as any other tool start.
			case err != nil || nested:
				return output, err
			default:
				return output, p.refuseCommand(a, task, name, data)
			}
		}
	}
	if nested {
		if getenv("ACS_DEBUG") != "" {
			fmt.Fprintf(os.Stderr, "nested harness run (pid %d under %d): not recorded\n", own, outer)
		}
		return nil, nil
	}

	switch {
	case kind == harness.HookStop && p.Profile.Agents[a.Name].Watch:
		return p.recordWatchedStop(h, a, task, data, stdin)
	case kind == harness.HookSessionStart:
		return p.recordSessionStart(getenv, a, task, data, envPresent)
	case kind == harness.HookSessionEnd:
		return nil, p.recordSessionEnd(a, task, data)
	case kind == harness.HookToolStart:
		return nil, p.RecordToolStart(a, task, data.ToolName, data.ToolUseID, data.SubagentID)
	case kind == harness.HookToolUse, kind == harness.HookToolFailure:
		return nil, p.RecordToolUse(a, task, data.ToolName, data.ToolUseID, data.SubagentID)
	}
	return nil, p.RecordHook(a, task, kind, data)
}

// hookTimeout is how long a hook waits for the lock of the log.
func (p *Project) hookTimeout() time.Duration {
	if p.hookLockTimeout > 0 {
		return p.hookLockTimeout
	}
	return HookLockTimeout
}

// refuseCommand records that the entry name of forbidden_commands refused the
// command of data. Like [Project.RecordHook], it records nothing for a task
// that does not exist.
func (p *Project) refuseCommand(a Actor, task, name string, data harness.HookData) error {
	_, err := p.transactTimeout(p.hookTimeout(), func(s *State) ([]eventlog.Event, error) {
		if task != "" {
			if _, err := s.Task(task); err != nil {
				return nil, nil
			}
		}
		command := []rune(data.Command)
		e, err := p.event(a, TypeSessionCommandRefused, task, SessionCommandRefused{
			SessionID: data.SessionID,
			Name:      name,
			Command:   string(command[:min(len(command), refusedCommandMax)]),
		})
		if err != nil {
			return nil, err
		}
		return []eventlog.Event{e}, nil
	})
	return p.explain(err)
}

// recordSessionEnd handles a SessionEnd hook: it records the ordinary
// session.ended event first, exactly like any other hook kind, and then
// removes a's own [SessionRecord], if [Project.recordSessionStart] wrote
// one at this session's own start, so that a session resumed by hand after
// this point finds none and stays quiet, the same as one that was never
// started through acs at all.
func (p *Project) recordSessionEnd(a Actor, task string, data harness.HookData) error {
	if err := p.RecordHook(a, task, harness.HookSessionEnd, data); err != nil {
		return err
	}
	return p.removeSessionRecord(a.Session)
}

// recordWatchedStop handles a Stop hook for a session whose agent type
// watches: it asks [Project.stopGuard] whether to refuse the stop, and
// either returns the refusal output with nothing recorded, or records the
// stop normally and, if stopGuard gave up on this session's lapse, also
// records session.unwatched.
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
// nil and unwatched is false. It also clears any [RefusalRecord] a past
// refusal of this session left behind, so a later lapse starts counting
// fresh.
//
// With no live wait, stopGuard reads a's stored [WaitCursor] and how many
// events in the log follow it ([Project.CursorStatus]), and compares that
// cursor against the [RefusalRecord] that a previous call for the same
// session left, if any. No record at all means this is the first refusal of
// a fresh lapse; a record whose Cursor differs from the one just read means
// the session made real progress since then — it ran `acs wait`, even one
// that returned at once because events were already pending. Either way,
// stopGuard asks h to refuse the stop again, with the reason
// [Project.armWaitReason] gives, and stores the cursor it just read as the
// new RefusalRecord, with the count one more than before.
//
// A record whose Cursor did not move, or a count that would pass
// [maxConsecutiveRefusals], is the real lapse the guard exists to catch:
// stopGuard clears the record and returns unwatched true, so the caller
// records session.unwatched alongside the ordinary stop. The same happens
// when h cannot refuse a stop at all ([harness.ErrStopRefusalNotSupported]):
// refusing is best-effort, going deaf silently is not acceptable.
func (p *Project) stopGuard(h harness.Harness, a Actor, stdin []byte) (output []byte, unwatched bool, err error) {
	live, err := p.LiveWait(a.Session)
	if err != nil {
		return nil, false, err
	}
	if live {
		return nil, false, p.clearRefusalRecord(a.Session)
	}

	seq, hasCursor, waiting, _, err := p.CursorStatus(a.Name)
	if err != nil {
		return nil, false, err
	}
	prior, found, err := p.readRefusalRecord(a.Session)
	if err != nil {
		return nil, false, err
	}

	count := 1
	if found {
		if hasCursor == prior.HasCursor && seq == prior.Cursor {
			if err := p.clearRefusalRecord(a.Session); err != nil {
				return nil, false, err
			}
			return nil, true, nil
		}
		count = prior.Count + 1
	}
	if count > maxConsecutiveRefusals {
		if err := p.clearRefusalRecord(a.Session); err != nil {
			return nil, false, err
		}
		return nil, true, nil
	}

	out, _, err := h.RefuseStop(stdin, p.armWaitReason(waiting))
	if errors.Is(err, harness.ErrStopRefusalNotSupported) {
		if err := p.clearRefusalRecord(a.Session); err != nil {
			return nil, false, err
		}
		return nil, true, nil
	}
	if err != nil {
		return nil, false, err
	}
	rec := RefusalRecord{Session: a.Session, Cursor: seq, HasCursor: hasCursor, Count: count}
	if err := p.writeRefusalRecord(rec); err != nil {
		return nil, false, err
	}
	return out, false, nil
}

// armWaitReason returns the text that tells a watching session what to run
// before it ends its turn. With waiting events already behind the stored
// cursor, it names the count and tells the session to run `acs wait` and
// handle what comes back at once; with none, it gives the plain arm
// command. Either way it names no sequence: the session's stored
// [WaitCursor] (see [Project.ReadCursor]) already tells a plain `acs wait`
// where to continue, and proposing the log's current end here would be
// wrong the moment an event lands between this hook and the session's next
// wait. --poll is suggested only when the profile has a trigger for it to
// poll for.
func (p *Project) armWaitReason(waiting int) string {
	cmd := "acs wait"
	if len(p.Profile.Triggers) > 0 {
		cmd += " --poll " + recommendedWaitPoll
	}
	if waiting > 0 {
		return fmt.Sprintf(
			"%d events wait for you. Run: %s. It returns at once with them. Handle them, then run it again, and end your turn only when it keeps running.",
			waiting, cmd,
		)
	}
	return "Arm your wait before you end the turn: " + cmd
}

// RecordHook appends the ACS event that kind maps to, from data. With task
// empty, the caller is a project session (no ACS_TASK): the event's subject is
// the project, like a project.created event. With task set, RecordHook does
// nothing, quietly, if it does not name a task that still exists: a stale
// ACS_TASK must not corrupt the log with an event for a task that nothing can
// fold. It also does nothing, quietly, if kind is [harness.HookWaiting] and
// data.WaitMessage is empty: the harness itself classified the notification as
// not a moment that needs a human, and there is nothing to record. A
// [harness.HookTurnStart] whose turn ID differs from the ID of the
// session's open turn first records the end of the open turn, with
// [StopInterrupted], and then session.turn-started. Each session.turn-started
// ends every running call of the session ([Project.RecordToolStart]), because
// the calls of an earlier turn are over; the calls of its subagents stay. A stop
// that reports background work ends the calls of each subagent that it does not
// list. Any other
// [harness.HookTurnStart] for a session whose turn is in flight records
// session.prompt-queued, not session.turn-started. A wait of a session
// that already waits writes nothing (see [Project.alreadyWaits]). It gives
// up after [HookLockTimeout] if it cannot get the log's lock.
func (p *Project) RecordHook(a Actor, task string, kind harness.HookKind, data harness.HookData) error {
	newTurn := false
	_, err := p.transactTimeout(p.hookTimeout(), func(s *State) ([]eventlog.Event, error) {
		newTurn = false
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
		var events []eventlog.Event
		if turn, ok := hdata.(SessionTurnStarted); ok {
			switch {
			case interruptedBy(s, task, a.Name, turn):
				end, err := p.event(a, TypeSessionStopped, task, SessionStopped{SessionID: turn.SessionID, Cwd: turn.Cwd, Reason: StopInterrupted})
				if err != nil {
					return nil, err
				}
				events = append(events, end)
			case p.turnInFlight(s, task, a.Name, turn.SessionID):
				typ, hdata = TypeSessionPromptQueued, SessionPromptQueued(turn)
			}
		}
		newTurn = typ == TypeSessionTurnStarted
		if wait, ok := hdata.(SessionWaiting); ok && p.alreadyWaits(s, task, a.Name, wait.SessionID) {
			return nil, nil
		}
		if started, ok := hdata.(SessionStarted); ok {
			hdata = p.withHarnessProcess(started, a.Name)
		}
		e, err := p.event(a, typ, task, hdata)
		if err != nil {
			return nil, err
		}
		return append(events, e), nil
	})
	if err == nil && newTurn {
		err = p.endRunningCalls(a)
	}
	if err == nil && data.BackgroundReported && (kind == harness.HookStop || kind == harness.HookStopFailure) {
		err = p.endSubagentCalls(a, data.Background)
	}
	return p.explain(err)
}

// sessionHooks returns the hook state of task, or of the project when task is
// "". A task that does not exist has none.
func sessionHooks(s *State, task string) *hookFold {
	if task == "" {
		return &s.projectHooks
	}
	if t, err := s.Task(task); err == nil {
		return &t.hooks
	}
	return &hookFold{}
}

// interruptedBy reports whether the prompt of turn shows that an earlier turn
// of the session of agent was stopped: that turn has no end in the log, and the
// prompt carries the ID of a different turn. The log knows a turn from the ID
// in its session.turn-started or session.prompt-queued event. A session.started
// does not end a turn: a compaction in the middle of a turn records one, and
// the turn goes on.
func interruptedBy(s *State, task, agent string, turn SessionTurnStarted) bool {
	if turn.SessionID == "" || turn.TurnID == "" {
		return false
	}
	open := sessionHooks(s, task).tails[hookKey{agent, turn.SessionID}].openTurn
	return open != "" && open != turn.TurnID
}

// turnInFlight reports whether the session id of agent on task ("" for a
// project session) runs a turn: its latest hook event is a turn-started or a
// waiting, or it used or started a tool after that event and the event is not
// an end. The tool shows a turn that started with no prompt. A subagent's tool
// shows no turn.
func (p *Project) turnInFlight(s *State, task, agent, id string) bool {
	if id == "" {
		return false
	}
	hs := sessionHooks(s, task).session(agent, id)
	if hs == nil {
		return false
	}
	beat := p.heartbeat(id)
	// A wait that began after the turn ended, and that a subagent's tool use
	// shows as answered, leaves no turn open.
	answered := hs.state == "waiting" && hs.afterStop && !hs.queuedAfterStop && beat.SubagentActivity.After(hs.stateSince)
	return (hs.inTurn && !answered) || (hs.state != "ended" &&
		(beat.LastActivity.After(hs.stateSince) || len(beat.callsAfter(hs.stateSince)) > 0))
}

// alreadyWaits reports whether the latest event of the session id of agent on
// task ("" for a project session) is a waiting, with no tool use of the session
// or of a subagent after it. One
// dialog is reported more than once, and no hook reports its answer: the next
// event or tool use of the session is the first sign that it went on.
func (p *Project) alreadyWaits(s *State, task, agent, id string) bool {
	if id == "" {
		return false
	}
	since := sessionHooks(s, task).tails[hookKey{agent, id}].waitingSince
	return !since.IsZero() && !p.heartbeat(id).lastToolUse().After(since)
}

// RecordUnwatched appends a session.unwatched event for a: a's session's
// Stop hook already refused its stop once for having no live wait armed,
// and it ended its turn again with still none. Its subject is the project,
// like [Project.RecordHook] with no task.
func (p *Project) RecordUnwatched(a Actor) error {
	_, err := p.transactTimeout(p.hookTimeout(), func(s *State) ([]eventlog.Event, error) {
		e, err := p.event(a, TypeSessionUnwatched, "", SessionUnwatched{SessionID: a.Session})
		if err != nil {
			return nil, err
		}
		return []eventlog.Event{e}, nil
	})
	return p.explain(err)
}

// withHarnessProcess returns started with the harness process of the
// session of agent, and the start time the OS recorded for it. The process
// is the one that ACS_HARNESS_PID names. Without it (a session that its
// terminal brought back by hand, not a launcher script), withHarnessProcess
// asks the harness of agent which of the hook's own ancestors is the
// session's process ([harness.Harness.FindProcess]). It leaves started as it
// is when neither way finds a process that runs.
func (p *Project) withHarnessProcess(started SessionStarted, agent string) SessionStarted {
	if pid, ok := p.harnessPID(agent); ok {
		if t, ok, err := p.processStartTime(pid); err == nil && ok {
			started.PID, started.PIDStarted = pid, t
		}
	}
	return started
}

// harnessPID returns the pid of the harness process of the session of agent:
// the nearest ancestor of this process that the harness of agent recognises
// and that runs, or else ACS_HARNESS_PID when no ancestor can be told.
func (p *Project) harnessPID(agent string) (int, bool) {
	if own, ok := p.nearestHarness(agent); ok {
		if _, running, err := p.processStartTime(own); err == nil && running {
			return own, true
		}
	}
	return p.envHarnessPID()
}

// envHarnessPID returns ACS_HARNESS_PID when it names a running process.
func (p *Project) envHarnessPID() (int, bool) {
	getenv := p.getenv
	if getenv == nil {
		getenv = os.Getenv
	}
	if pid, err := strconv.Atoi(getenv(HarnessPIDEnv)); err == nil && pid > 0 {
		if _, ok, err := p.processStartTime(pid); err == nil && ok {
			return pid, true
		}
	}
	return 0, false
}

// nearestHarness returns the nearest ancestor of this process that the
// harness of agent recognises.
func (p *Project) nearestHarness(agent string) (int, bool) {
	h, err := harness.Get(p.Profile.AgentHarnessName(agent))
	if err != nil {
		return 0, false
	}
	ancestors, err := p.processAncestors()
	if err != nil {
		return 0, false
	}
	return h.FindProcess(ancestors)
}

// nestedRun reports whether this hook runs in a harness process that a
// session of agent started itself (a one-shot run that a session launched):
// the nearest harness ancestor is not the process that ACS_HARNESS_PID
// names, and that process is itself an ancestor further up. It returns the
// pid of the nested run and the pid of the session. A variable that names
// no ancestor, such as a stale one, never makes a run nested.
func (p *Project) nestedRun(agent string) (own, outer int, nested bool) {
	h, err := harness.Get(p.Profile.AgentHarnessName(agent))
	if err != nil {
		return 0, 0, false
	}
	ancestors, err := p.processAncestors()
	if err != nil {
		return 0, 0, false
	}
	own, ok := h.FindProcess(ancestors)
	if !ok {
		return 0, 0, false
	}
	outer, ok = p.envHarnessPID()
	if !ok || outer == own {
		return own, outer, false
	}
	for _, anc := range ancestors {
		if anc.PID == outer {
			return own, outer, true
		}
	}
	return own, outer, false
}

// hookEvent returns the ACS event type and data that kind and data map to.
// It returns an empty type, and no error, for a [harness.HookWaiting] that
// data.WaitMessage marks as filtered, and for a
// [harness.HookPermissionRequest] with no data.WaitKind: [Project.RecordHook]
// then records nothing.
func hookEvent(kind harness.HookKind, data harness.HookData) (string, any, error) {
	switch kind {
	case harness.HookSessionStart:
		return TypeSessionStarted, SessionStarted{SessionID: data.SessionID, Cwd: data.Cwd, Version: version.Version}, nil
	case harness.HookTurnStart:
		return TypeSessionTurnStarted, SessionTurnStarted{SessionID: data.SessionID, Cwd: data.Cwd, Text: data.Prompt, TurnID: data.TurnID, Origin: cmp.Or(data.Origin, harness.OriginUnknown)}, nil
	case harness.HookStop, harness.HookStopFailure:
		stopped := SessionStopped{
			SessionID:   data.SessionID,
			Cwd:         data.Cwd,
			MessageTail: tailRunes(data.MessageTail, hookMessageTailMax),
		}
		if kind == harness.HookStopFailure {
			stopped.Reason = StopError
		}
		if data.BackgroundReported {
			work := append([]harness.BackgroundWork{}, data.Background...)
			stopped.Background = &work
		}
		return TypeSessionStopped, stopped, nil
	case harness.HookSessionEnd:
		return TypeSessionEnded, SessionEnded{SessionID: data.SessionID, Cwd: data.Cwd, Reason: data.Reason}, nil
	case harness.HookWaiting:
		if data.WaitMessage == "" {
			return "", nil, nil
		}
		return TypeSessionWaiting, SessionWaiting{SessionID: data.SessionID, Cwd: data.Cwd, Message: data.WaitMessage}, nil
	case harness.HookPermissionRequest:
		if data.WaitKind == "" {
			return "", nil, nil
		}
		return TypeSessionWaiting, SessionWaiting{SessionID: data.SessionID, Cwd: data.Cwd, Tool: data.ToolName, Kind: data.WaitKind}, nil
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
