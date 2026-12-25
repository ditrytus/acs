package board

import (
	"cmp"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"time"

	"github.com/ditrytus/acs/internal/eventlog"
	"github.com/ditrytus/acs/internal/harness"
)

// Short event types. The log adds [eventlog.TypePrefix] to each.
const (
	TypeProjectCreated          = "project.created"
	TypeTaskCreated             = "task.created"
	TypeTaskMoved               = "task.moved"
	TypeTaskNoted               = "task.noted"
	TypeTaskAsked               = "task.asked"
	TypeTaskAnswered            = "task.answered"
	TypeTaskReturnDeferred      = "task.return-deferred"
	TypeTaskEdited              = "task.edited"
	TypeTaskAssumed             = "task.assumed"
	TypeTaskAssumptionAcked     = "task.assumption-acked"
	TypeTaskAssumptionRejected  = "task.assumption-rejected"
	TypeTaskAssumptionWithdrawn = "task.assumption-withdrawn"
	TypeApprovalGiven           = "approval.given"
	TypeCheckRan                = "check.ran"
	TypeActionRan               = "action.ran"
	TypeTaskLinked              = "task.linked"
	TypeTaskLabeled             = "task.labeled"
	TypeSessionStarted          = "session.started"
	TypeSessionTurnStarted      = "session.turn-started"
	TypeSessionPromptQueued     = "session.prompt-queued"
	TypeSessionStopped          = "session.stopped"
	TypeSessionEnded            = "session.ended"
	TypeSessionWaiting          = "session.waiting"
	TypeSessionSpawned          = "session.spawned"
	TypeSessionClosed           = "session.closed"
	TypeSessionUnwatched        = "session.unwatched"
	TypeSessionPromptAcked      = "session.prompt-acked"
	TypeSessionCommandRefused   = "session.command-refused"
	TypeProjectAdopted          = "project.adopted"
	TypeProjectStateDiffered    = "project.state-differed"
)

// ProjectCreated is the data of a project.created event. Version is the
// [version.Version] of the binary that ran [Init], empty for a project
// from before this field existed; [State.AdoptedVersion] reads it as the
// version this project adopted, until a later project.adopted event
// replaces it.
type ProjectCreated struct {
	Name    string `json:"name"`
	Profile string `json:"profile"`
	Version string `json:"version,omitempty"`
}

// ProjectAdopted is the data of a project.adopted event: `acs adopt`
// recorded that this project now adopts Version, [version.Version] with
// no VERSION argument. Only an actor the profile's own
// [profile.Profile.AdoptRestrict] names may run it; Override is `true` if
// that list does not name the human who did it anyway.
type ProjectAdopted struct {
	Version  string `json:"version"`
	Override bool   `json:"override,omitempty"`
}

// TaskCreated is the data of a task.created event. Priority is nil if the
// task got no priority.
type TaskCreated struct {
	ID        string   `json:"id"`
	Title     string   `json:"title"`
	Type      string   `json:"type"`
	Workflow  string   `json:"workflow"`
	Status    string   `json:"status"`
	BlockedBy []string `json:"blocked_by,omitempty"`
	After     []string `json:"after,omitempty"`
	StackedOn string   `json:"stacked_on,omitempty"`
	Body      string   `json:"body,omitempty"`
	Priority  *int     `json:"priority,omitempty"`
}

// TaskMoved is the data of a task.moved event.
// Transition is the name of the [profile.Transition] that the move used.
// It is empty for an event that an earlier version of acs recorded, from
// before transitions had names.
// Override is `true` if the restrict list of the transition does not name
// the human that did it. Forced is `true` if a human skipped the validators.
// On and Evidence are set only when [Project.Poll] made the move: the
// trigger that fired, and the evidence its probe printed.
type TaskMoved struct {
	From       string `json:"from"`
	To         string `json:"to"`
	Transition string `json:"transition,omitempty"`
	Note       string `json:"note,omitempty"`
	Override   bool   `json:"override,omitempty"`
	Forced     bool   `json:"forced,omitempty"`
	On         string `json:"on,omitempty"`
	Evidence   string `json:"evidence,omitempty"`
}

// TaskNoted is the data of a task.noted event.
type TaskNoted struct {
	Text string `json:"text"`
}

// TaskAsked is the data of a task.asked event. The task goes from the
// active status From to the interrupt status To, of the given Kind.
// Question is the text of a [profile.InterruptDecision]. BlockedBy is the
// task that a [profile.InterruptTask] waits for.
// Override is `true` if the owner of From did not ask, and a human did.
type TaskAsked struct {
	Kind      string `json:"kind"`
	From      string `json:"from"`
	To        string `json:"to"`
	Question  string `json:"question,omitempty"`
	BlockedBy string `json:"blocked_by,omitempty"`
	Override  bool   `json:"override,omitempty"`
}

// TaskAnswered is the data of a task.answered event. The task returns from
// the interrupt status From to the status To that it asked from.
// Auto is `true` if the engine returned the task by itself, because the
// task named in the same [TaskAsked.BlockedBy] got a done status.
// Override is `true` if the coordinator did not answer, and a human did.
//
// Note is set when the return ran after an earlier [TaskReturnDeferred]: it
// names the deferral.
type TaskAnswered struct {
	From     string `json:"from"`
	To       string `json:"to"`
	Answer   string `json:"answer,omitempty"`
	Auto     bool   `json:"auto,omitempty"`
	Override bool   `json:"override,omitempty"`
	Note     string `json:"note,omitempty"`
}

// TaskReturnDeferred is the data of a task.return-deferred event. The task
// waits in the interrupt status From, and its return to the status To was
// refused because the owner of To is at its limit: Reason is the refusal.
// Answer is the text of the answer that asked for the return, if there was
// one. Auto is `true` if the engine tried the return by itself, because the
// task that the task waits for got a done status. The task stays in From,
// and the engine runs the return again when a slot frees.
type TaskReturnDeferred struct {
	From   string `json:"from"`
	To     string `json:"to"`
	Reason string `json:"reason"`
	Answer string `json:"answer,omitempty"`
	Auto   bool   `json:"auto,omitempty"`
}

// TaskEditText is the old and the new value of a text field that a
// [TaskEdited] event changed.
type TaskEditText struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// TaskEditBlockedBy is the old and the new blocker list that a [TaskEdited]
// event changed.
type TaskEditBlockedBy struct {
	From []string `json:"from,omitempty"`
	To   []string `json:"to,omitempty"`
}

// TaskEditPriority is the old and the new priority that a [TaskEdited]
// event changed. Either side is nil if the task had, or gets, no priority.
type TaskEditPriority struct {
	From *int `json:"from,omitempty"`
	To   *int `json:"to,omitempty"`
}

// TaskEdited is the data of a task.edited event: [Project.EditTask] changed
// the title, the body, the blockers or the priority of a task. Only the
// fields that changed are set. Each one names its old and its new value.
// The log keeps each version this way.
// Override is `true` if the owner of the status of the task did not make
// the edit, and a human did.
type TaskEdited struct {
	Title     *TaskEditText      `json:"title,omitempty"`
	Body      *TaskEditText      `json:"body,omitempty"`
	BlockedBy *TaskEditBlockedBy `json:"blocked_by,omitempty"`
	After     *TaskEditBlockedBy `json:"after,omitempty"`
	StackedOn *TaskEditText      `json:"stacked_on,omitempty"`
	Priority  *TaskEditPriority  `json:"priority,omitempty"`
	Override  bool               `json:"override,omitempty"`
}

// TaskAssumed is the data of a task.assumed event: an actor met a question
// with a safe default, took it, and recorded what it took and why, instead
// of stopping to ask.
type TaskAssumed struct {
	Text string `json:"text"`
}

// TaskAssumptionAcked is the data of a task.assumption-acked event: the
// human has seen the open assumptions of a task, named by their sequence
// numbers.
type TaskAssumptionAcked struct {
	Sequences []int `json:"sequences"`
}

// TaskAssumptionRejected is the data of a task.assumption-rejected event: the
// human has refused the assumption with sequence number Sequence, and Note
// says why.
type TaskAssumptionRejected struct {
	Sequence int    `json:"sequence"`
	Note     string `json:"note"`
}

// TaskAssumptionWithdrawn is the data of a task.assumption-withdrawn event:
// the assumption with sequence number Sequence no longer holds, and Note says
// why. The event's actor is the role that recorded the assumption, or the
// human.
type TaskAssumptionWithdrawn struct {
	Sequence int    `json:"sequence"`
	Note     string `json:"note"`
}

// ApprovalGiven is the data of an approval.given event. The event's actor is
// the approval kind that it satisfies: an `approval: human` validator counts
// only the events whose actor is human.
type ApprovalGiven struct {
	Note string `json:"note,omitempty"`
}

// CheckRan is the data of a check.ran event: one run of a check validator's
// command, whether it passed or failed. Output is the tail of the combined
// standard output and standard error: the last 20 lines, 2 KB at most.
type CheckRan struct {
	Command  string `json:"command"`
	Dir      string `json:"dir"`
	Commit   string `json:"commit,omitempty"`
	Pass     bool   `json:"pass"`
	ExitCode int    `json:"exit_code"`
	Duration string `json:"duration"`
	TimedOut bool   `json:"timed_out,omitempty"`
	// WaitedTooLong says that the engine stopped the command because it
	// reported a longer wait for its turn than a check can have.
	WaitedTooLong bool   `json:"waited_too_long,omitempty"`
	Output        string `json:"output,omitempty"`
}

// ActionRan is the data of an action.ran event: one run of a transition's
// action, whether it passed or failed. Workdir and Branch are set only when
// the action determines them: worktree.create sets Workdir, and
// branch.create sets Branch, and BranchFrom, the branch it started from.
// ClearWorkdir and ClearBranch are set instead
// when worktree.remove removes them. The task folds these onto itself, so
// they survive later transitions. Spawned and SpawnRef are set only by
// agent.spawn: Spawned is "started", "not started (ACS_BACKEND=none)",
// "found and woken" (ACS-140: the reused session it found took the wake
// message), "found" (a reused session, not woken: WakeError names why), or
// "found, not woken (ACS_BACKEND=none)" ([NoneBackend] never has a real
// session to wake). SpawnRef is the backend's reference to the session it
// started or found. Neither Spawned nor SpawnRef survives onto the task; a
// session.spawned event, added alongside action.ran whenever Spawned does
// not start with "found" (a fresh session), or when it is a reused one
// found under a reference the log did not already have (SpawnPrevRef,
// below), does that. SpawnPrevRef is set only for that last case: the
// reference the log had for the session before this run found it under
// SpawnRef instead, for example once a backend that restarted has
// renumbered every session it runs. WakeError is set only when agent.spawn
// attempted to wake a reused session and the delivery itself failed, or the
// backend has no way to wake one at all (see [Waker]); the attempt failing
// never fails the move itself, and [classifyEvent] still treats a "found"
// Spawned (with or without WakeError) as needing a human's or the
// coordinator's own attention, exactly as it did before agent.spawn ever
// tried to wake anything. Note is a short remark on a passing run:
// worktree.remove sets it when it removes a branch that was never pushed and
// has no commits of its own, and agent.spawn sets it to the
// [StartResult.Warning] of a session it started.
type ActionRan struct {
	Action       string `json:"action"`
	Pass         bool   `json:"pass"`
	Duration     string `json:"duration"`
	Error        string `json:"error,omitempty"`
	Note         string `json:"note,omitempty"`
	Workdir      string `json:"workdir,omitempty"`
	Branch       string `json:"branch,omitempty"`
	BranchFrom   string `json:"branch_from,omitempty"`
	ClearWorkdir bool   `json:"clear_workdir,omitempty"`
	ClearBranch  bool   `json:"clear_branch,omitempty"`
	Spawned      string `json:"spawned,omitempty"`
	SpawnRef     string `json:"spawn_ref,omitempty"`
	SpawnPrevRef string `json:"spawn_prev_ref,omitempty"`
	WakeError    string `json:"wake_error,omitempty"`

	// On, To and Transition name the triggered move that ran the action:
	// the trigger, the target status and the transition. They are empty
	// for an action of a move that a person or an agent made, and for an
	// attempt of a triggered move that a signal interrupted.
	On         string `json:"on,omitempty"`
	To         string `json:"to,omitempty"`
	Transition string `json:"transition,omitempty"`
}

// SessionStarted is the data of a session.started event: a harness's hook
// reported that a session on the task started. Version is the running
// binary's own [version.Version], empty for an event a version of acs
// before this field existed recorded. PID and PIDStarted identify the
// harness process that ACS_HARNESS_PID names (the launcher script execs the
// harness, so its own pid is the harness's) and the time the OS recorded as
// its start; both are zero for a session that did not start from a launcher
// script, and for an event an earlier version recorded.
type SessionStarted struct {
	SessionID  string    `json:"session_id,omitempty"`
	Cwd        string    `json:"cwd,omitempty"`
	Version    string    `json:"version,omitempty"`
	PID        int       `json:"pid,omitempty"`
	PIDStarted time.Time `json:"pid_started,omitzero"`
}

// SessionTurnStarted is the data of a session.turn-started event: a
// harness's hook reported that a session on the task began a turn. Text is
// the first line of the prompt, at most 120 characters. Origin is what gave
// the session the prompt; a log from an earlier version has none. The event
// is quiet for [Project.Wait]: a turn starting wakes nobody.
type SessionTurnStarted struct {
	SessionID string `json:"session_id,omitempty"`
	Cwd       string `json:"cwd,omitempty"`
	Text      string `json:"text,omitempty"`
	// TurnID is the harness's own ID of the turn that the prompt belongs to.
	TurnID string             `json:"turn_id,omitempty"`
	Origin harness.TurnOrigin `json:"origin,omitempty"`
}

// SessionPromptQueued is the data of a session.prompt-queued event: a
// harness's hook reported a prompt that was submitted while the session's
// turn was in flight. The prompt did not start a turn. The fields are those of
// [SessionTurnStarted]. The event is quiet for [Project.Wait] and does not
// change the session's state.
type SessionPromptQueued SessionTurnStarted

// turnData returns the data of a session.turn-started or a
// session.prompt-queued event. It decodes each into the type that a read of the
// log keeps for it, so that the data is not parsed again.
func turnData(e eventlog.Event) (SessionTurnStarted, error) {
	if e.ShortType() == TypeSessionPromptQueued {
		var queued SessionPromptQueued
		err := e.DecodeData(&queued)
		return SessionTurnStarted(queued), err
	}
	var started SessionTurnStarted
	err := e.DecodeData(&started)
	return started, err
}

// SessionStopped is the data of a session.stopped event: a harness's hook
// reported the end of a turn of a session on the task. MessageTail is the
// last 500 characters of the last assistant message, on however many lines
// the message itself had; [Describe] shows it on one line.
//
// Reason is empty for a turn that finished. [StopError] says that an error
// ended the turn, and MessageTail then holds the harness's text for the error.
// [StopInterrupted] says that something stopped the turn before it finished.
// No hook reports this, so the event is written at the next prompt of the
// session, immediately before the turn that the prompt starts.
//
// Background is the background work that the harness reported at the end of
// the turn, an empty list for none. It is nil, and absent from the event,
// when the harness reported nothing.
type SessionStopped struct {
	SessionID   string `json:"session_id,omitempty"`
	Cwd         string `json:"cwd,omitempty"`
	MessageTail string `json:"message_tail,omitempty"`
	Reason      string `json:"reason,omitempty"`

	Background *[]harness.BackgroundWork `json:"background,omitempty"`
}

// The values of [SessionStopped.Reason].
const (
	StopError       = "error"
	StopInterrupted = "interrupted"
)

// SessionEnded is the data of a session.ended event: a harness's hook
// reported that a session on the task ended.
type SessionEnded struct {
	SessionID string `json:"session_id,omitempty"`
	Cwd       string `json:"cwd,omitempty"`
	Reason    string `json:"reason,omitempty"`
}

// SessionWaiting is the data of a session.waiting event: a harness's hook
// reported that a session on the task waits for a human in its own window,
// for example a permission prompt. A report of the dialog itself gives Kind
// and Tool, the tool that the dialog is about. Every other report gives
// Message, the harness's own text for what it waits for.
type SessionWaiting struct {
	SessionID string           `json:"session_id,omitempty"`
	Cwd       string           `json:"cwd,omitempty"`
	Message   string           `json:"message,omitempty"`
	Tool      string           `json:"tool,omitempty"`
	Kind      harness.WaitKind `json:"kind,omitempty"`
}

// Waits returns the words that say what the session waits for, from Kind and
// Tool, for example "waits for a permission to use Bash". It is empty when
// the event has no kind that this version knows.
func (w SessionWaiting) Waits() string {
	switch w.Kind {
	case harness.WaitPermission:
		return "waits for a permission to use " + w.Tool
	case harness.WaitPlan:
		return "waits for the approval of its plan"
	case harness.WaitQuestion:
		return "waits for an answer to its question"
	}
	return ""
}

// Text returns what a view shows for the wait: [SessionWaiting.Waits], or
// Message when that is empty.
func (w SessionWaiting) Text() string {
	return cmp.Or(w.Waits(), w.Message)
}

// SessionUnwatched is the data of a session.unwatched event: a session
// whose agent type watches ([profile.Agent.Watch]) had its Stop hook refuse
// its stop once for having no live wait armed, and it ended its turn again
// with still none. The event's own actor names the agent type and the
// session, like every other session.* event; the project is its subject,
// like [SessionStarted] and its siblings for a session with no task.
// [Project.needsYou] shows a line for the agent type until a later live
// wait, checked at render time, clears it.
type SessionUnwatched struct {
	SessionID string `json:"session_id,omitempty"`
}

// SessionCommandRefused is the data of a session.command-refused event:
// [Hook] refused a shell command of the session before it ran, because the
// entry Name of forbidden_commands matched it. Command is the text of the
// command, at most [refusedCommandMax] characters.
type SessionCommandRefused struct {
	SessionID string `json:"session_id,omitempty"`
	Name      string `json:"name"`
	Command   string `json:"command"`
}

// SessionSpawned is the data of a session.spawned event: [Project.Spawn]
// started a session for the task, as opposed to finding one that already
// runs. Agent is the agent type that owns the session, Name is its
// [SpawnPlan.SessionName], Backend and Ref identify it the way its
// [Backend] does, Cwd is the directory it started in, from
// [Project.SpawnCwd], and Group is the workspace group name the session
// joined, empty if it started ungrouped. PromptHash is the SHA-256 (hex)
// of the composed prompt the session started with, empty only for an
// event a version of acs before the stale-prompt notice recorded.
// CompactAt is the agent type's own compact_at at the moment of the spawn,
// 0 if the profile set none. Reused is true when [Project.decideAndSpawn]'s
// own instance: reuse path wrote this event, not because it started a new
// session, but because [Backend.Find] found the task's already-recorded
// session under a reference the log did not have yet — a backend that
// restarted, for example, can renumber every session it runs. The fold of a
// Reused event updates the reference of the session it already has for
// Agent in place, rather than adding a second one; see [State.apply]'s own
// TypeSessionSpawned case.
//
// Warning is [StartResult.Warning]: what failed in a start that made the
// session.
//
// Resumed is true when acs started this session over the same harness session
// as a dead or unreachable one, for a project role ([Project.decideAndStart])
// or for a task ([Project.startOrRevive]), instead of a new conversation.
// SessionID is that harness session's own ID, the one
// [harness.Harness.Resume] was asked to continue.
type SessionSpawned struct {
	Agent      string `json:"agent"`
	Name       string `json:"name"`
	Backend    string `json:"backend"`
	Ref        string `json:"ref"`
	Cwd        string `json:"cwd,omitempty"`
	Group      string `json:"group,omitempty"`
	PromptHash string `json:"prompt_hash,omitempty"`
	CompactAt  int    `json:"compact_at,omitempty"`
	Reused     bool   `json:"reused,omitempty"`
	Resumed    bool   `json:"resumed,omitempty"`
	SessionID  string `json:"session_id,omitempty"`
	Warning    string `json:"warning,omitempty"`
}

// SessionPromptAcked is the data of a session.prompt-acked event: `acs
// prompt --ack`, run inside the session itself, recorded that it has read
// its prompt's latest change. Agent is the session's own agent type.
// OldHash is the reference hash before the acknowledgement (the
// [SessionSpawned] hash, or an earlier ack's NewHash); NewHash is the
// prompt composed at the moment of the acknowledgement, which becomes the
// session's new reference.
type SessionPromptAcked struct {
	Agent   string `json:"agent"`
	OldHash string `json:"old_hash"`
	NewHash string `json:"new_hash"`
}

// SessionClosed is the data of a session.closed event: the agents.close
// action asked a session's [Backend] to close it, or a spawn attempt's own
// backend call failed before a session ever existed to close. Result is one
// of [CloseClosed], [CloseGone] or [CloseCannotClose] for the former; none
// of the three is a failure. It is [CloseFailed] for the latter, which is
// how a failed spawn attempt is a failure. Ref is empty for [CloseFailed]:
// the backend never returned one.
type SessionClosed struct {
	Backend string `json:"backend"`
	Ref     string `json:"ref"`
	Result  string `json:"result"`
}

// A Session is one agent session that [Project.Spawn] started for a task,
// folded from its session.spawned event. Closed and Result come from a later
// session.closed event that names the same Backend and Ref, if there is one.
// PromptHash is the session.spawned event's own PromptHash, empty for one an
// earlier version of acs recorded, or for a session a human started by
// hand: [Project.CheckStalePrompt] and `acs show` treat that emptiness as
// "nothing to check," not as staleness. AckedHash is the NewHash of the
// most recent session.prompt-acked event that names this session's agent,
// empty until `acs prompt --ack` runs once; while it is empty, PromptHash
// is the session's own reference for comparison, and AckedHash afterward.
// SpawnStatus is the status of the task whose prompt the session was last
// given. [State.apply] sets it to the status of the task at the
// session.spawned event. A later move or answer whose agent.spawn started or
// found the session replaces it with the destination. [Project.State] then
// keeps only a status that the agent owns; see [ownSpawnStatuses].
type Session struct {
	Agent      string
	Name       string
	Backend    string
	Ref        string
	Closed     bool
	Result     string
	PromptHash string
	AckedHash  string
	AckedAt    time.Time

	// ResumedFrom is the harness session ID that this session continues:
	// set when acs resumed a dead session, "" for a session that started
	// fresh.
	ResumedFrom string

	SpawnStatus string

	// recordedSpawnStatus is the spawn status that the log records, before
	// [ownSpawnStatuses] replaces it with a status that the agent owns.
	recordedSpawnStatus string

	// actionAt is the time of the latest agent.spawn event of the session,
	// which the status change of the same append shares. The log records a
	// session.spawned event before that change.
	actionAt time.Time
}

// spawnActionRan notes which session the agent.spawn event d, recorded at
// at, started or found.
func (t *Task) spawnActionRan(d ActionRan, at time.Time) {
	for i := len(t.Sessions) - 1; i >= 0; i-- {
		if s := &t.Sessions[i]; !s.Closed && s.Ref == d.SpawnRef {
			s.actionAt = at
			return
		}
	}
}

// settleSpawnStatus applies a status change of t, a move or an answer, to its
// sessions. to is the new status, and at is the time of the change. A session
// whose agent.spawn event has that time gets to as its SpawnStatus.
func (t *Task) settleSpawnStatus(to string, at time.Time) {
	for i := range t.Sessions {
		if s := &t.Sessions[i]; s.actionAt.Equal(at) {
			s.SpawnStatus, s.recordedSpawnStatus, s.actionAt = to, to, time.Time{}
		}
	}
}

// spawnStatus returns the SpawnStatus of the latest session of agent, "" if
// the log records none.
func (t *Task) spawnStatus(agent string) string {
	for i := len(t.Sessions) - 1; i >= 0; i-- {
		if t.Sessions[i].Agent == agent {
			return t.Sessions[i].SpawnStatus
		}
	}
	return ""
}

// spawnStatusAt returns the SpawnStatus of the session of agent that the
// session.spawned event seq started. An event that only moved a session to
// a new reference started none, and then the latest session of agent
// applies.
func (t *Task) spawnStatusAt(agent string, seq int) string {
	if i := slices.Index(t.spawnSeqs, seq); i >= 0 {
		return t.Sessions[i].SpawnStatus
	}
	return t.spawnStatus(agent)
}

// resumedFrom returns the harness session ID that d continues, "" for a
// session that started fresh.
func resumedFrom(d SessionSpawned) string {
	if d.Resumed {
		return d.SessionID
	}
	return ""
}

// ReferenceHash returns the hash a live session of s must currently match:
// AckedHash if `acs prompt --ack` has run at least once for it, PromptHash
// otherwise. ok is false if s never got a PromptHash at all: a session a
// human started by hand, or one a version of acs before the stale-prompt
// notice started.
func (s Session) ReferenceHash() (hash string, ok bool) {
	if s.AckedHash != "" {
		return s.AckedHash, true
	}
	return s.PromptHash, s.PromptHash != ""
}

// ReferenceSince returns when s's current [Session.ReferenceHash] was set:
// AckedAt if it has one, the session's own spawnedAt otherwise. Callers
// that need the spawn time pass it in, since [Session] itself does not
// carry it (see [spawnRecord], which does, for the view layer).
func (s Session) ReferenceSince(spawnedAt time.Time) time.Time {
	if !s.AckedAt.IsZero() {
		return s.AckedAt
	}
	return spawnedAt
}

// TaskLinked is the data of a task.linked event: an outside reference of the
// task, such as its pull request. Kind is a free lower-case word; the engine
// gives it no meaning of its own. A later link of the same kind replaces the
// earlier one.
type TaskLinked struct {
	Kind string `json:"kind"`
	URL  string `json:"url"`
}

// TaskLabeled is the data of a task.labeled event: [Project.CreateTask] or
// [Project.EditTask] set or removed one or more labels of a task. Labels is
// the task's full label map after the change, not a delta: a task has at
// most one value per name, so the event that changes any name carries every
// other name unchanged. The engine gives a label no meaning of its own, but
// a trigger's probe or a check's script can read one back from an
// ACS_LABEL_<NAME> environment variable (see [Project.probeEnv]). A label
// is not a content event: it does not make an approval stale.
// Override is `true` if the owner of the status of the task did not make
// the change, and a human did.
type TaskLabeled struct {
	Labels   map[string]string `json:"labels,omitempty"`
	Override bool              `json:"override,omitempty"`
}

// contentEventVerbs names the verb that a stale-approval message uses for
// each content event: an event that changes what a task says. An approval,
// a check result, a link, a session event, and an ask or its answer are not
// content events, because they record something about the task without
// changing it. [isContentEvent] decides, per event, whether one of these
// types actually is a content event this time; this map only gives the verb.
var contentEventVerbs = map[string]string{
	TypeTaskNoted:  "noted",
	TypeTaskEdited: "edited",
}

// isContentEvent reports whether e changes what a task says, so that it
// makes an earlier approval stale. A task.noted event always does. A
// task.edited event does only if it changes the title, the body or the
// blockers: a priority change alone does not change what the task says, so
// it does not stale an approval by itself.
func isContentEvent(e eventlog.Event) bool {
	switch e.ShortType() {
	case TypeTaskNoted:
		return true
	case TypeTaskEdited:
		var d TaskEdited
		if err := e.DecodeData(&d); err != nil {
			return false
		}
		return d.Title != nil || d.Body != nil || d.BlockedBy != nil
	}
	return false
}

// clonePriority returns a copy of p, or nil.
func clonePriority(p *int) *int {
	if p == nil {
		return nil
	}
	n := *p
	return &n
}

// priorityNotePattern matches the "priority: N" note convention that stood
// in for a priority field before the engine had one.
var priorityNotePattern = regexp.MustCompile(`^priority: *([0-9]+)`)

// parsePriorityNote reads a "priority: N" note as [priorityNotePattern]
// does, and returns the number it names. ok is false if text does not
// match.
func parsePriorityNote(text string) (n int, ok bool) {
	m := priorityNotePattern.FindStringSubmatch(text)
	if m == nil {
		return 0, false
	}
	n, err := strconv.Atoi(m[1])
	if err != nil {
		return 0, false
	}
	return n, true
}

// A Task is the current state of one task.
type Task struct {
	// spawnSeqs holds the sequence of the session.spawned event of each
	// element of Sessions.
	spawnSeqs []int

	ID        string
	Title     string
	Type      string
	Workflow  string
	Status    string
	BlockedBy []string
	After     []string // the IDs of the tasks that this task finishes after
	StackedOn string   // the ID of the base task, or empty
	Body      string
	Priority  *int // nil if the task has no priority
	Created   time.Time
	Since     time.Time
	SinceSeq  int
	// StayStatus and StayCount describe the stays of the task: the status of
	// the current one, and how many the task has had. An interrupt opens no
	// stay, and a return from it is not a new one.
	StayStatus string
	StayCount  int
	LastNote   string
	ReturnTo   string // the status to return to, while an interrupt status is current
	WaitingOn  string // the task that a task interrupt waits for

	// Deferred is the return that the limit refused and the engine runs
	// again when a slot frees, nil if the task has none.
	Deferred *DeferredReturn

	// priorityTouched is true once task.created or task.edited has set the
	// priority field, even to clear it. While it is false, [State.apply]
	// bridges Priority from the latest "priority: N" note instead: the log
	// that existed before the field did, read the same way [d06] describes.
	// A note of that form gets no meaning once priorityTouched is true.
	priorityTouched bool

	// recordedWorkflow is the workflow name that the log holds for the
	// task: the one in task.created, or in the newest event that carries
	// one. It differs from Workflow once [Project.fold] reads a former name
	// as the renamed workflow.
	recordedWorkflow string

	// WaitingSince is the time of the last report that a session on this task
	// waits for a human in its own window, zero if no report stands. It does
	// not say that the session still waits: a tool use leaves it set. Use
	// [Project.Waits] for that. WaitingAgent is the actor of that
	// session.waiting event, WaitingMessage its [SessionWaiting.Text],
	// WaitingWords its [SessionWaiting.Waits], and WaitingSession the ID of
	// the session. A later session.stopped, session.ended, or any other event
	// from WaitingAgent on this task clears all five, a queued prompt
	// excepted; so does any move of the task itself, whoever moves it.
	WaitingSince   time.Time
	WaitingAgent   string
	WaitingMessage string
	WaitingWords   string
	WaitingSession string

	Workdir     string            // the task's git worktree, from the worktree.create action
	Branch      string            // the task's git branch, from the branch.create action
	BranchFrom  string            // the branch that Branch started from, from the branch.create action
	Links       map[string]string // outside references of the task, by kind, from acs link
	Labels      map[string]string // the task's labels, name to value, from acs create/edit --label
	Approvals   map[string]*taskApproval
	Sessions    []Session // the task's spawned sessions, folded from session.spawned and session.closed
	Assumptions []*Assumption

	// events are the raw events of the task; [Task.Events] is the way to
	// read them. src gives the ones that a saved state did not hold.
	events []eventlog.Event
	src    *eventSource

	// hooks is the hook state of the task's sessions.
	hooks hookFold

	// facts are what the fold keeps of the events, so that the readers of the
	// sessions, the stale mark, the open question and the last note need no raw
	// event.
	facts eventFacts
}

// An Assumption is one default that an actor took on a task instead of
// asking, from a task.assumed event. Acked is true once a human has
// acknowledged it with a task.assumption-acked event that names its Seq.
// Rejected is true once a human has refused it with a
// task.assumption-rejected event. Withdrawn is true once a
// task.assumption-withdrawn event closed it, and WithdrawnBy is the actor of
// that event. Note is the reason of a rejection or of a withdrawal.
type Assumption struct {
	Seq         int
	Actor       string
	Text        string
	Acked       bool
	Rejected    bool
	Withdrawn   bool
	WithdrawnBy string
	Note        string
}

// The states of an [Assumption], as [Assumption.State] gives them.
const (
	AssumptionOpen      = "open"
	AssumptionAcked     = "acknowledged"
	AssumptionRejected  = "rejected"
	AssumptionWithdrawn = "withdrawn"
)

// State is open, or the word for what closed the assumption.
func (a *Assumption) State() string {
	switch {
	case a.Acked:
		return AssumptionAcked
	case a.Rejected:
		return AssumptionRejected
	case a.Withdrawn:
		return AssumptionWithdrawn
	}
	return AssumptionOpen
}

// OpenAssumptions returns t's assumptions that are not acknowledged, rejected
// or withdrawn, in the order they were taken.
func (t *Task) OpenAssumptions() []*Assumption {
	var open []*Assumption
	for _, a := range t.Assumptions {
		if a.State() == AssumptionOpen {
			open = append(open, a)
		}
	}
	return open
}

// Assumption returns t's assumption with sequence number seq, or nil if it
// has none with that sequence.
func (t *Task) Assumption(seq int) *Assumption {
	for _, a := range t.Assumptions {
		if a.Seq == seq {
			return a
		}
	}
	return nil
}

// openAssumption is the assumption that an event of the log can close: the
// first close wins. A binary that does not know a kind of close can write a
// second one.
func (t *Task) openAssumption(seq int) *Assumption {
	if a := t.Assumption(seq); a != nil && a.State() == AssumptionOpen {
		return a
	}
	return nil
}

// A DeferredReturn is a return from an interrupt status that a limit
// refused: see [TaskReturnDeferred]. Seq is the sequence number of the event
// of the first deferral, which gives the order in which the engine runs
// deferred returns.
type DeferredReturn struct {
	Seq    int
	Reason string
	Answer string
	Auto   bool
}

// OpensStay reports whether a move into status to, by the transition called
// transition, opens a new stay in a task whose current stay is in stayStatus.
// A move that names a transition always does; a move without one does only
// when it changes the status. The fold, the session launcher and the trace
// exporter all use it, so the stay IDs they name cannot differ.
func OpensStay(stayStatus, to, transition string) bool {
	return to != stayStatus || transition != ""
}

// StayOrdinalOnMove returns the ordinal of the stay that t is in after a move
// into status to by the transition called transition, counted from 1. The
// session launcher names this stay before the move is logged.
func (t *Task) StayOrdinalOnMove(to, transition string) int {
	if OpensStay(t.StayStatus, to, transition) {
		return t.StayCount + 1
	}
	return t.StayCount
}

// clearWaiting drops the report of a wait, [Task.WaitingSince] and the fields
// that go with it: the task is no longer known to wait for a human.
func (t *Task) clearWaiting() {
	t.WaitingSince, t.WaitingAgent, t.WaitingMessage = time.Time{}, "", ""
	t.WaitingWords, t.WaitingSession = "", ""
}

// taskApproval is the most recent approval.given event for one actor kind
// since the task entered its current status, and the content event that
// canceled it, if any.
type taskApproval struct {
	Given  eventlog.Event
	Stale  eventlog.Event
	Staled bool
}

// ApprovedSince reports whether kind's approval since the task entered its
// current status still counts.
func (t *Task) ApprovedSince(kind string) bool {
	a, ok := t.Approvals[kind]
	return ok && !a.Staled
}

// StaleApproval returns kind's approval.given event and the content event
// that canceled it, since the task entered its current status. ok is false
// if there is no such approval, or if it still counts.
func (t *Task) StaleApproval(kind string) (given, stale eventlog.Event, ok bool) {
	a, exists := t.Approvals[kind]
	if !exists || !a.Staled {
		return eventlog.Event{}, eventlog.Event{}, false
	}
	return a.Given, a.Stale, true
}

// staleApprovals cancels every approval on t whose actor differs from the
// actor of content event e: an approval counts only if no later event with
// the task as its subject has a different actor, and a later event from the
// approver itself does not cancel it.
func (t *Task) staleApprovals(e eventlog.Event) {
	for kind, a := range t.Approvals {
		if !a.Staled && kind != e.Actor {
			t.Approvals[kind] = &taskApproval{Given: a.Given, Stale: e, Staled: true}
		}
	}
}

// A State is the current state of a project: the fold of its full log.
type State struct {
	Tasks map[string]*Task
	Order []string

	// events are the raw events of the state; [State.Events] is the way to
	// read them. src gives the ones that a saved state did not hold.
	events []eventlog.Event
	src    *eventSource

	// lastSeq is the sequence of the last event that the state applied or that
	// a saved state covers.
	lastSeq int

	// projectHooks is the hook state of the sessions that have no task.
	projectHooks hookFold

	// adopted and adoptedAt are the version that the project last adopted and
	// the time of the event that recorded it; see [State.AdoptedVersion].
	adopted   string
	adoptedAt time.Time

	// unwatched maps an actor to the time of its last turn end that left no
	// wait armed; see [Project.unwatchedSince].
	unwatched map[string]time.Time
}

// Task returns the task id, or an error if there is no such task.
func (s *State) Task(id string) (*Task, error) {
	t, ok := s.Tasks[id]
	if !ok {
		return nil, fmt.Errorf("task %s does not exist", id)
	}
	return t, nil
}

// Blocks returns the tasks that declare id as a blocker, in board order.
func (s *State) Blocks(id string) []string {
	var out []string
	for _, tid := range s.Order {
		if slices.Contains(s.Tasks[tid].BlockedBy, id) {
			out = append(out, tid)
		}
	}
	return out
}

// StackedBy returns the tasks that are stacked on id, in board order.
func (s *State) StackedBy(id string) []string {
	var out []string
	for _, tid := range s.Order {
		if s.Tasks[tid].StackedOn == id {
			out = append(out, tid)
		}
	}
	return out
}

// AwaitedBy returns the tasks that list id in after, in board order.
func (s *State) AwaitedBy(id string) []string {
	var out []string
	for _, tid := range s.Order {
		if slices.Contains(s.Tasks[tid].After, id) {
			out = append(out, tid)
		}
	}
	return out
}

// A FoldError is what [Fold] returns when an event does not agree with the
// state that the events before it made. Seq is the event's 1-based
// position in log order, the same number [eventlog.Event.Seq] gives once
// the log holds it, and Type is its short type: enough for a caller to
// name the line without re-parsing the message, and what
// [Project.explainFold] adds the physical BOARD.log line number to.
type FoldError struct {
	Seq  int
	Type string
	Err  error
}

// Error returns "event SEQ (TYPE): ERR".
func (e *FoldError) Error() string {
	return fmt.Sprintf("event %d (%s): %v", e.Seq, e.Type, e.Err)
}

// Unwrap returns the error that applying the event gave.
func (e *FoldError) Unwrap() error { return e.Err }

// Fold returns the state that the events make, in log order.
func Fold(events []eventlog.Event) (*State, error) {
	s := &State{Tasks: map[string]*Task{}, events: events}
	for i, e := range events {
		if err := s.apply(e); err != nil {
			return nil, &FoldError{Seq: i + 1, Type: e.ShortType(), Err: err}
		}
	}
	return s, nil
}

// checkAppend applies each event of added to s, in order, as [Fold] would
// once BOARD.log held them, and returns the same kind of [*FoldError] that
// [Fold] would give if one of them does not agree with the state before it. It
// is the guard that stops a command from writing a line that the fold itself
// would refuse: [Project.transactTimeout] calls it on every event a write
// builds, right before the log would otherwise hold it.
//
// The events carry the time and the sequence that the log gives them.
// checkAppend also adds them to the events of s, and gives the sessions of their
// tasks the status that [Project.State] gives them. On success, s is thus the
// state that [Project.State] would return after the write.
func (p *Project) checkAppend(s *State, added []eventlog.Event) error {
	for _, e := range added {
		if err := s.apply(e); err != nil {
			return &FoldError{Seq: e.Seq(), Type: e.ShortType(), Err: err}
		}
		s.events = append(s.events, e)
	}
	for _, e := range added {
		if t := s.Tasks[e.Subject]; t != nil {
			if w := p.Profile.Workflows[t.Workflow]; w != nil {
				ownSpawnStatuses(t, w)
			}
		}
	}
	return nil
}

func (s *State) apply(e eventlog.Event) error {
	s.lastSeq = e.Seq()
	s.applyProjectFacts(e)
	if t := s.Tasks[e.Subject]; t != nil && e.Workflow != "" {
		t.Workflow = e.Workflow
		t.recordedWorkflow = e.Workflow
	}
	switch e.ShortType() {
	case TypeTaskCreated:
		var d TaskCreated
		if err := e.DecodeData(&d); err != nil {
			return err
		}
		if _, dup := s.Tasks[d.ID]; dup {
			return fmt.Errorf("task %s already exists", d.ID)
		}
		s.Tasks[d.ID] = &Task{
			ID: d.ID, Title: d.Title, Type: d.Type, Workflow: d.Workflow, recordedWorkflow: d.Workflow,
			Status: d.Status, BlockedBy: slices.Clone(d.BlockedBy), After: slices.Clone(d.After), StackedOn: d.StackedOn,
			Body: d.Body, Priority: clonePriority(d.Priority),
			Created: e.Time, Since: e.Time, SinceSeq: e.Seq(), StayStatus: d.Status, StayCount: 1,
			Links:           map[string]string{},
			Labels:          map[string]string{},
			Approvals:       map[string]*taskApproval{},
			priorityTouched: d.Priority != nil,
		}
		s.Tasks[d.ID].record(e)
		s.Order = append(s.Order, d.ID)
	case TypeTaskMoved:
		var d TaskMoved
		if err := e.DecodeData(&d); err != nil {
			return err
		}
		t, err := s.Task(e.Subject)
		if err != nil {
			return err
		}
		if t.Status != d.From {
			return fmt.Errorf("task %s is in %s, not %s", t.ID, t.Status, d.From)
		}
		t.Status, t.Since, t.SinceSeq = d.To, e.Time, e.Seq()
		t.settleSpawnStatus(d.To, e.Time)
		if OpensStay(t.StayStatus, d.To, d.Transition) {
			t.StayStatus, t.StayCount = d.To, t.StayCount+1
		}
		t.Deferred = nil
		t.Approvals = map[string]*taskApproval{}
		t.clearWaiting()
		t.record(e)
	case TypeTaskNoted:
		var d TaskNoted
		if err := e.DecodeData(&d); err != nil {
			return err
		}
		t, err := s.Task(e.Subject)
		if err != nil {
			return err
		}
		t.LastNote = d.Text
		if !t.priorityTouched {
			if n, ok := parsePriorityNote(d.Text); ok {
				t.Priority = &n
			}
		}
		t.record(e)
	case TypeTaskAsked:
		var d TaskAsked
		if err := e.DecodeData(&d); err != nil {
			return err
		}
		t, err := s.Task(e.Subject)
		if err != nil {
			return err
		}
		if t.Status != d.From {
			return fmt.Errorf("task %s is in %s, not %s", t.ID, t.Status, d.From)
		}
		t.Status, t.Since, t.SinceSeq = d.To, e.Time, e.Seq()
		t.settleSpawnStatus(d.To, e.Time)
		t.ReturnTo, t.WaitingOn = d.From, d.BlockedBy
		t.Deferred = nil
		t.Approvals = map[string]*taskApproval{}
		t.clearWaiting()
		if d.Question != "" {
			t.LastNote = d.Question
		}
		t.record(e)
	case TypeTaskAnswered:
		var d TaskAnswered
		if err := e.DecodeData(&d); err != nil {
			return err
		}
		t, err := s.Task(e.Subject)
		if err != nil {
			return err
		}
		if t.Status != d.From {
			return fmt.Errorf("task %s is in %s, not %s", t.ID, t.Status, d.From)
		}
		t.Status, t.Since, t.SinceSeq = d.To, e.Time, e.Seq()
		t.settleSpawnStatus(d.To, e.Time)
		t.ReturnTo, t.WaitingOn = "", ""
		t.Deferred = nil
		t.Approvals = map[string]*taskApproval{}
		t.clearWaiting()
		if d.Answer != "" {
			t.LastNote = d.Answer
		}
		t.record(e)
	case TypeTaskReturnDeferred:
		var d TaskReturnDeferred
		if err := e.DecodeData(&d); err != nil {
			return err
		}
		t, err := s.Task(e.Subject)
		if err != nil {
			return err
		}
		if t.Status != d.From || t.ReturnTo != d.To {
			return fmt.Errorf("task %s is in %s, waiting to return to %s, not %s to %s", t.ID, t.Status, t.ReturnTo, d.From, d.To)
		}
		if t.Deferred == nil {
			t.Deferred = &DeferredReturn{Seq: e.Seq(), Auto: d.Auto}
		}
		t.Deferred.Reason = d.Reason
		if d.Answer != "" {
			t.Deferred.Answer = d.Answer
		}
		if d.Answer != "" {
			t.LastNote = d.Answer
		}
		t.record(e)
	case TypeTaskEdited:
		var d TaskEdited
		if err := e.DecodeData(&d); err != nil {
			return err
		}
		t, err := s.Task(e.Subject)
		if err != nil {
			return err
		}
		if d.Title != nil {
			t.Title = d.Title.To
		}
		if d.Body != nil {
			t.Body = d.Body.To
		}
		if d.BlockedBy != nil {
			t.BlockedBy = slices.Clone(d.BlockedBy.To)
		}
		if d.After != nil {
			t.After = slices.Clone(d.After.To)
		}
		if d.StackedOn != nil {
			t.StackedOn = d.StackedOn.To
		}
		if d.Priority != nil {
			t.Priority = clonePriority(d.Priority.To)
			t.priorityTouched = true
		}
		t.record(e)
	case TypeTaskAssumed:
		var d TaskAssumed
		if err := e.DecodeData(&d); err != nil {
			return err
		}
		t, err := s.Task(e.Subject)
		if err != nil {
			return err
		}
		t.Assumptions = append(t.Assumptions, &Assumption{Seq: e.Seq(), Actor: e.Actor, Text: d.Text})
		t.record(e)
	case TypeTaskAssumptionAcked:
		var d TaskAssumptionAcked
		if err := e.DecodeData(&d); err != nil {
			return err
		}
		t, err := s.Task(e.Subject)
		if err != nil {
			return err
		}
		for _, seq := range d.Sequences {
			if a := t.openAssumption(seq); a != nil {
				a.Acked = true
			}
		}
		t.record(e)
	case TypeTaskAssumptionRejected:
		var d TaskAssumptionRejected
		if err := e.DecodeData(&d); err != nil {
			return err
		}
		t, err := s.Task(e.Subject)
		if err != nil {
			return err
		}
		if a := t.openAssumption(d.Sequence); a != nil {
			a.Rejected, a.Note = true, d.Note
		}
		t.record(e)
	case TypeTaskAssumptionWithdrawn:
		var d TaskAssumptionWithdrawn
		if err := e.DecodeData(&d); err != nil {
			return err
		}
		t, err := s.Task(e.Subject)
		if err != nil {
			return err
		}
		if a := t.openAssumption(d.Sequence); a != nil {
			a.Withdrawn, a.WithdrawnBy, a.Note = true, e.Actor, d.Note
		}
		t.record(e)
	case TypeApprovalGiven:
		var d ApprovalGiven
		if err := e.DecodeData(&d); err != nil {
			return err
		}
		t, err := s.Task(e.Subject)
		if err != nil {
			return err
		}
		t.Approvals[e.Actor] = &taskApproval{Given: e}
		t.record(e)
	case TypeCheckRan:
		var d CheckRan
		if err := e.DecodeData(&d); err != nil {
			return err
		}
		t, err := s.Task(e.Subject)
		if err != nil {
			return err
		}
		t.record(e)
	case TypeActionRan:
		var d ActionRan
		if err := e.DecodeData(&d); err != nil {
			return err
		}
		t, err := s.Task(e.Subject)
		if err != nil {
			return err
		}
		applyActionResult(t, d)
		if d.Action == "agent.spawn" && d.SpawnRef != "" {
			t.spawnActionRan(d, e.Time)
		}
		t.record(e)
	case TypeTaskLinked:
		var d TaskLinked
		if err := e.DecodeData(&d); err != nil {
			return err
		}
		t, err := s.Task(e.Subject)
		if err != nil {
			return err
		}
		t.Links[d.Kind] = d.URL
		t.record(e)
	case TypeTaskLabeled:
		var d TaskLabeled
		if err := e.DecodeData(&d); err != nil {
			return err
		}
		t, err := s.Task(e.Subject)
		if err != nil {
			return err
		}
		t.Labels = maps.Clone(d.Labels)
		if t.Labels == nil {
			t.Labels = map[string]string{}
		}
		t.record(e)
	case TypeSessionSpawned:
		if e.Subject == "" {
			break // a project session's own spawn: nothing to fold onto a task
		}
		var d SessionSpawned
		if err := e.DecodeData(&d); err != nil {
			return err
		}
		t, err := s.Task(e.Subject)
		if err != nil {
			return err
		}
		updated := false
		if d.Reused {
			for i := len(t.Sessions) - 1; i >= 0; i-- {
				if t.Sessions[i].Agent == d.Agent && !t.Sessions[i].Closed {
					t.Sessions[i].Backend, t.Sessions[i].Ref = d.Backend, d.Ref
					updated = true
					break
				}
			}
		}
		if !updated {
			t.Sessions = append(t.Sessions, Session{
				Agent: d.Agent, Name: d.Name, Backend: d.Backend, Ref: d.Ref, PromptHash: d.PromptHash,
				ResumedFrom: resumedFrom(d), SpawnStatus: t.Status, recordedSpawnStatus: t.Status,
			})
			t.spawnSeqs = append(t.spawnSeqs, e.Seq())
		}
		t.record(e)
	case TypeSessionPromptAcked:
		if e.Subject == "" {
			break // a project session's own ack: nothing to fold onto a task
		}
		var d SessionPromptAcked
		if err := e.DecodeData(&d); err != nil {
			return err
		}
		t, err := s.Task(e.Subject)
		if err != nil {
			return err
		}
		for i := len(t.Sessions) - 1; i >= 0; i-- {
			if t.Sessions[i].Agent == d.Agent {
				t.Sessions[i].AckedHash, t.Sessions[i].AckedAt = d.NewHash, e.Time
				break
			}
		}
		t.record(e)
	case TypeSessionClosed:
		if e.Subject == "" {
			break // a project session's own close: nothing to fold onto a task
		}
		var d SessionClosed
		if err := e.DecodeData(&d); err != nil {
			return err
		}
		t, err := s.Task(e.Subject)
		if err != nil {
			return err
		}
		foldSessionClosed(t, e, d)
	case TypeSessionStarted:
		if e.Subject == "" {
			break // a project session's hook: nothing to fold onto a task
		}
		var d SessionStarted
		if err := e.DecodeData(&d); err != nil {
			return err
		}
		t, err := s.Task(e.Subject)
		if err != nil {
			return err
		}
		t.record(e)
	case TypeSessionTurnStarted, TypeSessionPromptQueued:
		if e.Subject == "" {
			break
		}
		if _, err := turnData(e); err != nil {
			return err
		}
		t, err := s.Task(e.Subject)
		if err != nil {
			return err
		}
		t.record(e)
	case TypeSessionStopped:
		if e.Subject == "" {
			break
		}
		var d SessionStopped
		if err := e.DecodeData(&d); err != nil {
			return err
		}
		t, err := s.Task(e.Subject)
		if err != nil {
			return err
		}
		t.record(e)
	case TypeSessionEnded:
		if e.Subject == "" {
			break
		}
		var d SessionEnded
		if err := e.DecodeData(&d); err != nil {
			return err
		}
		t, err := s.Task(e.Subject)
		if err != nil {
			return err
		}
		t.record(e)
	case TypeSessionWaiting:
		if e.Subject == "" {
			break
		}
		var d SessionWaiting
		if err := e.DecodeData(&d); err != nil {
			return err
		}
		t, err := s.Task(e.Subject)
		if err != nil {
			return err
		}
		t.WaitingSince, t.WaitingAgent, t.WaitingMessage = e.Time, e.Actor, d.Text()
		t.WaitingWords, t.WaitingSession = d.Waits(), e.ActorSession
		t.record(e)
	case TypeSessionCommandRefused:
		if e.Subject == "" {
			break
		}
		var d SessionCommandRefused
		if err := e.DecodeData(&d); err != nil {
			return err
		}
		t, err := s.Task(e.Subject)
		if err != nil {
			return err
		}
		t.record(e)
	}
	// Every event goes to hookFold.apply: an event of a session ends that
	// session's wait in its tail.
	if e.Subject == "" {
		s.projectHooks.apply(e)
	} else if t, ok := s.Tasks[e.Subject]; ok {
		t.hooks.apply(e)
	}
	if isContentEvent(e) {
		if t, ok := s.Tasks[e.Subject]; ok {
			t.staleApprovals(e)
		}
	}
	// A later event from the same agent that reported the wait proves that
	// agent's session is not stuck silently anymore. A queued prompt is not
	// proof: the session did not act.
	if e.ShortType() != TypeSessionWaiting && e.ShortType() != TypeSessionPromptQueued {
		if t, ok := s.Tasks[e.Subject]; ok && !t.WaitingSince.IsZero() && e.Actor == t.WaitingAgent {
			t.clearWaiting()
		}
	}
	return nil
}

// foldSessionClosed folds the session.closed event e, whose data is d, onto
// t: it marks the open session that d names as closed and appends e to the
// events of t. [State.apply] and [Project.applyActionExtras] both use it, so a close
// that a later action sees is the close that the log will fold.
func foldSessionClosed(t *Task, e eventlog.Event, d SessionClosed) {
	for i := range t.Sessions {
		if !t.Sessions[i].Closed && t.Sessions[i].Backend == d.Backend && t.Sessions[i].Ref == d.Ref {
			t.Sessions[i].Closed, t.Sessions[i].Result = true, d.Result
			break
		}
	}
	t.record(e)
}
