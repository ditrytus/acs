package board

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/ditrytus/acs/internal/eventlog"
	"github.com/ditrytus/acs/internal/harness"
)

// restoredMessage is the sentence that starts the first message of a session
// that acs resumed: the session reads it as "the window was lost and brought
// back", not as a new assignment. The prose of the task and project agents
// names it.
const restoredMessage = "This session was restored after an interruption."

// projectRestoreMessage is the first message of a project session that acs
// resumed.
const projectRestoreMessage = restoredMessage + " Read the board and continue."

// ResumeConfirmTimeout is how long [Project.startOrRevive] waits for a
// session.started event from a session that it resumed, before it closes the
// window and starts a fresh session instead.
const ResumeConfirmTimeout = 30 * time.Second

// reasonGone is the [SessionEnded.Reason] that acs records for a session
// whose process is gone.
const reasonGone = "gone"

// A sessionKind is what [decideSession] found for one agent type on one
// subject (a task, or the project).
type sessionKind int

const (
	// sessionNone: the log holds no session of the agent, or acs closed the
	// last one. A fresh session starts.
	sessionNone sessionKind = iota
	// sessionAlive: the harness process of the last session runs.
	sessionAlive
	// sessionDead: the last session is not closed, and its process is gone
	// or its hook session ended.
	sessionDead
)

// A sessionDecision is the one answer to "does this agent type have a
// session on this subject?" that [Project.Spawn], [Project.Start] and the
// agent.spawn action share.
type sessionDecision struct {
	Kind sessionKind

	// Ref is the backend reference of the spawn record that the last
	// session pairs with, "" if none does (a session that its backend or a human
	// brought back with no spawn of its own).
	Ref string

	// Hook is the last hook session, nil when the session sent no hook
	// event yet.
	Hook *hookSession

	// SessionID is the harness session ID of a dead session, "" when the log
	// has none. It is the ID that a resume continues.
	SessionID string

	// Reason says why a dead session is dead, for a note, and why a live
	// one is alive when a process check decided it, for example "process
	// 1234" or "found by name".
	Reason string

	// handedOff is set when the caller already asked this session for a
	// handoff note, so [Project.retireDead] does not ask again.
	handedOff bool

	// replaced is set when the session is alive but instance: new replaces
	// it: [Project.retireDead] closes it and records no session.ended, and
	// [Project.startOrRevive] reports a replacement, not a dead session.
	replaced bool
}

// startedAt returns when hs last came up: its latest session.started
// event. A session that the harness resumed under the same ID starts again;
// its first event is older than the spawn that resumed it.
func (hs *hookSession) startedAt() time.Time {
	if hs.started != nil {
		return *hs.started
	}
	return hs.firstSeen
}

// matchLatestStarts is [matchHooksToSpawns] by the latest start of each
// hook session, so that a resumed session pairs with the spawn that resumed
// it and not with its first one.
func matchLatestStarts(hooks []*hookSession, spawns []*spawnRecord) []*spawnRecord {
	runs := make([]*hookSession, len(hooks))
	for i, hs := range hooks {
		run := *hs
		run.firstSeen = hs.startedAt()
		runs[i] = &run
	}
	return matchHooksToSpawns(runs, spawns)
}

// decideSession folds events, the log of one subject, into the state of the
// last session of agent.
//
// The last session is the later of the last spawn record and the last hook
// session. A hook session pairs with its spawn record by
// [matchHooksToSpawns], never by position: a project session restarts and
// resumes across a log in which spawn records and hook sessions are not in
// step.
//
//   - A last spawn record that no hook session follows is pending: alive
//     within [sessionLiveTimeout] of its record, dead after, and none when
//     it is closed.
//   - A last hook session that its paired spawn record closed (acs closed it
//     after the session came up) is none.
//   - Any other last hook session is dead when its hook session ended, with
//     any reason, or when check says that no process runs for it. It is
//     alive otherwise, and check's reason is the decision's Reason.
//
// check gets the hook session and the name of its session, "" when the log
// holds no spawn record that names it. A nil check calls every session
// that has not ended alive.
func decideSession(events []eventlog.Event, agent string, now time.Time, check processCheck) sessionDecision {
	return decideRecords(spawnRecords(events), hookSessions(events), agent, now, check)
}

// decideRecords is [decideSession] for the spawn records and the hook sessions
// of one subject, as the fold keeps them for a task, so that it needs no raw
// event.
func decideRecords(allSpawns []*spawnRecord, allHooks []*hookSession, agent string, now time.Time, check processCheck) sessionDecision {
	var spawns []*spawnRecord
	for _, sp := range allSpawns {
		if sp.Agent == agent {
			spawns = append(spawns, sp)
		}
	}
	var hooks []*hookSession
	for _, hs := range allHooks {
		if hs.agent == agent {
			hooks = append(hooks, hs)
		}
	}
	var lastSpawn *spawnRecord
	if len(spawns) > 0 {
		lastSpawn = spawns[len(spawns)-1]
	}
	lastIdx := -1
	for i, hs := range hooks {
		if lastIdx < 0 || !hs.startedAt().Before(hooks[lastIdx].startedAt()) {
			lastIdx = i
		}
	}

	if lastIdx < 0 || (lastSpawn != nil && lastSpawn.spawnedAt.After(hooks[lastIdx].startedAt())) {
		if lastSpawn == nil || lastSpawn.Closed {
			return sessionDecision{}
		}
		if now.Sub(lastSpawn.spawnedAt) < sessionLiveTimeout {
			return sessionDecision{Kind: sessionAlive, Ref: lastSpawn.Ref}
		}
		return sessionDecision{Kind: sessionDead, Ref: lastSpawn.Ref, Reason: "it sent no start event"}
	}

	last := hooks[lastIdx]
	d := sessionDecision{Hook: last, SessionID: last.id}
	name := ""
	if lastSpawn != nil {
		name = lastSpawn.Name
	}
	if sp := matchLatestStarts(hooks, spawns)[lastIdx]; sp != nil {
		d.Ref = sp.Ref
		name = sp.Name
		if sp.Closed && !sp.closedAt.Before(last.startedAt()) {
			return sessionDecision{}
		}
	}
	switch {
	case last.state == "ended":
		d.Kind, d.Reason = sessionDead, "its session ended"
		if last.message != "" {
			d.Reason += " (" + last.message + ")"
		}
	case check != nil:
		v := check(last, name)
		d.Kind, d.Reason = sessionAlive, v.reason
		if v.gone {
			d.Kind = sessionDead
		}
	default:
		d.Kind = sessionAlive
	}
	return d
}

// A processVerdict is what a [processCheck] found for one session: whether
// no process runs for it, and why.
type processVerdict struct {
	gone   bool
	reason string
}

// A processCheck looks for the process of the session of a hook session,
// which has the name name.
type processCheck func(hook *hookSession, name string) processVerdict

// checkProcess is the check that decides whether the harness process of a
// session runs, in this order:
//
//   - The recorded process runs, and started when the log says: alive.
//   - Otherwise, a running process of the harness carries the session's
//     name: alive. This is the lookup for a session that recorded no
//     process, and the second net for one whose recorded process is gone.
//   - Otherwise it is gone.
//
// A process table that cannot be read leaves the rule from before the
// lookup: a recorded process that is gone is gone, and any other session
// is alive. The reason says so.
func (p *Project) checkProcess(agent string) processCheck {
	return func(hook *hookSession, name string) processVerdict {
		recorded := hook.pid > 0 && !hook.pidStarted.IsZero()
		if recorded {
			started, ok, err := p.processStartTime(hook.pid)
			if err != nil {
				return processVerdict{reason: "the process lookup failed: " + err.Error()}
			}
			if ok && started.Equal(hook.pidStarted) {
				return processVerdict{reason: fmt.Sprintf("process %d", hook.pid)}
			}
		}
		gone := processVerdict{gone: true, reason: "no process ran for it"}
		if recorded {
			gone.reason = "its harness process is gone"
		}
		h, err := harness.Get(p.Profile.AgentHarnessName(agent))
		if name == "" || err != nil {
			if recorded {
				return gone
			}
			return processVerdict{reason: "no process on record, and no session name to look up"}
		}
		table, err := p.processTable()
		if err != nil {
			if recorded {
				return gone
			}
			return processVerdict{reason: "no process on record, and the process table cannot be read: " + err.Error()}
		}
		for _, proc := range table {
			if h.IsSessionProcess(proc, name) {
				return processVerdict{reason: "found by name"}
			}
		}
		return gone
	}
}

// decide is [decideSession] with the process check of p.
func (p *Project) decide(events []eventlog.Event, agent string) sessionDecision {
	return decideSession(events, agent, p.Log.Now(), p.checkProcess(agent))
}

// decideTask is [Project.decide] from the facts that the fold keeps of t.
func (p *Project) decideTask(t *Task, agent string) sessionDecision {
	return decideRecords(t.facts.spawnRecords(), t.hooks.sessions(), agent, p.Log.Now(), p.checkProcess(agent))
}

// A PlacedRef is one workspace that a [Placer] found: its backend reference,
// and its place among the backend's workspaces, counted from 1.
type PlacedRef struct {
	Ref      string
	Position int
}

// A Placer is the optional part of a [Backend] that lists every workspace
// that carries a title, with its place, and starts a workspace at a place
// ([SpawnPlan.Position]). After a restart of the backend, one title can name
// more than one workspace. a terminal multiplexer implements it; a backend that has
// no places does not, and [Project.retireDead] closes the one reference that
// the log has.
type Placer interface {
	Titled(ctx context.Context, place Place) ([]PlacedRef, error)
}

// retireDead ends a dead session in the log and closes its windows, before
// a resume or a fresh start takes its place. It records session.ended with
// the reason "gone" when the log has no end for the hook session, and a
// session.closed for each workspace it closes, then the one for the log's
// own reference. It returns the place of the first workspace that carried
// the title, 0 when the backend has none: the new workspace starts there.
func (p *Project) retireDead(ctx context.Context, a Actor, b Backend, subject string, plan SpawnPlan, d sessionDecision) (int, error) {
	type closed struct{ ref, result string }
	var done []closed
	position := 0
	seen := map[string]bool{}
	if subject != "" && !d.handedOff && d.Ref != "" && d.Hook != nil && d.Hook.pid > 0 && !p.harnessGone(d.Hook) {
		if _, err := p.requestHandoff(ctx, b, d.Ref, plan.Place, plan.Agent, subject, p.HandoffTimeout); err != nil {
			return 0, err
		}
	}
	if placer, ok := b.(Placer); ok {
		titled, err := placer.Titled(ctx, plan.Place)
		if err != nil {
			return 0, fmt.Errorf("looking for %s's windows: %w", plan.Agent, err)
		}
		for _, w := range titled {
			result, err := b.Close(ctx, w.Ref, plan.Place)
			if err != nil {
				return 0, fmt.Errorf("closing %s's window %s: %w", plan.Agent, w.Ref, err)
			}
			if position == 0 {
				position = w.Position
			}
			seen[w.Ref] = true
			done = append(done, closed{w.Ref, result})
		}
	}
	if d.Ref != "" && !seen[d.Ref] {
		result, err := b.Close(ctx, d.Ref, plan.Place)
		if err != nil {
			return 0, fmt.Errorf("closing %s's session %s: %w", plan.Agent, d.Ref, err)
		}
		done = append(done, closed{d.Ref, result})
	}
	_, err := p.transact(func(s *State) ([]eventlog.Event, error) {
		var out []eventlog.Event
		if d.Hook != nil && d.Hook.state != "ended" && !d.replaced {
			e, err := p.goneEvent(subject, plan.Agent, d.Hook)
			if err != nil {
				return nil, err
			}
			out = append(out, e)
		}
		for _, c := range done {
			e, err := p.event(a, TypeSessionClosed, subject, SessionClosed{Backend: b.Name(), Ref: c.ref, Result: c.result})
			if err != nil {
				return nil, err
			}
			out = append(out, e)
		}
		return out, nil
	})
	return position, p.explain(err)
}

// goneEvent is the session.ended event of a session of agent whose process is
// gone and that sent no end itself.
func (p *Project) goneEvent(subject, agent string, hook *hookSession) (eventlog.Event, error) {
	return p.event(Actor{Name: agent, Session: hook.id}, TypeSessionEnded, subject, SessionEnded{SessionID: hook.id, Reason: reasonGone})
}

// recordGone records that the dead session of agent on subject ended, when
// the log has no end for it. A session with no hook event gets none.
func (p *Project) recordGone(subject, agent string, hook *hookSession) error {
	if hook == nil || hook.state == "ended" {
		return nil
	}
	_, err := p.transact(func(*State) ([]eventlog.Event, error) {
		e, err := p.goneEvent(subject, agent, hook)
		if err != nil {
			return nil, err
		}
		return []eventlog.Event{e}, nil
	})
	return p.explain(err)
}

// startOrRevive starts the session that plan describes, in place of the
// session that d found. For a dead session (d.Kind is sessionDead) it first
// retires it ([Project.retireDead]); then it resumes the harness session
// that d names, with restoreMessage as the first message, when the log has
// its ID and the harness can resume. In every other case it starts a fresh
// session, with res.Note saying why when a session was lost.
//
// A resume that sends no session.started within [ResumeConfirmTimeout]
// (not for [NoneBackend], which has no session to wait for) did not come
// up: startOrRevive closes its window and starts a fresh session, and says
// so in res.Note and, for a task, in a note on it.
func (p *Project) startOrRevive(ctx context.Context, a Actor, b Backend, subject string, plan SpawnPlan, s *State, d sessionDecision, restoreMessage string, res SpawnResult) (SpawnResult, error) {
	fresh := plan.Message
	if d.Kind == sessionDead {
		position, err := p.retireDead(ctx, a, b, subject, plan, d)
		if err != nil {
			return SpawnResult{}, err
		}
		plan.Position = position
		res.Restarted, res.Replaced = !d.replaced, d.replaced
		res.Reason = d.Reason
		if d.SessionID != "" {
			plan.ResumeSessionID, plan.Message = d.SessionID, restoreMessage
		} else if !d.replaced {
			res.Note = fmt.Sprintf("%s's session is dead (%s) and the log holds no harness session ID to resume; started a new one", plan.Agent, d.Reason)
		}
	}
	var err error
	plan.Group, plan.Anchor, plan.GroupMembers = p.groupPlan(b, s)

	if err := writeSpawnFiles(p.Root, plan); err != nil {
		if plan.ResumeSessionID == "" || !errors.Is(err, harness.ErrResumeNotSupported) {
			return SpawnResult{}, err
		}
		plan.ResumeSessionID, plan.Message = "", fresh
		res.Note = fmt.Sprintf("%s's session %s cannot be resumed (%v); started a new one", plan.Agent, d.SessionID, err)
		if err := writeSpawnFiles(p.Root, plan); err != nil {
			return SpawnResult{}, err
		}
	}
	after, err := p.lastSeq()
	if err != nil {
		return SpawnResult{}, err
	}
	res, err = p.launch(ctx, a, b, subject, plan, res)
	if err != nil {
		return SpawnResult{}, err
	}
	if !res.Resumed || b.Name() == NoneBackendName {
		return res, nil
	}

	timeout := p.resumeConfirmTimeout
	if timeout <= 0 {
		timeout = ResumeConfirmTimeout
	}
	seen, err := p.awaitSessionStarted(plan.Agent, subject, after, timeout)
	if err != nil || seen {
		return res, err
	}
	if err := p.closeFailedResume(ctx, a, b, subject, plan, res); err != nil {
		return SpawnResult{}, err
	}
	plan.ResumeSessionID, plan.Message = "", fresh
	res.Resumed, res.SessionID = false, ""
	res.Note = "could not be resumed; started fresh"
	if err := writeSpawnFiles(p.Root, plan); err != nil {
		return SpawnResult{}, err
	}
	res, err = p.launch(ctx, a, b, subject, plan, res)
	if err != nil {
		return SpawnResult{}, err
	}
	if subject != "" {
		text := fmt.Sprintf("%s's session %s could not be resumed; started fresh", plan.Agent, d.SessionID)
		if err := p.NoteTask(a, subject, text); err != nil {
			return SpawnResult{}, err
		}
	}
	return res, nil
}

// launch starts plan on b and records the session.spawned event, or the
// session.closed event of a start that failed.
func (p *Project) launch(ctx context.Context, a Actor, b Backend, subject string, plan SpawnPlan, res SpawnResult) (SpawnResult, error) {
	started, startErr := p.startTab(ctx, b, subject, plan)
	if startErr != nil {
		if err := p.recordStartFailed(a, subject, res.Backend); err != nil {
			return SpawnResult{}, errors.Join(startErr, err)
		}
		return SpawnResult{}, startErr
	}
	res.Ref, res.Group, res.Warning = started.Ref, started.Group, started.Warning
	res.Resumed, res.SessionID = plan.ResumeSessionID != "", plan.ResumeSessionID
	if err := p.recordSessionSpawned(a, subject, plan, res); err != nil {
		return SpawnResult{}, err
	}
	return res, nil
}

// startTab is [Backend.Start] under the lock of the workspace that subject
// names, a task or "" for the project, so that only one new tab of a workspace
// appears at a time: a backend that gets no answer to the command that makes
// a tab relies on that.
func (p *Project) startTab(ctx context.Context, b Backend, subject string, plan SpawnPlan) (started StartResult, err error) {
	if subject == "" {
		subject = "project"
	}
	err = withSpawnLock(p.Root, subject, "workspace", func() error {
		var err error
		started, err = b.Start(ctx, plan)
		return err
	})
	return started, err
}

// closeFailedResume closes the window of a resume that did not come up and
// records it.
func (p *Project) closeFailedResume(ctx context.Context, a Actor, b Backend, subject string, plan SpawnPlan, res SpawnResult) error {
	result, err := b.Close(ctx, res.Ref, plan.Place)
	if err != nil {
		return fmt.Errorf("closing %s's window %s, whose resume did not come up: %w", plan.Agent, res.Ref, err)
	}
	_, err = p.transact(func(s *State) ([]eventlog.Event, error) {
		e, err := p.event(a, TypeSessionClosed, subject, SessionClosed{Backend: b.Name(), Ref: res.Ref, Result: result})
		if err != nil {
			return nil, err
		}
		return []eventlog.Event{e}, nil
	})
	return p.explain(err)
}

// awaitSessionStarted polls the log for up to timeout for a session.started
// event after sequence number after, from agent on subject. It reports
// whether it saw one.
func (p *Project) awaitSessionStarted(agent, subject string, after int, timeout time.Duration) (bool, error) {
	deadline := time.Now().Add(timeout)
	for {
		events, err := p.eventsSince(after)
		if err != nil {
			return false, err
		}
		for _, e := range events {
			if e.Seq() > after && e.ShortType() == TypeSessionStarted && e.Actor == agent && e.Subject == subject {
				return true, nil
			}
		}
		if !time.Now().Before(deadline) {
			return false, nil
		}
		time.Sleep(min(wakeConfirmPoll, time.Until(deadline)))
	}
}
