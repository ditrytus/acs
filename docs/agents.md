# Agents

This chapter covers everything about a session: the prose it reads, the
program that runs it, where its window opens, and how it tells the
engine what happened.

## Agent prose

An agent type's own prose file says what its role is. The default path is
`agents/NAME.md`, relative to the directory of the profile file that
declares the type; `prompt:` in the [Agent](profile-reference.md#agents)
fields names a different path. Write it as procedure: what the role does
with its time. Do not write a condition a command could check instead. A
condition that `acs` can examine belongs in the profile, as a
`validate:` or a `check:`, not as a sentence that tells an agent to
check it by hand. See [Concepts](concepts.md#transitions) for
validators.

`acs prompt` builds a full **composed prompt** for a role from this file,
plus three more parts: the harness section, the coordinator's ownership
rules, and one generated entry per status, each with its own note. See
[Prompt composition](prompt-composition.md) for the complete rule, with a
worked example.

## Activity prose

A status's own activity prose tells its owner what to do while a task
sits there. The default path is `activities/STATUS/SKILL.md`, relative
to the directory of the profile file that declares the status;
`activity:` in the [Status](profile-reference.md#statuses) fields names a
different path. A composed prompt falls back to this file as the note
for a (status, role) pair when no `notes/STATUS/ROLE.md` file, at any
level of the profile's `extends:` chain, gives one instead.

## The harness

A **harness** is the program that runs an agent session — Claude Code
today, the only one built. A **backend** is where its window opens: a
cmux workspace, or a new Terminal.app window. Every harness can run in
every backend.

A profile picks a harness with `harness:`, at the top level or per agent
type; the default is `claude-code`. `acs spawn` picks the backend by
machine: cmux, if the machine has it on its `PATH`; a new Terminal.app
window if not. The `ACS_BACKEND` environment variable overrides this
choice: `cmux`, `terminal` or `none`; a different value is an error.
`none` starts no session, and returns the reference `none:<n>` — set it
for a trial, so a move on a throwaway board does not open a window. `acs
spawn` and the `agent.spawn` action then print, and record, `not started
(ACS_BACKEND=none)`.

Every session `acs spawn` starts owns one task, and the launch step
removes the harness's own in-window question tool — for Claude Code,
`AskUserQuestion`, with a `--disallowedTools` flag — unless the agent
type sets `questions: window`. The only way an ordinary session can ask
a human anything is `acs ask`, which the board shows; see
[Interrupts](concepts.md#interrupts). A type with `questions: window`
keeps the tool instead, for a role a human means to talk to directly in
its own window; `acs ask` still works for it too, for a question the
human is not there to answer. See [In-window
questions](profile-reference.md#in-window-questions).

## Early compaction

`compact_at:` in the [Agent](profile-reference.md#agents) fields, a whole
number from 1 to 100, makes an agent type's own sessions compact their
context well before they would on the harness's own schedule: `acs spawn`,
the `agent.spawn` action and `acs start` all set it, at launch, for the
session they start. For Claude Code, this becomes
`CLAUDE_AUTOCOMPACT_PCT_OVERRIDE=<N>` in the session's own environment,
which can only lower the threshold, never raise it. A harness with no such
control ignores the field; `acs check` warns about it, as a warning, not an
error, naming the agent type and its harness.

This exists for an agent type whose session costs more the longer it runs
and does not need its own history — the coordinator, in a personal profile,
since the board already holds the state, and [the session-start
hook](#after-a-compaction-a-resume-or-a-clear) hands a resumed or
compacted session its current instructions back. Triggering a compaction
from outside a session is not possible; a lower threshold is the one lever
there is.

## Workspace groups

On the cmux backend, every session a project spawns opens under one
workspace group in the sidebar. A project's sessions then sit together,
instead of scattering among everything else cmux has open. `acs.yaml`
names the group: `backends: {cmux: {group: NAME}}`. With no `backends`
section at all, the group is the project's own name; `group: ""` turns
grouping off. The Terminal.app backend ignores this option.

A group needs an anchor workspace to be made from — in cmux, a group's
header is its anchor's own sidebar row. `acs` picks the anchor from the
caller's own place. Only a session of a project-scope agent type with
`watch: true` (the coordinator, in a personal profile) can anchor a
group: the session running the `acs spawn` call itself, or the
`agent.spawn` action behind it. A human running `acs spawn` by hand, or a
task-scope agent's own session, never anchors a group.

With this in place, spawning works like this:

- A group of that name already exists: the new session joins it.
- No group of that name exists, but the caller can anchor one: `acs`
  creates it from the caller's own workspace, adds the project's other
  live sessions to it, then adds the new one too.
- No group, and no anchor: the session starts ungrouped, with a warning
  on stderr; the spawn itself still succeeds.
- Any cmux command along the way that fails is the same case: a warning,
  never a failed spawn.

`acs` never deletes a group, and never moves the coordinator's or the
architect's own workspace into one by any means other than becoming an
anchor.

## Workspaces and tabs in cmux

In cmux a session has a place: a workspace and a tab in it.

- A task is one workspace. Its title is the task's emoji and its id,
  for example `🕸️ ACS-12`, and its description is the task's title. Each
  session on the task is a tab of the workspace, named by the session's
  agent type: `developer`, `reviewer`.
- The project's own sessions share one project workspace. Its title is
  the project's emoji and name, for example `🧭 acs`, or the name alone
  when the project has no emoji. The tabs are named by the agent type,
  and the dashboard is the tab `dashboard`.
- A workspace joins the workspace group of the project when it is
  created, as [Workspace groups](#workspace-groups) says.

acs finds a session by this pair, the workspace title and the tab name,
and never by the tab's number: cmux renumbers its tabs and workspaces
after a restart. When two workspaces carry the title, or two tabs of one
workspace carry the name, acs refuses to guess and names every one of
them. The backends with no workspaces, Terminal.app and `none`, ignore
the place and work as before.

Each start of a session on a task keeps the workspace right: when the
description differs from the task's title, acs sets it again, so a task
that was renamed shows its new title. A tab runs `cd <directory> && sh
<launcher>`, so that it does not depend on where cmux opens a new tab.

A workspace in the old shape, one workspace for each session with the
title `ID agent` or `PROJECT agent`, counts as the place of that session.
acs does not convert it at once. While the session is alive, `acs up` and
`acs spawn` leave the workspace alone. When the session is dead and one
of these commands brings it back, the command closes the workspace and
opens the session again as a tab, in the new shape. `acs up` does not
bring back [every dead session](command-reference.md#acs-up).

### A start that fails part of the way

Once cmux holds the new session's tab, the spawn succeeds. A tab that
acs cannot list or name, and a workspace that it cannot move back to its old
position, give a warning. `acs spawn` and `acs start` print the warning on stderr, a move
prints it, and the task's history keeps it. The session's reference then
ends in `/unnamed` if the tab has no name, and acs finds that tab by the
reference, not by its name.

The command that makes the tab can give no answer: it times out, it is
killed, or acs cannot read its output. Then acs looks
once for what cmux made. If exactly one new tab or workspace shows, acs
records it as the session, with a warning. If not, the spawn fails, and
the error says that a session may be running and where to look. acs then
closes nothing: look there before you start the session again.

`acs up` shows the same warnings on the line of the session. The log holds
no reference of the dashboard tab or the `otel` tab, so `acs up` does not
find, or close, such a tab if it has no name: close it by hand.

## Spawning a session

`acs spawn ID` finds, resumes or starts the session that owns task `ID`'s
current status. `acs start`, `acs spawn` and the `agent.spawn` action
share one decision. It reads the last session of the agent type on the
subject (the task, or the project) from the log, and gives one of three
answers:

- **No session.** The log holds no session of this agent type, or acs
  closed the last one (`session.closed`). A fresh session starts.
- **Alive.** The last session is not closed, and its harness process
  runs. `acs spawn` reports the session as found, and starts nothing new.
  `acs start` refuses.
- **Dead.** The last session is not closed, and its harness process is
  gone, or its hook session ended with any reason (`other` and
  `prompt_input_exit` count, like the rest). The session is resumed.

acs looks for a process of the harness that carries the name of a
session that recorded no process. The session is alive when acs finds
one. It is dead when acs finds none. In three cases acs does not look,
and the session counts as alive: the session has no name, its harness is
not known, or acs cannot read the process table. A spawn with no hook
event yet counts as alive for 10 minutes. After that, such a spawn
counts as dead, with no harness session ID to resume.

A hook session pairs with its spawn record by time, never by position:
a spawn precedes the session that it starts. "Alive" means that the
harness process runs. It never means that the window exists, or that the
log has no end. Only a close that acs made keeps a session down. A
session that ended with `/exit`, or that lost its window, comes back.

The launcher script exports `ACS_HARNESS_PID`, its own pid; it execs the
harness, so this is the harness's pid. Every `session.started` hook event
records the pid and the start time of the process (`pid`, `pid_started`).
A session that cmux or a human brought back has no `ACS_HARNESS_PID`.
Its hook then looks for the harness among its own ancestors, and the
latest `session.started` decides. So a session that cmux resumed by
itself counts as alive, and acs leaves it alone. A wait that the dead
process reported ends at that new start. The hook finds the session
through its record and the session index: see [Hooks](#hooks).

A harness run that a session starts itself (`claude -p` in a shell of the
session) inherits `ACS_HARNESS_PID`. Its hook finds its own nearest harness
ancestor first. If that process is not the one `ACS_HARNESS_PID` names, and
the process that the variable names is a further ancestor, the run is nested: its hook records nothing and exits 0. With `ACS_DEBUG` set,
it prints `nested harness run (pid N under M): not recorded` to standard
error. When the hook finds no harness among its ancestors, the variable
decides. A variable that names no ancestor (a stale one) does not make a run
nested.

### Resuming a dead session

When the last session is dead, acs does these steps in order:

1. It records `session.ended` with the reason `gone` when the log has no
   end for the session.
2. It closes the session's tab, or every tab that carries its place
   (after a restart there can be more than one), and every workspace in
   the old shape that carries the session's old title, and records a
   `session.closed` for each. The last tab of a workspace closes the
   workspace with it. It never closes the place of a session that it calls
   alive.
3. It starts the session again as a tab of the task's workspace, and
   creates the workspace if closing the last tab removed it, at the place
   of the first workspace that it closed. A backend with no places
   ignores the place.
4. The launcher runs the harness's own resume for the recorded harness
   session ID, with the same environment, prompt file, model and
   permission mode as a fresh start. The first message says that the
   session was restored after an interruption, and for a task adds the
   wake pointer. A project session gets "Read the board and continue."
5. The new `session.spawned` event carries `resumed: true` and the
   session ID. `acs show` prints `resumed ID` after the session.
   `agent.spawn` reports `found dead, resumed`.

When the log holds no harness session ID, or the harness cannot resume it,
acs starts a fresh session and says why in the note of the result. When
the resumed session sends no `session.started` within 30 seconds, acs
closes its window and starts a fresh session. The result says `could not
be resumed; started fresh`, and a task gets a note with the same words.

`instance: new` starts a fresh session on every entry into the status. When
the owner's session on the task is alive, acs first asks it for a handoff
note, as `--force-new` does, and then closes it and records a
`session.closed` event. The request says: "Start from `acs show ID`: take
the status from its status line, not from your memory." The request is
delivered like a wake pointer: it counts only when it starts a turn of that
session, with one Enter nudge in between. A request that starts no turn
within 10 seconds, and again after the nudge, ends the wait at once; the
replacement's first message then says that the session did not take the
request. When that session is dead, acs does not resume it.
The result says `instance: new; the previous session was closed`. Only the
session of the status's owner is closed: no other role's session on the
task changes. `acs spawn` and the `agent.spawn` action follow this rule. The
result of a replaced live session says `replaced (instance: new)`. A task that
comes back from an interrupt (`acs answer`, the automatic return) is not a new
entry: its live session is woken, as `reuse` does.

`instance: reuse` keeps one effect: with no session in the log, `acs
spawn` looks for a tab with the session's own place, for a session
that a human started by hand. It starts nothing if it finds one, and
records no event.

To start a session, it writes the session's
prompt and a launcher script under `prompts/` in the project root
(added to `.gitignore`), and starts a new session, named
`acs-<project>-<task-id>-<owner>`, with `ACS_BOARD`, `ACS_TASK`,
`ACS_AGENT`, `ACS_PROMPT_HASH` and `ACS_PROMPT_FILE` in its environment.
The session of a [stacked](concepts.md#tasks) task also gets `ACS_STACKED_ON`,
the ID of the base task, and `ACS_STACKED_ON_BRANCH`, the base branch, with
[the value that a check gets](concepts.md#transitions).
`ACS_STACKED_ON_BRANCH` is not set when there is no such branch, and neither
variable is set when the task is not stacked. A session does not get
`ACS_STACKED_ON_STATUS` or `ACS_STACKED_BY`, which can change while it lives.
The two variables hold the values from when the launcher script was written.
A restack changes the base branch. For the current one, read the branch on the
`stacked on` line of `acs show`.
The launcher also exports two variables for the telemetry of the harness.
`OTEL_RESOURCE_ATTRIBUTES` holds `acs.project`, `acs.task.id` and
`acs.agent`; pairs that the spawner's own value holds are kept, and an
`acs.` key of acs replaces the same key there. `TRACEPARENT` names the stay
of the task in which the session runs. Claude Code reads it only in `claude -p`
and SDK sessions; an interactive session, which an agent session is, ignores it
and joins the task by the attributes (see [Traces](concepts.md#traces)).
The resume of a session writes the same values again.
The `session.spawned` event carries the same hash, as `prompt_hash`. See
[Stale prompts](prompt-composition.md#stale-prompts) for what the hash is
for.

`acs spawn` refuses for a status whose owner is not a task-scope agent
type — see [Agent scope](profile-reference.md#agent-scope). `--force-new`
(human only) starts a session although the log shows one is live, for a
session that hangs.

A transition's `agent.spawn` action does this same work automatically,
for the status the transition moves the task *into*, as one of its
actions — see [Actions](profile-reference.md#actions) — and, unlike `acs
spawn` itself, delivers a wake to a session it finds: a fixed pointer,
"`ID` is now `STATUS`: read `acs show ID`", typed into the session's own
window so an idle one starts a new turn with it. The text and the Enter
are two keystrokes: `cmux send` types the text with no line break, and a
short pause later `cmux send-key enter` submits it, so the harness does
not take the text and the Enter as one paste. Typing is not delivery, so
the action then waits up to 10 seconds for a `session.turn-started`, or
a `session.prompt-queued`, from that agent type on the task whose text
is the pointer. If none comes and the backend can read the session's
screen (cmux), it looks at the input box: when the pointer sits there
unsent, it sends the Enter key once more and waits 10 seconds again. The
action's own `action.ran` records "found and woken" once the pointer
started a turn or was queued, or plain "found" (with the failure on
`wake_error`, for example "wake not confirmed within 10s") once it does
not — a backend with no way to type into a session at all (a plain
terminal), a delivery that itself failed, or a wake that neither event
answered — so a human or the coordinator still knows to wake it by hand
only when the action could not. `acs move` and `acs answer` also print a
`wake failed` line for a wake of their own that fails. The old
reference, when finding the session changed what the log had, is still
recorded alongside either way, as `spawn_prev_ref`. A task's automatic
return from `awaiting-task` or `awaiting-decision`, and an explicit `acs
answer`, run this same action for the status they return to — see
[Interrupts](concepts.md#interrupts).

## Closing a session

A transition's `agents.close` action closes every session the task's own
`session.spawned` events recorded, except the one that runs the move
itself: closing that one would end the move before it could record
anything. Each session gets a `session.closed` event with `closed`,
`gone`, or `cannot-close`; none of the three is an error, only a genuine
backend failure refuses the move.

cmux gives each session a place when it starts it: the title of the
workspace and the name of the tab, as [Workspaces and tabs in
cmux](#workspaces-and-tabs-in-cmux) says — the same place `instance:
reuse` looks a session up by (see [Spawning a session](#spawning-a-session)).
`agents.close` names both the reference and this place, and cmux closes a
tab only when it is the tab of that place. A reference that points at
another place, or at nothing, is not this session any more. A restarted
backend renumbers every workspace and tab it runs. cmux also gives a
closed workspace's old number to an unrelated session. Either way,
`agents.close` looks the place up again in cmux's own listing. Found
there, under a new reference: cmux closes that tab instead. Found
nowhere: the result is `gone`. The last tab of a workspace closes the
workspace with it, and a workspace in the old shape closes whole. A tab
that cmux refuses to close because it is the last one, which happens when
cmux lists a tab that the previous close just closed, closes the workspace
with it, and the result is `closed`.

The dashboard's own button that shows a window runs the same check before
it raises a window, and the same fallback: when the recorded reference is
in the workspace of the session's place, the button selects that workspace
and the session's tab; otherwise it looks the place up in cmux's own
listing the same way, and raises the window it finds there instead. It
refuses only once that lookup itself comes up empty (naming the place), or
finds the place on more than one tab (naming every reference it found) — a
stale reference never by itself stops the button from reaching the
session's actual window. On macOS, the button also activates the cmux
application itself through Launch Services after raising the window,
since macOS otherwise leaves whatever application a real click last
touched in front; on any other platform there is no such step, and the
workspace still switches without the window coming to the front on its
own.

## Starting the coordinator

`acs spawn` never starts a project-scope agent type: there is no task to
own. `acs start TYPE` does that instead, for the coordinator, always, or
a different project-scope type the profile declares, such as an
architect — see [Agent scope](profile-reference.md#agent-scope). It is
for a human only, and refuses when the calling shell belongs to an
agent.

`acs start` uses the decision of [Spawning a session](#spawning-a-session),
and does not find and reuse a session silently:

- With no session in the log, or after a close that acs made, it starts a
  fresh one.
- With a session whose harness process runs, it refuses, naming the
  reference, so that a human never starts a second coordinator by
  mistake. A window that the backend finds by title does not change this:
  the process decides.
- With a session whose harness process is gone, or whose hook session
  ended, it resumes it in a new window at the same place. A restart of
  cmux, or a closed terminal, leaves such a session. With no harness
  session ID on record, or a harness that cannot resume it, `acs start`
  starts a fresh session and says why in a note.

The first message of a resumed project session is `This session was
restored after an interruption. Read the board and continue.`

`--force-new` skips the decision and starts a session in all cases, for
one that hangs. A session that starts new starts in the project root,
named `acs-<project>-<type>`, with `ACS_AGENT`, `ACS_BOARD`,
`ACS_PROMPT_HASH`, `ACS_PROMPT_FILE` and `OTEL_RESOURCE_ATTRIBUTES`
(`acs.project` and `acs.agent`) in its environment. It has no `ACS_TASK`
and no `TRACEPARENT`, because a project session works on no one task.
Its first message is `Start: read the board.`: the composed prompt
itself already says what the start of a session does. A resumed session
gets the message given above instead. See [Start a new
project](start-a-project.md) for a full, real walkthrough, and [Prompt
composition](prompt-composition.md) for what "composed" means.

## Hooks

A **hook** is a point in a harness's own lifecycle: a session starting,
a turn starting, a turn ending, a session ending, or a session stopping at
a dialog inside its own window, for example a permission prompt.
`acs hook EVENT` records the matching ACS event — `session.started`,
`session.turn-started` (or `session.prompt-queued`), `session.stopped`,
`session.ended` or `session.waiting` — reading the harness's own JSON
from standard input. With `ACS_BOARD` and `ACS_AGENT` both set, `acs
hook` records the event exactly as before. `ACS_TASK` is optional: with
it set, the event is about that task, as usual; without it, the caller
is a project-scope session (the coordinator, say, working the project
rather than one task), and the event's subject is the project instead.
It always exits 0, because a hook must never stop or slow the session
that calls it; an error goes to `~/.cache/acs/hook.log` instead. It
prints nothing to its own standard output in almost every case — the three
exceptions are a watching session's refused stop (see
[Watching](#watching)), a `tool-start` hook that refuses a shell command (see
[Refused commands](#refused-commands)), and a `session-start` hook that
continues a conversation the session already had (see [After a compaction, a
resume or a clear](#after-a-compaction-a-resume-or-a-clear)).

`acs hooks install [--dir DIR]` writes the drop-in scripts of the
harness into `DIR`, the dispatcher directory of the harness by default.
With a project root, it also links executables of the project into the
matching `EVENT.d/` directory next to them, so a project can add its own
hook behavior. It links each executable in a `hooks/EVENT.d/` directory
of the project, for example `hooks/Stop.d/check.sh`. It does not link an
executable placed directly in `hooks/`, and it does not say so.
`acs hooks status` shows what is installed, and reports `outdated` for a
drop-in that an earlier version of acs installed. `acs hooks uninstall`
removes only what `install` put there.

A drop-in always calls `acs hook EVENT`, whatever its own environment.
With `ACS_BOARD` or `ACS_AGENT` missing — a session resumed by hand,
outside the launcher that sets them — `acs hook` takes a different
path. It reads the session ID from the hook's own input. It then looks
for a record of that session under `prompts/sessions`, next to the
prompt references it already keeps.

A `session-start` hook writes that record, one file per session ID,
while its own environment is present. It also adds the session to the
session index: one file per session ID under
`$XDG_STATE_HOME/acs/sessions` (`~/.local/state/acs/sessions` by
default) that names the board. A tool hook adds the entry when it is
missing. A `session-end` hook removes the record and the entry.

With `ACS_BOARD` set, `acs hook` reads that board's record. Without it,
`acs hook` reads the record of the project above the hook's directory.
When there is none, it reads the board that the index names, so a
session in a worktree or a repository outside the board is found. Once
it finds a record, `acs hook` acts as the record's own agent and task.
With no record, it does nothing.

`acs check` removes a stale record and its index entry. A stale record is
that of a session that ended, or whose window closed, and that did not
start again after that. It comes from a session that did not remove its
own record — a crash, a kill, or a machine that slept. `acs check` sweeps a
stale wait record the same way. It also adds each record that it keeps to
the index, when the record names this board. On a board
that is not a fixture, the `acs check` of a development build removes no
record and adds no index entry (see
[`acs check`](command-reference.md#acs-check)). See
[A session resumed by hand](troubleshooting.md#a-session-resumed-by-hand).

A `turn-start` hook records the first line of the submitted prompt, at
most 120 characters, as one of two events. The harness runs the hook when
a prompt is submitted, also while a turn runs.

- `session.prompt-queued`: the session's turn is in flight. Its latest hook
  event is `session.turn-started` or `session.waiting`, where
  `session.prompt-queued` is not counted as a hook event. Or it used a tool
  or started a tool after its latest hook event, unless that event is
  `session.ended`. The
  history reads "a prompt was queued for AGENT on TASK: TEXT". The
  session's state does not change, and a wait on the human stays. The prompt
  counts as work for `acs up`, which does not send the restore message to
  that session. In a trace, the event falls in the open turn.
- `session.turn-started`: every other case, for example after a stop or an
  [interrupt](#a-turn-with-an-error-or-an-interrupt). The
  session's state is `started` from this event
  until a stop, a wait or an end.

Neither event wakes `acs wait`. `agent.spawn` reads both to confirm a
wake (see [Spawning a session](#spawning-a-session)); a pointer longer
than 120 characters is confirmed by the cut text.

Claude Code runs its prompt hook once, when the prompt is submitted. It
does not run it again when it takes the prompt from its queue, during the
running turn or at the start of the next one. Claude Code's documentation
does not say this; it is observed in versions 2.1.304 to 2.1.319. So
`session.prompt-queued` is the only record of that prompt, and the log does
not say whether the session received it: a prompt that the human takes back
from the queue is recorded too.

### The origin of a turn

`session.turn-started` and `session.prompt-queued` carry `origin`: what
gave the session the prompt.

| `origin` | What it says |
|---|---|
| `human` | A human or another session gave the prompt. |
| `background` | The harness made the prompt because the session's own background work reported back. |
| `unknown` | The harness adapter cannot say. An event with no `origin` field, as an earlier version of acs wrote it, says the same. |

The Claude Code adapter gives `background` or `unknown`, from the first
bytes of the prompt. `background` is a task notification (a background
command or a monitor) or the hand-back of a background subagent. Every
other prompt is `unknown`: a typed prompt and a scheduled one look the
same. Claude Code does not document these marks; they were measured in
version 2.1.336. A mark that changes in a later version gives `unknown`.
The `origin` adds no text of the prompt to the log.

A session keeps the origin of its current turn, and after the turn ends,
the origin of that turn. `acs show -o json` and the API give it as
`turn_origin`.

- A prompt queued during a turn does not change it.
- A tool call of the session's own after a stop, with no prompt, makes
  the session look busy, so a prompt in that time is recorded as queued.
  The first such prompt sets it, also after a wait. A call that the
  harness [labels as a subagent's](#hooks) does not do this.
- A turn that shows only by a tool call, a wait or its stop, with no
  recorded prompt, makes it `unknown`.
- A `session-start` of a different harness process makes it `unknown`.

### Refused commands

`acs hook tool-start` reads the text of a shell command before the session
runs it (with Claude Code, the `Bash` and `Monitor` tools). When an entry of
the profile's [`forbidden_commands`](profile-reference.md#forbidden-commands)
matches, the hook answers the harness with a refusal, and the command does not
run. With Claude Code the answer is a `PreToolUse` decision `deny` on
standard output, with the entry's message as its reason.

A refusal in a session's own run appends `session.command-refused`, with the
session, the name of the entry and the command (its first 2000 characters).
A session of a task that does not exist records nothing. The history reads
"AGENT had a command refused on TASK (NAME): COMMAND".

acs refuses nothing in a shell that is not a session of acs. In a harness run
inside a session, the command is refused and nothing is recorded. A harness
that cannot refuse a call lets it run, and `acs hooks install` says so.

The dispatcher must give the standard output of the drop-in to the harness,
and no other `PreToolUse` drop-in may write to standard output for the same
call.

### Background work at the end of a turn

A session can end its turn and leave work behind. When the harness says
what that work is, `acs hook stop` records it on `session.stopped`, in the
field `background`: a list with one entry for each piece of work, and an
empty list when there is none. Each entry has:

| Field | What it is |
|---|---|
| `kind` | `command` (a command that runs in the background), `monitor` (a command whose output comes back to the session), `subagent` (an agent that the session started), `scheduled` (a prompt that the session gets later) or `other` (a kind that the harness adapter does not know) |
| `id` | The harness's own ID of the work. |
| `text` | The command or the prompt, or the harness's description of work that has neither, on one line, at most 120 characters. |
| `schedule` | For `scheduled` only: the time or rule, in the harness's own notation, when the harness gives it. Claude Code gives a cron expression. |

Claude Code reports the work with two lists. When one of them is missing or
is not a list, the event has no `background` field. An entry that acs cannot
read has the kind `other`. Each string of an entry is on one line, with no
control character, at most 120 characters.

An event with no `background` field means that the harness reported
nothing: the work is not known. This is the case for an event that an
earlier version of acs wrote. `stop-failure` records the field in the same
way. Claude Code reports the work in the input of its stop hook, in version
2.1.336 and later versions; earlier versions were not examined. A
scheduled prompt, a background command, a monitor and a background
subagent are all reported. The dashboard shows them, for a session whose
turn is over, as in [After a turn ends](dashboard-api.md#after-a-turn-ends).

A session keeps the work of its last stop, as `background` in
[`acs show`](command-reference.md#acs-show):

- The next stop replaces it. A stop that reports nothing makes it not known.
- A new turn keeps it and sets `before_turn`: the record can be old. A
  prompt that is queued after the last stop starts a turn too, whatever came
  between the stop and the prompt, for example a wait for a permission.
- The end of an interrupted turn, which no hook reports, keeps it. So a
  record after an interrupt is that of the stop before.
- The work ends with the harness process. So a session that ended, is
  closed or lost its process reads as not known, as after a `session-start`
  of a different harness process.

acs does not look whether the work still runs. It records only what the
harness reports. A task whose idle session has such work or a scheduled prompt is not reported
as silent (see [Stale tasks](running-a-project.md#stale-tasks)).

### A turn with an error or an interrupt

When an API error ends a turn, Claude Code runs its `StopFailure` hook and
not its stop hook. `acs hook stop-failure` records `session.stopped` with
the reason `error` and the harness's text for the error. The history reads
"AGENT's turn ended with an error on TASK: TEXT".

Claude Code runs no hook when the human interrupts a turn. Until the
next prompt, the log shows the turn as running, or as a wait when the
interrupt was at a dialog. The next prompt shows the interrupt: a queued
prompt carries the `prompt_id` of the running turn, and a prompt after
an interrupt has a new one. This is observed in version 2.1.332. `acs
hook turn-start` then records two events: `session.stopped` with the
reason `interrupted`, and then `session.turn-started`. The history reads
"AGENT's turn was interrupted on TASK".

- With a harness version that gives no `prompt_id`, such a prompt is
  recorded as queued.
- A prompt that waits in the queue at an interrupt starts a turn with no
  hook. The log records the first prompt during that turn as two events:
  the interrupted end of the earlier turn, and a started turn. That
  prompt is queued, but the log does not show it as queued.

The stop hook does not refuse an end with the reason `error` or
`interrupted` for a watching session with no wait armed (see
[Watching](#watching)). Such an end does not clear an unwatched line.
The end of an interrupted turn does not wake `acs wait` and does not end
the wait for a handoff note.

If your `~/.claude/settings.json` calls a dispatcher, `StopFailure`
needs its own entry under `hooks` there, as
[`PermissionRequest`](#sessions-waiting-for-input) does.

Some turns start with no prompt hook, for example the continuation after a
compaction. They record no `session.turn-started`. A `tool-use` hook, run
after each tool call, covers them. It records no event, because a session
makes hundreds of tool calls. It writes `last_activity` (the time) and
`last_tool` (the tool's name) into the session's file under
`prompts/sessions`, the same file as the session record. The file is
replaced with a rename, so a reader never sees half of it, and the hook
does not take the log's lock. A session whose own last tool use is newer
than its last hook event has the state `started`, whatever the log says. A
tool use that is older than a stop or an end changes nothing. A
subagent's tool use is kept apart (see below). `acs check` removes the
file of a session that ended or closed and did not start again after that.

A `tool-start` hook, run before each tool call, writes `running_tool` and
`running_since` into the same file. While they are set, the session's line
of `acs show` says `in Bash for 40s`, and the dashboard says `Bash · 40s`. A `tool-use`
hook clears them, and so does a `tool-failure` hook, which the harness runs
in its place for a tool that ends with an error. The rules:

- A tool start does not end a wait. After an approval, the session reads
  as waiting until the tool ends.
- A tool that the human interrupts or does not permit reports no end. Its
  mark counts only while it is newer than the session's last hook event, so
  the next stop or turn ends it.
- A tool that starts after a stop makes the session `started`, like a tool
  use.
- The file holds one mark for each running call, by the `tool_use_id` of
  the hook input. When tools run in parallel, the end of a call ends
  only its own mark, and the session shows the call that has run
  longest. A hook input with no ID ends the oldest mark of the same
  tool. A file of an earlier version, with one mark, is read as one
  call.
- A prompt that starts a turn ends every mark, because the calls of an earlier
  turn are over; this includes a turn that follows an interrupted one. A
  prompt that is queued ends none.
- A mark counts only when it started after the session's latest hook event in
  the log. A hook event in the middle of a turn, such as a permission dialog,
  hides the calls that started before it.
- The hooks of parallel calls write the file under a lock of its own, so none
  of them loses the write of another.

The `tool-start` hook runs before the tool, and the harness does not run the
tool until the hook ends.
Claude Code has an `async` option for a command hook, but it is a property
of the entry in its settings, not of a drop-in script: on a dispatcher's
entry it would stop every other `PreToolUse` drop-in from blocking a
tool. So the drop-in has no `async`.

A subagent shares the session ID of its session, so its tool calls run the
session's hooks. A harness can label such a call as a subagent's. Claude
Code puts an `agent_id` in the hook input; the field is measured in version
2.1.336, not documented. A call with no label counts as the session's own,
and the rules above apply to it. acs keeps the labelled calls and their last
tool use apart, in `subagent_calls` and `subagent_activity` of the same
file:

- A labelled call or tool use is no turn of the session. A stopped session
  stays `stopped`, and the next prompt starts a turn and is not queued.
- A subagent that runs inside a turn is treated the same way. The session
  then shows its own call that runs the subagent.
- `acs show` adds `a subagent in Bash for 40s` to the session line, and the
  API gives [`subagent`](command-reference.md#acs-show).
- A new turn does not end the running marks of a subagent. A tool end ends
  the mark of its own call, and a stop that reports background work ends the
  marks of each subagent that it does not list.
- A tool use of a subagent ends a wait of the session, because no hook
  reports the answer to a dialog. A wait that began after the turn ended
  gives `stopped`, and any other wait `started`.
- When the last stop recorded no background work (the harness did not say,
  or listed none), a labelled call or tool use after that stop makes the
  task not [stale](running-a-project.md#stale-tasks). This has no time
  limit: it holds until the next hook event of the session, also after the
  subagent finished.

For Claude Code with a dispatcher, `PreToolUse` and `PostToolUseFailure`
need their entries under `hooks` in `~/.claude/settings.json`, like
[`PermissionRequest`](#sessions-waiting-for-input).

## Watching

An agent type with `watch: true` must keep a live `acs wait` armed for
as long as its session runs. Nothing else in ACS reacts to a new event
on its own. A watching session that stops with no wait armed goes deaf
to the board until a human notices. For such a session, `acs hook stop`
refuses the stop when it finds no live wait recorded. It asks the
harness to make the session continue instead. The reason is `Arm your
wait before you end the turn: CMD`. CMD is `acs wait`, or `acs wait
--poll 60s` when the profile has triggers. Sometimes events already wait
behind the stored cursor of the agent type. Then the reason is `N events
wait for you. Run: CMD. It returns at once with them. Handle them, then
run it again, and end your turn only when it keeps running.`

Progress is a change of the stored cursor of the agent type since the
last refusal (see [`acs wait`](command-reference.md#acs-wait)). A fresh
`acs wait` moves it, also when it returns at once because events were
already pending. A second stop with no progress ends the session: `acs
hook stop` lets it end and records a `session.unwatched` event. The same
happens after 10 refusals in a row with progress between them. In that
case the session ran `acs wait` between the refusals, but ended a turn
with none armed each time. It also happens with a harness that cannot
refuse a stop at all.

The board's "Needs you" section shows a line for this only while it is
still true. The agent type's last turn must end with
`session.unwatched`, and no later event must change that. A later
`session.stopped` that has no reason, or a later `session.ended`, clears
the line by itself. A `session.started` event also clears the line,
because a new session starts with no history. A live `acs wait`, checked
fresh at every render, clears the line too, the moment one arms again.
The line names the time of the `session.unwatched` event, not the time
of the render.

## After a compaction, a resume or a clear

A session's own system prompt is fixed for its whole life: nothing
re-reads it from disk. What is not fixed is everything the session
*read as conversation* — `acs prompt --diff`'s own output, a note on
the board — and a harness's context compaction, or a `/clear`, keeps
only its own summary of that, or none of it at all, while the stale
text the session started with still reads as current.

The `session-start` hook catches this right after it happens. A
harness reports why a session started — a fresh session, a resume, a
compaction or a clear — and `acs hook session-start` prints nothing for
a fresh one (there is nothing yet to be stale about), but for the other
three prints, to the session's own standard output:

1. What happened, and since when the session's system prompt has stood:
   `Your context was compacted. Your system prompt is the one from
   2026-09-20 18:50Z.` (a resume or a clear get their own first line the
   same way).
2. What changed in its prompt since then: the same text that `acs prompt
   --diff` gives, or `Your prompt is current.` A session with no prompt
   reference has no `ACS_PROMPT_FILE`, for example when a human started
   it by hand. It gets `No prompt reference is recorded for this
   session; skipping the diff.`, and its first line says `Your system
   prompt is the one from an earlier start.` A diff longer than 200
   lines is replaced by the names of the parts that changed, and the
   command that still shows it in full.
3. For an agent type with `watch: true`, whether a wait is currently
   armed for this session, and, if not, its stored cursor and the
   command to arm one — the same fact and the same command a refused
   stop already gives.
4. For a task session, a reminder that the board is the source of
   truth, not the session's own summary of it: `Run acs show ID: the
   board is the truth, your summary is not.`

This does not change when a session should acknowledge a prompt change
(`acs prompt --ack`, see [Stale prompts](prompt-composition.md#stale-prompts)):
the hook only shows the session what changed, on the one occasion it is
most likely to have lost track of it.

## Sessions waiting for input

A `session.waiting` event marks a session that is stuck at a prompt
inside its own window — not a question on the board, but a permission
prompt or similar. No other hook catches this, because the session's
turn never ends while it waits. A harness decides which of its own
notifications mean this, and gives its own message for it. A
notification that does not need a human — Claude Code's own idle
notification, for example — records nothing, because `session.stopped`
already reports every ordinary end of a turn.

Claude Code reports a wait in two ways. Its `PermissionRequest` hook runs
as soon as a dialog opens, and `acs hook permission-request` records the
tool and the kind of the wait. The line of `acs log` and of the dashboard
then says what the session waits for:

| Tool of the dialog | `kind` | The line says |
|---|---|---|
| `ExitPlanMode` | `plan` | waits for the approval of its plan |
| `AskUserQuestion` | `question` | waits for an answer to its question |
| any other tool | `permission` | waits for a permission to use TOOL |

Its `Notification` hook runs some seconds later, and `acs hook waiting`
records the text of the notification. For a dialog that runs no
`PermissionRequest` hook, this is the only report. Its line has no kind
and no tool, and says "waits for input".

So that one dialog gives one line, neither `acs hook waiting` nor `acs
hook permission-request` writes anything when the latest event of the
session is already `session.waiting` and the session used no tool after it.
A queued prompt counts as an event of the session: a waiting report that
comes after it writes a line again, also for a dialog that has one.

This has two other limits. After a denial, a second dialog with no event or tool
use before it writes nothing, and the first line keeps its tool. A tool
that runs while the dialog is open, in parallel or in a subagent, ends the
mark, and the late notification then writes a second line.

The hook runs only if the harness runs it. A dispatcher that the harness
calls once for each event must be registered for `PermissionRequest` too;
`acs hooks status` reports the drop-in script, not that registration. For
Claude Code with such a dispatcher, the entry under `hooks` in
`~/.claude/settings.json` is, with the path of your dispatcher:

```json
"PermissionRequest": [
  { "hooks": [ { "type": "command", "command": "~/.claude/scripts/hooks/dispatch.sh PermissionRequest" } ] }
]
```

For a task whose session waits, `acs show` says what for and since when, the
board's Active table marks it, and the dashboard lists it under "Needs
you". The mark ends with the first of these:

- a `session.stopped`, a `session.ended`, or any other event from that
  agent on the task, a queued prompt excepted;
- a tool use of the session or of one of its subagents, a failed one
  included;
- a move of the task to a different status.

No hook reports the answer to a dialog. After an approval, the mark stays
until the tool that the session asked about ends.

## How to write a brief

An agent type's own prose file, and a status's activity file, are both
procedure: what the role does, and how. Keep out anything a command
could check instead. A condition `acs` can examine belongs in the
profile, as a validator, because a mechanical check is the one layer an
agent cannot forget or misread.

A brief a session reads at spawn time works; a rule buried where
nothing ever loads it does not. Entering a status is itself the trigger
that puts the right activity file in front of the session. Write each
file to stand on its own, for the one status or the one role it covers,
rather than assume that an earlier file's content still applies.

`notes/STATUS/ROLE.md`, at the nearest level of a profile's `extends:`
chain that has one, appends inside a composed prompt's entry for that
(status, role) pair — the place to add words for one role's turn in one
status, without touching that role's own general prose file. See
[Prompt composition](prompt-composition.md#the-four-parts) for exactly
where this text lands.
