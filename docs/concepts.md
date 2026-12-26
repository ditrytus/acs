# Concepts

This chapter names every idea a profile and the engine work with. See
[The profile reference](profile-reference.md) for the exact fields that
declare each one, and [The command reference](command-reference.md) for
the commands that act on them.

## Tasks

A task is one piece of work. It has an ID (`DEMO-1`), a title, a body, a
task type, and a status. `acs create` makes one; `acs edit` changes its
title, body, blockers, base task, priority or labels. Any actor can edit a task in
any status except a `done` one, which no edit changes. An edit by an actor
that does not own the task's status records an override; it is the audit,
not a refusal. An edit of the title, the body or the blockers of a task
that is not in a `todo` status wakes the coordinator (`acs wait`), which
relays it to the owner like a `scope change:` note. An edit of the priority
or the labels does not.

A task also carries:

- **Blockers**, other task IDs that must reach a `done` status before a
  `blockers: done` validator lets this task move. A task cannot block on
  itself, and a chain of blockers cannot cycle back to the task it
  started from.
- **An after list** (`after`): task IDs that this task finishes after, in
  any workflow and any repository, with no branch involved. `acs create
  --after IDS` sets it; `acs edit --after IDS` replaces it, and `--add-after
  ID` and `--remove-after ID` (repeatable) change it. Each ID must name a
  task, a task cannot be after itself, and no chain of `blocked_by`,
  `after` and `stacked_on` edges, in any mix, can cycle back to the task;
  the error names the chain with the kind of each edge. The validator
  `after: done` holds the move. `acs show` prints "after: ID (STATUS), ..."
  on the task and "awaited by: IDS" on the awaited tasks, and `acs list
  --where after=ID` keeps the tasks that list ID. When an awaited task
  enters a `done` status, a dropped one included, the engine adds one note
  by `system` to each task that lists it: "ID reached STATUS; this task's
  after list: N done, M remaining".
- **A base task** (`stacked_on`), at most one: the task that this task is
  stacked on, as a stacked pull request is. A stacked task may start once
  its base has a branch or is done, its branch is made from the base's branch
  (or, when that branch is gone, from the nearest base up the stack whose branch
  exists, else the default branch; `acs show` says which), and it
  cannot finish before its base. `acs create --stacked-on ID` and `acs edit
  --stacked-on ID` set it, and `acs edit --unstack` clears it. The base
  must exist, must not be the task, must be in the same workflow, must
  resolve to the same repository (see [repo label](running-a-project.md)),
  and must not be in a `done` status; no chain of bases can cycle back to the
  task. `acs show` prints "stacked on ID (branch NAME, STATUS)" on the
  task, and "stacked by: IDS" on the base. `acs list --where stacked_on=ID`
  keeps the tasks stacked on ID. When the base enters a `done` status, the
  engine adds one note by `system` to each task stacked on it: "base ID
  reached STATUS". `stacked_on` stays on the task as history. A base is not
  a blocker: `blockers: done` never looks at it.
- **A priority**, a whole number where 1 is first. `acs create --priority
  N` and `acs edit --priority N` set it (`--priority none` clears it); it
  is editable in any status that is not `done`. The
  board, and `acs list`'s table, sort by it; a task with none sorts last.
  A task from before this field existed bridges its priority from the
  last `priority: N` note in its history, a convention that stops
  mattering the moment a field or an edit sets the field itself.
- **Links**, outside references such as a pull request, from `acs link ID
  KIND URL`. `KIND` is a free lower-case word: the engine gives it no
  meaning, but a trigger's probe or a check's script can read it back
  from an `ACS_LINK_<KIND>` environment variable. A later link of the
  same kind replaces the earlier one.
- **Labels**, `name=value` pairs, from `acs create --label NAME=VALUE`
  and `acs edit --label NAME=VALUE` / `--unlabel NAME` (each repeatable).
  A name is a lower-case word of letters, digits and hyphens; a value is
  free text with no whitespace. A task has at most one value per name; a
  later `--label` of the same name replaces it. Like the priority, a
  label change is allowed in any status that is not `done`, and it does
  not make an approval stale — the engine gives a label no meaning of
  its own, but a trigger's probe or a check's script can read one back
  from an `ACS_LABEL_<NAME>` environment variable. One name is the one
  exception: `repo`, for a project whose acs.yaml declares `repos:`,
  selects which repository the task works in. See [Multiple
  repositories](profile-reference.md#multiple-repositories). `acs list
  --label NAME=VALUE` (repeatable, every clause must match) and `acs list
  --label NAME` (any value) filter by label; see
  [Filters](command-reference.md#filters).

## Statuses and categories

A **status** is one stop in a task's workflow, for example `new` or
`in-progress`. Every status has a **category**:

| Category | Meaning |
|---|---|
| `todo` | Not started. |
| `active` | Being worked on. |
| `frozen` | Waiting — an interrupt, most of the time. |
| `done` | Finished. A status with this category must also be `final`. |

The engine knows no status names. It groups the board, and applies
work-in-progress limits, by category alone, so any profile's workflow
renders the same way.

A status also names an **owner**: the actor whose turn it is while a task
sits there. The owner is a human, `coordinator`, `system`, or an agent
type from the profile. A status with no owner must be `final` or an
interrupt: nobody's turn ever begins there, because a task only visits it
on the way to somewhere else, or leaves the workflow entirely.

## Workflows and task types

A **workflow** is the full set of statuses and transitions for one kind
of task. A **task type**, for example `feature` or `bug`, names the
workflow it uses; more than one task type can share one workflow.
`acs create --type T` picks the type; a profile with exactly one task
type does not need the flag.

## Actors

An **actor** is who does an operation: a human, `coordinator`, `system`,
or an agent type. `acs` detects the caller's actor from the `ACS_AGENT`
environment variable. An empty value means a human, unless the current
shell belongs to a session a registered harness recognizes as its own —
Claude Code sets `CLAUDECODE`, for example. In that case `acs` refuses,
because an agent that has not named its type must not be recorded as a
human by accident. This is a convention, not a security boundary:
nothing stops a caller from setting `ACS_AGENT` to a name that is not
its own.

A human's own actor keeps the session ID too, when one is found, because
a human working inside a coding-agent's own session is unusual enough
that the board should say so: `acs show` then prints
"human (from session 77982911)" rather than plain "human".

## Transitions

A **transition** is one correct move from one status to another. The two
can be the same status: a transition with `from` equal to `to` is a move
that keeps the task where it is. The task enters the status again, so the
time `since` starts again, and an approval recorded before it no longer
counts: the move that needs one is refused until `acs approve` runs again
(see [Approvals and staleness](#approvals-and-staleness)). A profile uses one for
a move that runs actions and leaves the task where it is, such as a
`merge` move that runs a script (see [Merging a pull
request](running-a-project.md#merging-a-pull-request)). A transition has:

- **restrict**, the actors that may do it: a human, `coordinator`,
  `system`, or an agent type. A human may always do a transition that
  does not name `human`; the event then records an override. `system`
  never moves a task except through a trigger (below).
- **validate**, the conditions that must be true first: an `approval`
  from a named actor, a `blockers: done` check, a `stacked_on` check on the
  base task (`stacked_on: branched` passes when the task has no base, or
  the base has a branch), an `after: done` check (passes when every task in
  the after list, and the base task, is in a `done` status; `stacked_on:
  done` is an alias of it), or a `check` shell command that must exit 0. A profile puts `stacked_on: branched` on the move that
  starts a task, and `after: done` on the moves into `done` and into the
  accepted-on-merge status, a triggered move included: a stacked task whose
  pull request merged waits in its status until its base and its after list
  are done, and `acs poll` moves it on a later pass.
- **actions**, the effects that run after every validator passes and
  before the move is written: make a git branch or worktree, start the
  next agent's session, run a script the profile declares, and so on. See
  [Actions](profile-reference.md#actions) for the five the engine builds,
  and [Declared actions](profile-reference.md#declared-actions) for a
  profile's own script actions.
- **on**, the name of a trigger, in place of a human or an agent choosing
  the move: see [Triggers](running-a-project.md#triggers).

`acs move ID STATUS` names a target status, not a transition by name. It
looks among the transitions from the task's current status to that
target that have no `on:`, and uses the first one, in profile order,
whose `restrict` admits the caller. A transition with `on:` never fires
this way, however its `restrict` reads: only a polling pass can do that
move, when the trigger's probe finds it correct. `acs poll` runs one pass,
`acs wait --poll` runs passes while the coordinator waits, and
[`acs relay`](command-reference.md#acs-relay) runs them with no agent.

A `check` validator's shell command, and the command of a `repo-check` validator, gets a 10-minute time limit. When the
limit ends, `acs` stops the command and all its processes, and the check fails.

The limit does not count the time that the command waits for its turn to run, for example in a queue.
`ACS_CHECK_WAIT_FILE` names a file in which the command can report that time:

- Write the total number of seconds that the command waited until now, as one number, for example `42` or `42.5`.
- Write it again while the command waits.
- Replace the file in one step: write a second file, then rename it. Then `acs` never reads a part of the number.
- A file that is not there or is empty counts as no wait. The same is true of a file that does not hold a finite
  number of zero or more. The check does not fail because of the file.
- `acs` stops a command that reports more than 2 hours. The refusal says that the command waited too long for its turn.
- Each command gets a path of its own. A probe and an action get no such file.

The command also gets its
own environment: `ACS_TASK`, `ACS_BOARD`, `ACS_STATUS`,
`ACS_STATUS_SINCE`, one `ACS_LINK_<KIND>` per link the task carries, and
one `ACS_LABEL_<NAME>` per label it carries, and one `ACS_SETTING_<NAME>` per [setting](profile-reference.md#settings) that the project supplies. It also gets the stack
variables, empty when they do not apply: `ACS_STACKED_ON` (the ID of the
base task), `ACS_STACKED_ON_BRANCH` (the current branch
of the base task, which a restack changes; empty when the base task has no
branch), `ACS_STACKED_ON_STATUS`, and
`ACS_STACKED_BY` (the IDs of the tasks stacked on this task, separated by
commas). It also gets `ACS_AFTER` (the IDs the task finishes after, its base
included, separated by commas) and `ACS_AFTER_REMAINING` (those not yet
done). A trigger's probe and a declared action get the same variables.
A check, a `repo-check`, a probe and a declared action also get
`ACS_AGENT`: the agent that the command acts as, from
the environment, or from the session's record in a harness session where
the variable is not set. For a human's command, `ACS_AGENT` is only what the
process itself carries.
Each of them also gets [`ACS_ACTOR`](profile-reference.md#who-made-the-move):
the actor of the move. A probe gets `system`.
Before it adds these, `acs` removes any `ACS_ACTOR`, `ACS_STATUS`, `ACS_STATUS_SINCE`,
`ACS_AFTER`, `ACS_AFTER_REMAINING`, `ACS_STACKED_*`, `ACS_LINK_<KIND>`, `ACS_LABEL_<NAME>` or `ACS_SETTING_<NAME>` variable that its own process already has. Thus a
check with no link or label of its own never sees a stray value from a
different task. Its exit code, and the tail of its output, are recorded
in a `check.ran` event whether it passes or not.

An interrupted `acs` command stops what it started: a check, the script of
an action, or a probe. This applies when `acs` gets SIGINT, SIGTERM or
SIGHUP while such a command runs. `acs` sends SIGTERM to the process group
of the command and kills after 5 seconds what is left. Then it waits for the
group to be empty, for 5 seconds at most. If a process is still there, `acs`
names it on stderr. Then `acs` ends by the signal that it got. A move that
is stopped during a check writes nothing. A move that is stopped during the
script of an action does not move the task, but records its checks and its
actions, because the earlier actions occurred. A hang-up that `nohup` set to
be ignored stays ignored. No program can catch SIGKILL, so a hard kill of
`acs` leaves its commands running.

`acs dashboard` stops the commands of one move from its page in the same way,
when a restart on a new binary waits for the move, and the move has run
longer than the time limit of a check (see
[`acs dashboard`](command-reference.md#acs-dashboard)). The dashboard goes on
after such a stop, and its other writes are not stopped.

A move is also refused while an open [item](#items) holds it; the refusal
lists the items. A transition with `ignores_holds: true` passes.

Only a human can pass `--force` to `acs move`. Force skips the holds, and the
conditions and the checks of the move, which are its validators. The actions of the
transition run, and an action that fails refuses the move, as in a move
without `--force`. No flag skips an action that fails: correct the cause,
then run the move again. The one exception is an action that is not built
yet, such as `pr.create`: a forced move does not run it, and runs the other
actions (see [Fields the engine parses but does not run](profile-reference.md#fields-the-engine-parses-but-does-not-run)).

## Interrupts

An **interrupt** is a status a task visits to wait, then returns from to
where it was. A workflow declares at most one status of each interrupt
kind:

| Kind | Started by | Carries |
|---|---|---|
| `decision` | `acs ask ID TEXT` | The question. |
| `task` | `acs ask ID --blocked-by OTHER-ID` | The task it waits for. |
| `resource` | — | Not built yet; see [Not implemented yet](profile-reference.md#fields-the-engine-parses-but-does-not-run). |

`acs ask` works only from a status of category `active`. `acs answer ID
TEXT` records the answer and returns the task to the status it was in
before the interrupt — this is a synthetic move, not a profile-declared
transition, so no `restrict` governs it beyond the interrupt kind's own
owner (the task-kind interrupt also clears itself automatically, without
an `acs answer`, the moment the blocking task reaches a `done` status).

A move on a task in a `decision` or `task` interrupt is refused, and the
refusal says how the task leaves: answer first with `acs answer`, which
returns the task, and then move it; or wait, for a `task` interrupt.
`acs show` prints the same line in place of the transitions.

Either way, the return runs the target status's own `agent.spawn`, exactly
as a profile-declared transition into it would (see [Actions](profile-reference.md#actions)):
a status whose owner is a task-scope agent type is started, or its session
found and woken, without a human or the coordinator having to notice the
task came back and act on it by hand. A return into a status a human or
the coordinator owns runs nothing. A return that a limit refuses is
deferred: see [Work-in-progress
limits](#work-in-progress-limits).

## Approvals and staleness

An `approval: human` validator (only `human` is a known approval actor
today) passes when the log has an `approval.given` event, from
`acs approve`, from that actor, recorded after the task entered its
current status. A note on the task, after the approval, can cancel it:

- A note from an actor **other than** the approver makes the approval
  stale.
- A note from the approver itself does not cancel its own approval.
- `acs move` and `acs show` name a stale approval, and the note that
  made it stale.
- Approve again to clear the staleness.

An edit that changes the title, the body or the blockers is a content
event, so it makes an earlier approval stale the same way a note does.
A priority change alone, a link, and an assumption do not.

## Items

An item is one thing that is open on a task until an outcome closes it. The
[profile declares the types of items](profile-reference.md#items): who opens
an item of a type, which outcomes close it, and who chooses each. The log
holds two events, `item.opened` and `item.closed`, and the ID of an item is
the sequence number of the event that opened it. An item of a type with
[`holds`](profile-reference.md#holds) refuses moves of its task while it is
open: see [Transitions](#transitions). A move into a `done` status withdraws
each open item that [holds](profile-reference.md#holds) the task; each other
item stays open. `acs item` opens, closes and lists
items; see the [command reference](command-reference.md#acs-item). The engine names
one type itself, `assumption`, for the old assumption events of a log. The root
profile gives that type the commands `assume`, `ack`, `reject` and `withdraw`.
A profile [names the commands](profile-reference.md#commands-of-a-profile) of
its types.

An outcome can have a [route](profile-reference.md#route): when it closes an
item, the engine gives a pointer to each role that the route names. The log
holds each attempt as `item.delivered`.

"Needs you" shows a card for each open item whose type says `show: {card:
true}` and that the human can close. An open item of a type that the profile
no longer declares has no card; only a human can close
it, and `acs check` lists it.

## Found work

Found work is work that an actor saw and that its task does not need. A
profile can give it a type of items with a [choice](profile-reference.md#a-choice),
so that the human picks what happens to it with one button, not with a note.
A type named `found`, with the command `found` and the outcomes `not-at-all`,
`in-scope` and `new-task`, is opened with `acs found ID TEXT`. Its `route`
tells the roles that must act: for `in-scope`, the opener and the architect;
for `new-task`, the architect. The opener takes it back with `acs withdraw`.
The built-in root declares no such type.

## Assumptions

An assumption is an item, of the type `assumption` that the built-in root
profile declares. "Every question carries a default." `acs assume ID TEXT`
records that an actor met a question with a safe default, took it, and wrote
why, instead of stopping to ask. Any actor that can note a task can assume on
it.
`acs ack ID [SEQ...]` records that a human reviewed an assumption; with
no `SEQ`, it acknowledges every open one on the task. The board lists
every open assumption, across every task, in its "Needs you" section,
with the `acs ack` command that clears it. An assumption holds nothing, so it
stays open when its task reaches a `done` status, and you can acknowledge or
reject it after that. An assumption recorded on a task that is already `done`
is open too.

A human can also say no. `acs reject ID SEQ NOTE` rejects the open
assumption `SEQ` and keeps `NOTE`, which is required, as the reason. The
assumption closes and leaves "Needs you". `acs show` prints "rejected by
human: NOTE" under it. A rejection works on an open assumption of a task in any
status, `done` included. It moves nothing. It wakes the coordinator, and the engine gives a
pointer to the session of the agent type that recorded the assumption, or else
to the architect, by the [route](profile-reference.md#route) of the outcome.
The recipient reads the note and decides what follows. For a pointer, the
engine can resume a dead session or start the owner of the status. No agent
waits on an assumption.

An agent type can take its own default back. `acs withdraw ID SEQ NOTE` withdraws
the open assumption `SEQ` and keeps `NOTE`, which is required, as the
reason. The agent type that recorded it can do this, from a session on that
task or for the project. The human can also do this. No other actor can. The
assumption leaves "Needs you" and stays in the history. `acs show` prints "withdrawn by ACTOR: NOTE"
under it. A withdrawn assumption cannot be acknowledged or rejected, and
`acs ack ID` with no `SEQ` skips it. It wakes nobody.

## Work-in-progress limits

A limit is the most tasks that can be in a set of statuses at one time. A
profile has two kinds:

- An agent type can set `limit:`. Its set is the statuses that the type
  owns, in all workflows.
- A named limit under `limits:` lists its set by workflow, with a `max`.
  See [Limits](profile-reference.md#limits).

A task counts against a limit while its status is in the set.
[`acs limits`](command-reference.md#acs-limits) shows how full each limit
is. [`GET /api/project`](dashboard-api.md#get-apiproject) of the dashboard
gives the same numbers.

**The entry rule.** A move from a status outside the set to a status
inside it is an entry. The limit refuses an entry when the set is full,
and the refusal names the tasks in it: "developer is at its limit (2 of
2): ACS-4, ACS-17." for an agent limit, or "limit in-flight is full (8 of
8): ACS-4, ACS-17, ..." for a named limit. A limit never refuses a move
between two statuses of its set. A move must pass each limit whose set it
enters. A move out of the set frees a slot.

A limit never refuses a human's move. A human can put more tasks in a
set than its maximum, and `--force` is not necessary for that.

**The interrupt rule.** A task that waits in an interrupt counts against
no limit. Thus a chain of tasks that wait on each other cannot fill a
set. Its return into the status that it asked from is an entry. The
limits examine it for each actor except a human: they examine the
automatic return of a task interrupt (system) and `acs answer` by the
coordinator. A human's `acs answer` skips them.

When a limit refuses a return, the return is deferred, not lost. The task
stays in its interrupt, and the engine records one `task.return-deferred`
event with the refusal and, for an answer, the answer text. `acs show`
says "returns to STATUS when a AGENT slot frees" or "returns to STATUS
when the limit NAME frees". The History tab of the task in the dashboard
shows the event.

The engine runs the deferred returns itself, in the order of their
deferral. It does this in each `acs poll` run and after `acs ask`. It
also does this after a move that leaves the set of a limit. Each return
runs the `agent.spawn` of its status. A return that a limit refuses stays
deferred. A later return also stays deferred if it enters a limit that
refused an earlier one. The `task.answered` event of the return carries a
note that names the deferral. A session that waits keeps its window: a
limit counts tasks, not sessions. If a change of the profile removes each
limit of a deferred return, `acs show` says "returns to STATUS at the
next acs poll".

**The poll rule.** A triggered move is not an error of `acs poll` when
limits are its only refusal and one of them is a named limit. The pass
writes nothing to the log for it, and a later pass makes the move when
each set has room. The pass counts it in its summary line and in its
record ([`acs poll`](command-reference.md#acs-poll)). A refusal of an
agent limit alone is an error of the pass. `acs show` gives the reason
under the transition ("not now: ...").

The composed prompt of a status names each limit that applies to it.

## Prompt composition

A status's owner, when it is an agent type, gets prose built from the
profile: what its role is, notes for its own status, and every
transition it can do from there. See [Agents](agents.md) and
[Prompt composition](prompt-composition.md) for how that text is built.

## Traces

The log can be read as OpenTelemetry traces. `acs otel` derives them and
sends them to an OTLP endpoint (see [`acs otel`](command-reference.md#acs-otel)).
One task is one trace. The root span runs from the creation of the task to
its move into a final status; a stay in a status is a child of the root;
an interrupt is a child of the stay it returns to; a session is a child of
the stay in which it was spawned, and a turn a child of its session. Notes,
assumptions, edits, labels, links and prompt acknowledgements are events of
the stay in which they land, and the blockers, the base task and the tasks
that must finish first are links to the traces of those tasks. A span is
sent when its closing event is in the log, so the trace of a running task
holds what has closed. The ID of a trace is a hash of the project name and
the task. The ID of a stay is a hash of the trace and the ordinal of the
stay: the creation opens stay 1, and each move to another status, or with a
transition, opens the next. The other spans hash the sequence of the opening
event. So a replay sends the same spans. A backend shows one copy of a
re-sent span in the trace view, and a metrics generator counts each copy; so
a replay goes onto a store without the history, or the counts multiply.

The telemetry of the harness joins the trace. The launcher of a session
exports `OTEL_RESOURCE_ATTRIBUTES` (`acs.project`, `acs.task.id`,
`acs.agent`) and, for a task session, `TRACEPARENT` with the trace of the
task and the span of the stay in which the session starts. Claude Code
puts the attributes on its metrics, log events and spans. It reads
`TRACEPARENT` only in `claude -p` and SDK sessions; an interactive session
ignores it by design, and every agent session is interactive. So the spans of
an agent session stay in traces of their own, one for each prompt, and they
join the task by attribute: filter by `acs.task.id`, or by `session.id`,
which equals the `acs.session.id` of the session span of acs. A `claude -p`
run that a session starts nests under the stay: the hand check, with
`CLAUDE_CODE_ENHANCED_TELEMETRY_BETA=1` and a local receiver, ran `claude -p`
and found the span in the trace of the variable with the stay as its parent.
A value of
`OTEL_RESOURCE_ATTRIBUTES` in the `env` block of Claude Code's settings
replaces the value of the launcher.

Every span carries `acs.task.id`, `acs.task.type` and `acs.task.workflow`, so
the spans of a task that is still running are found by task before its root
exists. Only the root carries the title, the priority and the labels.

| Span | From | To | Parent | Name | Attributes |
|---|---|---|---|---|---|
| Root | `task.created` | move into a final status | none | the task ID | `acs.task.id`, `.type`, `.workflow`, `.title`, `.priority`, `.label.NAME`, `.final_status` |
| Stay | `task.created`, or a move into the status | the move out of it, to a status that is not an interrupt | root | the status | `acs.status`, `.status.category`, `.status.owner`, `acs.actor`, `acs.transition`, `acs.event.start_seq`, `acs.event.end_seq` |
| Final stay | the move into a final status | the same move | root | the final status | `acs.status`, `.status.category`, `.status.owner`, `acs.actor`, `acs.event.start_seq`, `acs.event.end_seq`, `acs.task.lead_time_ms` (the root's length, in milliseconds); no `acs.transition` |
| Interrupt | the question, or the wait on a task | the answer, or the return | the stay | the interrupt status | `acs.status`, `acs.actor` (who asked), `acs.question`, `acs.blocked_by` (a wait on a task), `acs.answer`, `acs.answer.actor`, `acs.event.start_seq`, `acs.event.end_seq` |
| Session | `session.spawned` | the first of `session.closed` and `session.ended` | the stay at the spawn | the agent type | `acs.agent`, `acs.session.id`, `acs.session.resumed`, `acs.session.end` (`closed`, or `ended:REASON`) |
| Turn | `session.turn-started` | the next stop, wait or end | the session | `turn` | `acs.agent`, `acs.event.start_seq`, `acs.event.end_seq` |

The final stay is a point span: it starts and ends at the time of the move.
TraceQL metrics put a span in the time step where it starts, and the root
starts at the creation of the task. A count of final stays by day is
therefore the tasks that finished on each day, and a quantile of
`acs.task.lead_time_ms` is the lead time placed on the day of the finish.

A session or a turn that closes after the task reached a final status is
still sent; its parent is a span that was sent already.

With `--logs`, every event of a task is also a log record in its trace,
sent at once and not when its span closes. The record names the span the
event falls in; see [`acs otel`](command-reference.md#acs-otel).

Span events are named by the type of the event, and each carries `acs.actor`
and `acs.event.seq`:

| Event | Other attributes |
|---|---|
| `task.noted` | `acs.note` |
| `item.opened` | `acs.item.type`, `acs.item.text` |
| `item.closed` | `acs.item` (the ID of the item), `acs.item.outcome`, `acs.item.choice` (the option of the opener, only for such a close), `acs.note` |
| `item.delivered` | `acs.item`, `acs.item.role`, `acs.item.result` |
| `task.assumed` | `acs.assumption` (the text) |
| `task.assumption-acked` | `acs.assumption` (the sequence numbers) |
| `task.assumption-rejected` | `acs.assumption` (the sequence number), `acs.note` |
| `task.assumption-withdrawn` | `acs.assumption` (the sequence number), `acs.note` |
| `task.linked` | `acs.link.kind`, `acs.link.url` |
| `session.prompt-acked` | `acs.agent` |
| `task.labeled`, `task.edited` | none |

A link carries `acs.link` (`blocks` for the blockers, `stacked-on`, or
`after`) and `acs.link.task`, the other task. A project session has no task,
so it has no trace.

## The rollout idea

ACS coordinates its own development. A task there is `done` only once the
project actually uses the change: between review and done, a `rollout`
status lets a deployer session install the new binary and update the
profile and the prose before the task closes. This is a convention a
profile's own workflow chooses to build, with the fields this chapter
already named — no separate mechanism exists for it. A deployer of this
kind is a task-scope agent type with `cwd: root` (see
[Where a session works](profile-reference.md#where-a-session-works)), so
its session always reaches the project's own board and profile, never a
task's worktree.
