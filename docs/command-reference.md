# The command reference

Every command takes an optional `-C DIR` before its name, naming the
project root. Without it, `acs` uses `ACS_BOARD`. Without that, a harness
session uses the board that the session index names for it (see
[Hooks](agents.md#hooks)), and any other caller uses the current
directory and its parents. A task worktree can hold a copy of `acs.yaml`,
so the index comes before the walk up from the current directory. An
entry for a board that is gone is ignored.

When `ACS_AGENT` is empty, a harness session takes its agent from its
record on that board. The task comes from `ACS_TASK`, or else from a record
that names the same agent as the command. `-C`, `ACS_BOARD`, `ACS_AGENT` and
`ACS_TASK` always come first.
A harness session with no record on the board, and with `ACS_AGENT`
empty, is never taken as the human: a command that needs the actor
refuses it, `acs list` shows no transitions, and `acs show` shows the
refusal in their place. A command that loads no board, such as `acs version`,
`acs init` or `acs check FILE`, does not read the index.
`acs prompt --diff` and `--ack` still need `ACS_PROMPT_FILE`.

`-C` with no directory after it, or an empty one (`-C ""`), exits 2 with
`acs: -C needs a directory`, without reading `ACS_BOARD` or opening any
project. `acs -h`, `acs --help` or `acs help` prints the command list;
`acs` with no arguments prints the same list and exits 2. The list has the
commands of acs, then those that the [profile of the board](#commands-of-the-profile)
names. With no board, it has the commands of acs only, and says so.

## Commands of the profile

A profile gives a type of items a [command](profile-reference.md#commands-of-a-profile)
that opens an item and a command for each outcome. `acs` reads them from the
profile of the board. With no board, or when the profile does not name it, such
a command is not known.

| Command of | Usage | What it does |
|---|---|---|
| `open` | `ID [--hold] [--arg NAME=VALUE] [--file F] [TEXT]` | Opens an item, and prints nothing. `TEXT` is the argument `text` of the type, and each other argument is an `--arg`. A type with no `text` argument takes no `TEXT`, and a required argument is required here. A type with `open.hold: opener` takes `--hold`, which makes the item [hold the task](profile-reference.md#holds). |
| an outcome whose note is not required | `ID [SEQ...]`, or `ID SEQ [--file F] NOTE` | Closes the items `SEQ` of the type, or every open one, in one write. A `NOTE` goes with exactly one `SEQ`. |
| an outcome with `note: required` | `ID SEQ [--file F] NOTE` | Closes the item `SEQ` with the note. |
| an outcome of a type with `response: text` | `ID SEQ [--file F] [NOTE]` | Closes the one item `SEQ`. `NOTE` is the answer, and can be a number. An outcome with `note: required` requires it. |

A command that two types name on an outcome closes items of both, so
`ID SEQ NOTE` closes the item of that number, of whichever type it is. The
types take one form: all need a note, or all give an answer as text, or none
does either. `acs check` refuses a command whose types differ.

The root profile names [`acs assume`](#acs-assume), [`acs ack`](#acs-ack),
[`acs reject`](#acs-reject) and [`acs withdraw`](#acs-withdraw).

## Exit codes

| Code | Meaning |
|---|---|
| 0 | Success. |
| 1 | The command refused, or failed. `acs` prints `acs COMMAND: reason` to standard error. See [Troubleshooting](troubleshooting.md). |
| 2 | No command was given, or the command name is not known. With no board, the message says why the [commands of a profile](#commands-of-the-profile) are not known. When the profile of the board does not load, a name that is not a command of acs exits 1 with the reason. `acs otel` also exits 2 when it has no endpoint, or the protocol is not `http/protobuf`. |
| 3 | Only from `acs wait --timeout`: the timeout elapsed with no match. `acs wait` already printed its own outcome, so nothing more goes to standard error. |

## `acs init`

```
acs init --name N --prefix P --profile REF [--workdir DIR] [--knowledge DIR] [--worktrees DIR] [--checkpoint push|local|off] [--live]
```

Makes `DIR` (or the current directory) a project root: writes `acs.yaml`
and starts an empty `BOARD.log`. `--name` and `--prefix` are required
for a new project. See [The project file,
acs.yaml](profile-reference.md#the-project-file-acsyaml) for each flag's
field. `acs init` checks `acs.yaml`'s fields, the profile, the actor and
the guard of a development build before its first write. A refusal for
one of these leaves the directory as it was. A failure after that point,
such as a file that cannot be written, removes nothing.

In a folder that already has an `acs.yaml`, `acs init` keeps that file
and the log. It reads no field from the flags: it ignores `--name`,
`--prefix` and `--live` without a message. `--profile REF` still writes
a missing `profile.yaml` and `agents/coordinator.md`. A development
build still refuses an `acs.yaml` that has no `fixture: true`. To change
a project's fields, edit `acs.yaml`.

A development build (`acs version`'s second line is `dev`) writes
`fixture: true` into a fresh `acs.yaml`, unless `--live` is given: see
[Fixtures and a development
build](running-a-project.md#fixtures-and-a-development-build). A release
build never writes it, and ignores `--live`.

With `--profile`, and no `profile.yaml` in the project root yet, it also
writes one: a fresh profile that extends `REF` (see
[Finding a profile](profile-reference.md#finding-a-profile)), and
`agents/coordinator.md` with the project's own facts — where the code is,
from `--workdir`, and where its design notes and decisions live, from
`--knowledge` — filled in, or left as a `<<FILL: ...>>` placeholder for
`acs check` to report. It never overwrites a `profile.yaml` that is
already there. With no `--profile`, `acs.yaml`'s own `profile:` field
stays `profile.yaml`: today's behaviour, for a project that already has
a profile file of its own. See
[Start a new project](start-a-project.md) for the full walkthrough, run
for real.

```
$ acs -C /tmp/demo init --name demo --prefix DEMO --profile ~/src/acs/examples/personal/profile.yaml
wrote profile.yaml (extends ~/src/acs/examples/personal/profile.yaml) and agents/coordinator.md
project demo in /tmp/demo, profile personal
2 placeholder(s) left to fill in; run `acs check` to see them
```

## `acs create`

```
acs create --title T [--type T] [--id ID] [--blocked-by IDS] [--after IDS] [--stacked-on ID] [--body TEXT] [--priority N] [--label NAME=VALUE]
```

Records a new task. `--type` names a task type; a profile with exactly
one task type does not need it. `--id` picks a specific ID, instead of
the next free one for the project's prefix. `--blocked-by` is a
comma-separated list of task IDs. `--after` is a comma-separated list of
task IDs that this task finishes after. `--stacked-on` names the task that
this task is stacked on; see [Tasks](concepts.md#tasks) for what it must
be. `--label NAME=VALUE` (repeatable) sets
a label; see [Tasks](concepts.md#tasks) for the name and value rules.
Text after the flags, with no `--title`, becomes the title.
A `--body` that is only `-` is refused.

```
$ acs create --title "Write the parser" --type feature
DEMO-1 Write the parser (new)
```

## `acs edit`

```
acs edit ID [--title T] [--body B | --body-file F] [--blocked-by IDS | --add-blocker ID | --remove-blocker ID] [--after IDS | --add-after ID | --remove-after ID] [--stacked-on ID | --unstack] [--priority N] [--label NAME=VALUE] [--unlabel NAME]
```

Changes the title, the body, the blockers, the after list, the base
task, the priority or the labels of a task. Give at least one flag.
`--body-file` reads the new body from a file. `--blocked-by` replaces
the full blocker list (empty clears it); `--add-blocker` and
`--remove-blocker` are repeatable and change the list instead — do not
combine either with `--blocked-by`. `--after` replaces the after list
(empty clears it); `--add-after` and `--remove-after` are repeatable and
change it instead — do not combine either with `--after`. `--stacked-on
ID` makes ID the base task, and `--unstack` removes it; give one or the
other. `--priority none` clears the priority. `--label NAME=VALUE` and
`--unlabel NAME` are each repeatable, and can be combined, but not on
the same name. See [Tasks](concepts.md#tasks) for when an edit is, and
is not, allowed. A `--body` that is only `-` is refused.

```
$ acs edit DEMO-1 --title "a new title"
acs edit: DEMO-1 is done; a done task is not edited
```

## `acs list`

```
acs list [-o|--output table|yaml|json|csv|mermaid] [--full] [--all] [--stale] [--where KEY=VALUE] [--status V] [--owner V] [--type V] [--label NAME=VALUE]
```

Shows every task. `-o` (or `--output`) picks the format; `table` is the
default. `--full` adds each task's body and history to `yaml` and
`json`. `--all` (mermaid only) also shows tasks whose category is
`done`. `--stale` keeps only the stale tasks; in a table, it prints the
`stale:` line of each, as `acs wait` does, then a `background:` line for
each task that is quiet while its session has background work or a
scheduled prompt. See
[Stale tasks](running-a-project.md#stale-tasks). See [Filters](#filters) for `--where`, `--status`, `--owner`,
`--type` and `--label`.

```
$ acs list
DEMO-1  none  new  Write the parser
```

```
$ acs list -o mermaid
flowchart LR
    DEMO_1["DEMO-1: Write the parser (in-progress)"]:::active
    classDef active fill:#dbeafe,stroke:#2563eb,color:#111827
```

`acs list -o csv` writes a header row (`id,priority,title,type,workflow,
status,category,owner,since,blockers`) then one row per task; `priority`
is `none` for a task with none, and `blockers` lists blocked-by IDs
separated by a space.

## `acs limits`

```
acs limits [-o|--output table|json]
```

Shows how full each limit of the profile is: one line for each limit, with
its name, its count, its maximum and the IDs of the tasks that hold a
slot. The named limits are first, then the limits of the agent types, each
group by name. The count is the count that a move is checked against, so a
task that waits in an interrupt is not counted. See
[Work-in-progress limits](concepts.md#work-in-progress-limits).

```
$ acs limits
in-flight  2 of 8  DEMO-1 DEMO-4
developer  1 of 4  DEMO-1
```

`-o json` gives the same as a list, in the same order. Each entry has
`kind`, `name`, `max`, `count` and `tasks`. `kind` is `limit` for a named
limit and `agent` for the limit of an agent type: the two can have the
same name. With no limit of either kind, the
command prints `no limits` (with `-o json`, an empty list) and exits 0.

## `acs show`

```
acs show [ID] [-o|--output text|yaml|json] [--history-full] [--sections LIST] [--color auto|always|never]
```

With no ID, `acs show` shows the task in `ACS_TASK`, or else the task of
the session's record. With neither, it fails with the usage line.

Shows one task, and the transitions the caller can do from it now, with
the reason beside each one that is blocked. A transition that an open item
[holds](profile-reference.md#holds) names each such item. `-o` (or `--output`) defaults
to `text`.
`--history-full` also prints the old and the new value of each field an
edit changed, and the full old body. For each pointer that the engine could
not [deliver](profile-reference.md#route), the header has a line
`not delivered: TYPE #SEQ OUTCOME to ROLE: WHY`, and `-o json` has the list
`undelivered`. `--sections` picks, and orders, the
sections the text or structured output prints — see
[`acs show`'s sections and color](#acs-shows-sections-and-color), below.

```
$ acs show DEMO-1
DEMO-1  Write the parser
type feature, workflow delivery
status new (todo, owner coordinator) since 2026-09-20 17:07Z
priority none

transitions for human (from session 77982911):
  start: -> in-progress  (coordinator, human)
  drop: -> dropped  (human)

history:
  #2 2026-09-20 17:07Z human (session 77982911) created **DEMO-1** Write the parser
```

### `acs show`'s sections and color

The text format has eight sections, in this default order: `header`,
`sessions`, `links`, `labels`, `body`, `notes`, `transitions`, `history`.
`--sections header,transitions` prints only those two, in that order;
`--sections -history` drops one section and keeps the rest in their
default order — do not mix the two styles in one value. `-o yaml|json`
uses the same flag as a field filter; with no `--sections`, it prints
every field, the way it always did.

`acs show` colors its text output only when standard output is a
terminal: the status by category, an open transition in one color, a
blocked one in a different color with its reason, the two headings
`transitions` and `history` in bold, a task ID and each blocked-by ID in
a third color, and the history dimmed. `--color auto|always|never` picks
the mode; `NO_COLOR` (any value) turns color off, unless an explicit
`--color` flag is given, which wins over both `NO_COLOR` and the config
file. [The user config file](profile-reference.md#the-user-config-file)
sets a human's own defaults for `sections` and `color` below both of
those; it is read only on a terminal, so it never changes an agent's or
a script's output.

### Structured output: the `yaml` and `json` fields

`acs show -o yaml|json` and `acs list -o yaml|json` print the same
fields, in `lower_snake_case`, whether the task comes from `show` or
`list`. Read these formats in a script; do not parse the text output.

| Field | Meaning |
|---|---|
| `id`, `title`, `type`, `workflow`, `status` | The task's own values. |
| `category`, `owner` | From the task's current status, in the profile. |
| `emoji` | The task's emoji: its `emoji` label when that is valid, and otherwise one emoji of a fixed list, picked by a hash of the ID, so the same ID always gets the same emoji. Always set. |
| `priority` | A number where 1 is first; left out if the task has none. |
| `since` | When the current status began, in RFC 3339. |
| `workdir`, `branch` | Set by the `worktree.create` and `branch.create` actions, when the task has them. `worktree.create` also sets them from a `branch` link that names an existing branch of `origin`. |
| `branch_from` | The branch that `branch.create` started a stacked task from; left out if the task has none. The text form prints it after the branch: `branch NAME (from FROM)`. |
| `blocked_by` | The task IDs this task names as its blockers. |
| `blocks` | The task IDs that name this task as a blocker. |
| `stacked_on`, `stacked_on_branch`, `stacked_on_status` | The base task this task is stacked on, with the base's branch and status; left out if the task has none. |
| `stacked_by` | The task IDs that are stacked on this task. |
| `after`, `awaited_by` | The task IDs this task finishes after, and the task IDs that list this task in their after list. |
| `waits_for` | The blockers that are not done yet, plus the task an `ask --blocked-by` interrupt names. |
| `last_note` | The task's last note. |
| `undelivered` | The pointers that were not delivered: `item`, `type`, `outcome`, `to` and `why`, which is empty before the first attempt. |
| `links` | The task's outside references, by kind, from `acs link`. |
| `labels` | The task's labels, by name, from `acs create`/`acs edit --label`. |
| `sessions` | One entry per session on the task. Each has `agent`, `session_id`, `name`, `backend`, `ref`, `started`, `state` (`spawned`, `started`, `waiting`, `stopped`, `ended` or `closed`), `state_since`, `message`, `background` (see [Background work](agents.md#background-work-at-the-end-of-a-turn): `known`, `work` with the `kind`, `id`, `text` and `schedule` of each piece, and `before_turn` when a turn started after the stop that reported it; `known` true with no `work` means none. `acs show` prints it on a line under the line of each session that is not closed: `background: command "make build"`, `background: none` or `background: not known`, with `(from before this turn)` when `before_turn` is set), `waits` (in state `waiting`, what the session waits for, for example `waits for a permission to use Bash`, when the report gave a kind; `message` then holds the same words), `last_activity`, `last_tool` and `can_focus` (true when `backend` can bring its window to the front, for the dashboard's own button that shows the window). `session_id`, `started` and `message` stay empty until a hook fires. A new turn (`session.turn-started`) sets `state` to `started`, and a later stop, wait or end replaces it. A queued prompt (`session.prompt-queued`) does not change `state`. `turn_origin` is `human`, `background` or `unknown`: what gave the session the prompt of its current or last turn (see [The origin of a turn](agents.md#the-origin-of-a-turn)). `last_activity` and `last_tool` are the time and the tool name of the session's last tool use, empty when it has none. A tool use that is newer than the session's last hook event sets `state` to `started`, as a tool call proves a turn; a closed session stays closed. `acs show` prints it on the session line as `last activity 12s ago (Read)`. `in_tool` and `in_tool_since` are the tool that a `started` session runs now and its start, empty when it runs none; `acs show` then prints `in Bash for 40s` in place of the last activity. See [Hooks](agents.md#hooks). `subagent` is what the harness reported about the tool calls of the session's subagents: `in_tool` and `in_tool_since` for the call that has run longest, missing when none runs and for a session that ended or closed, and `last_activity`, the time of the last tool use of a subagent. With no `subagent`, it is not known if a subagent runs; it never means that none does. A subagent's call changes none of `state`, `last_activity`, `last_tool`, `in_tool` and `in_tool_since` of the session, except that a subagent's tool use ends a `waiting` state. `process_gone` is true for a live session (any `state` but `ended` and `closed`) whose recorded harness process no longer runs; a session whose latest start recorded no process never has it. `acs show` adds `its process is gone` to the session line, also for a session that acs recorded as ended with the reason `gone`; `acs list` does not look. The dashboard also sets `process_gone_since`, the time it first saw the process gone. Neither `process_gone` nor `process_gone_since` is in the log. `prompt` is `current`, `acked` or `stale`, empty for a session with no recorded prompt hash; `prompt_hash` and `prompt_since` go with it. See [Stale prompts](prompt-composition.md#stale-prompts). |
| `return_deferred` | Set only when a limit defers the return of a task from an interrupt (see `acs answer`): when the return will run, for example `returns to in-progress when a developer slot frees`, `returns to in-progress when the limit in-flight frees` or `returns to in-progress at the next acs poll`; left out otherwise. |
| `stale` | Set only when the task is stale now (see [Stale tasks](running-a-project.md#stale-tasks)): `since`, the time of the task's last event, and `session`, the state of the owner's session (`idle`, `ended`, `gone` or `none`). |
| `transitions` | The transitions open from the task's current status, for the caller. Each has `name` (empty for the synthetic `ask`/`answer` options), `verb`, `to`, `restrict`, `on`, `blocked` (why the caller cannot do it now) and `info` (a check or an action that runs at the time of the move). |
| `body` | The task's own text. |
| `history` | One entry per event on the task: `sequence`, `time`, `actor`, `type` and `summary` — the same line `acs log` prints. A `check.ran` entry also has `output`, the output of the command; the field is left out when empty. |

`acs list -o yaml|json` leaves `body` and `history` out, unless
`--full` is given. `acs show --history-full` expands each `history`
entry's `summary` to its full form — old and new value, where the event
carries them — in text, `yaml` and `json` alike.

## `acs prompt`

```
acs prompt ID
acs prompt --role TYPE [--status S] [--task ID]
acs prompt --diff
acs prompt --ack
```

`acs prompt ID` prints the composed prompt of the owner of task `ID`'s
current status. `acs prompt --role TYPE` (or `--role coordinator`) prints
that role's full composed prompt, every status it covers; `--status S`
limits it to one status, as a preview. When more than one workflow has that
status, their sections come in the order of the workflow names. `--task ID`
composes the prompt for that task, so that a condition in the prose sees its
facts; without it, the prompt is the one for no task. See
[Prompt composition](prompt-composition.md).

```
$ acs prompt --role coordinator | head -3
You are the coordinator of demo, a project that ACS
coordinates. `ACS_AGENT` names your agent type; `ACS_BOARD` names the
project root. You never act as the human: only a human uses `--force`.
```

`acs prompt --diff` and `acs prompt --ack` act on the calling session's own
prompt, from its `ACS_AGENT`, `ACS_TASK` and `ACS_PROMPT_FILE`
environment — the ones `acs spawn` and `agent.spawn` set. They do not read
`ACS_PROMPT_HASH`: only the notice of a stale prompt does. A variable that
is not set comes from the session's record, by the rule at the top of this
page. The file has no record. Neither takes
`--role`, `--status` or `--task`, or any argument. `--diff` prints a unified
diff, grouped by the composition's own named parts, between the session's
own reference and the prompt composed now; empty, it says so instead.
`--ack` records that the session has read the change: a
`session.prompt-acked` event with the old and the new hash, and a new
reference for the next `--diff`. See [Stale
prompts](prompt-composition.md#stale-prompts).

## `acs spawn`

```
acs spawn ID [--cwd DIR] [--permission-mode MODE] [--force-new]
```

Starts, or finds, the session that owns task `ID`'s current status.
Refuses if that owner is not a task-scope agent type — see
[Agent scope](profile-reference.md#agent-scope). `--cwd` overrides the
owner's own `cwd` field; without it, [Where a session works](profile-reference.md#where-a-session-works)
decides. `--permission-mode` picks the session's permission mode; the
default depends on the harness. `--force-new`, human only, starts a
session although the log shows one is live, for a session that hangs.
The new session starts at once. acs types nothing into the old session
and does not close it: close its tab yourself, or two sessions work on
the task. The `agents.close` action and `instance: new` close a live
session, also with no message and no wait for its turn to end.
`ACS_BACKEND=cmux|terminal|none` overrides the backend `acs spawn` would
otherwise pick by machine. In cmux the session is a tab, named by its
agent type, of the one workspace of the task, titled `EMOJI ID`; a
workspace in the old shape, `ID AGENT`, is left alone while its session
runs and converts when the session is dead. See
[Agents](agents.md#spawning-a-session) and
[Agents](agents.md#workspaces-and-tabs-in-cmux).

```
$ ACS_BACKEND=none acs spawn DEMO-1
acs-demo-DEMO-1-developer: not started (ACS_BACKEND=none) none:1 on none (harness claude-code, /tmp/demo)
```

## `acs start`

```
acs start TYPE [--permission-mode MODE] [--force-new]
```

Starts the session for a project-scope agent type: the coordinator,
always, or a different one the profile declares, such as an architect.
Human only, and only from a real terminal — refuses when the calling
shell belongs to an agent session. Refuses a task-scope agent type too,
since there is no task for it to own. Unlike `acs spawn`, it never finds
and reuses a session silently while it runs: with a live session on
record, a second `acs start TYPE` refuses outright, naming the session
it already recorded. The session's process decides whether it is live,
by the rule of [`acs up`](#acs-up). The backend and the title of a
workspace do not decide.

With a session that is not live instead — by the same rule — `acs start`
resumes it: with a harness session ID on record for it, it asks the
harness to continue that session, in the same environment and cwd a
fresh start would use, and reports `resumed`; with no such ID, it starts
a wholly new session in its place, and reports a note on stderr saying
why. A harness that cannot resume the recorded ID is a refusal instead,
naming `--force-new` as the way past it. `--permission-mode` picks the
session's permission mode; the default depends on the harness.
`--force-new` skips the live check and the resume, and starts a session
regardless, for one that hangs. It does not close the old session: close
its tab yourself, or two sessions work at once. `ACS_BACKEND=cmux|terminal|none`
overrides the backend `acs start` would otherwise pick by machine, the
way it does for `acs spawn`. See [Start a new
project](start-a-project.md#start-the-coordinator) and
[Agents](agents.md#starting-the-coordinator).

```
$ ACS_BACKEND=none acs start coordinator
acs-demo-coordinator: not started (ACS_BACKEND=none) none:1 on none (harness claude-code)
```

A later `acs start coordinator` while that session is live refuses.
Under `ACS_BACKEND=none` no process exists, so here it is live because
it was spawned less than 10 minutes ago and has sent no start event:

```
$ ACS_BACKEND=none acs start coordinator
acs start: coordinator already has a live session (none:1); pass --force-new to start another
```

Once the session's own `session.started` hook event, with its harness
session ID, and then its `session.ended` event are on record, the same
command resumes it instead of starting a new one:

```
$ ACS_BACKEND=none acs start coordinator
acs-demo-coordinator: not resumed (ACS_BACKEND=none) none:1 on none (harness claude-code)
acs start: resumed harness session 3f1a2b9c-...
```

## `acs up`

```
acs up [--dry-run] [--all] [--no-dashboard] [--no-otel] [--no-relay]
```

Brings back the sessions of the project that are necessary now, the
dashboard, the [relay](#acs-relay), and, when an OTLP endpoint is set, the trace exporter. After a restart: open cmux, then run `acs up` in it, or let
[cmux run it at its start](dashboard-app.md#cmux-starts-the-dashboard). Human
only, as `acs start` is. Run it again at any time: it leaves alone what
runs, and that includes what cmux resumed itself.

`acs up` examines this set: the coordinator, always (it starts fresh when the project never
had one); every other project agent type whose last session acs did not
close; every agent type whose last session on a task that is not in a
done-category status acs did not close; the dashboard; and the relay. Not every
member of the set comes back.

For a task, only the session of the agent type that owns the status of the
task comes back. In `awaiting-decision`, `awaiting-task` or a different
interrupt status, this is the owner of the status that the task returns
to. A task gets no session when the human, the coordinator or the system
owns its status. A task in a frozen status that is not an interrupt gets
none. `--all` brings back every session of the set.

Each dead session that is left out gets one line: `ACS-12 developer:
skipped: comes back when the task moves to it`. acs records that the
session ended, with the reason `gone`, so `acs show` and the dashboard do
not show it as alive. A session that never sent a start event has no end
to record; it stays as it was. The next move that gives the task to the
agent type of a left-out session treats it as any dead session. A session
with a harness session ID is resumed with its conversation, and one with
none is started fresh. A status with `instance: new` also starts a new
one. A session that runs is left alone, whichever agent type owns the
status.

Each session that comes back goes through the decision of `acs start` and
`acs spawn`, under the same lock:

- A session that runs is left alone. It runs when the process that the
  log recorded for it runs. With no process on record, or a recorded
  process that is gone, it runs when a process of its harness carries
  the session's name (`--name NAME` for Claude Code). The line says
  which: `alive (process 1234)` or `alive (found by name)`. A session
  spawned less than 10 minutes ago that sent no start event is `alive`
  with no reason. In three cases acs does not look for a name, and a
  session with no recorded process is alive: the session has no name,
  its harness is not known, or the process table cannot be read. The
  line says why. With a readable table, such a session is dead when no
  process carries its name.
- A dead session with a harness session ID is resumed: its windows close
  and one opens at the same place.
- A dead session with no ID is started fresh when it has work now, and
  skipped otherwise. The next move that needs it starts it.

A session has work now when its agent type owns the current status of its
task, or when it is a project agent with `watch: true`; the coordinator
always has. A resumed session with work gets the restored pointer as its
first message. A resumed session with no work gets no message, so it costs
nothing until it is needed. A session that runs, has work, and has started
no turn since it came up (cmux resumed it and nobody woke it) gets the same
pointer typed, and `acs up` waits for the turn that it starts.

The order is the task sessions by priority, then the project agents with
the coordinator last, so that it reads a board on which everything is up,
then the dashboard, the trace exporter and the relay. One failure does not stop the rest. The command prints
one line for each member, and exits with a status that is not zero when any
line failed:

```
$ acs up
ACS-12 developer: resumed (no process ran for it)
ACS-13 developer: woken
ACS-14 developer: alive (process 1234)
ACS-15 developer: skipped: comes back when the task moves to it
ACS-15 reviewer: resumed (its harness process is gone)
architect: skipped: its session is dead (its session ended) and the log holds no harness session ID; the next move that needs it starts one
coordinator: resumed
dashboard: started fresh: it does not answer on port 7413
otel: started
relay: started
```

The dashboard runs `acs dashboard` in the tab `dashboard` of the project
workspace, in the project's group. It is alive when the dashboard of the
project answers on its port, wherever it was started. If it does not,
`acs up` closes a tab with that place, if there is one, and starts a new
one. `--no-dashboard` leaves it out.

The next line is `acs otel`, the trace exporter. It is `skipped: not
configured` when no OTLP endpoint is set (see [`acs otel`](#acs-otel)),
`alive` when an `acs otel` process runs for the project, found by its
arguments `-C ROOT otel`, and `started` when `acs up` starts one. It runs
in the tab `otel` of the project workspace. The tab does not inherit the
shell that ran `acs up`, so `acs up` writes the `OTEL_*` variables of that
shell, headers included, into the launcher script, which only its owner can
read. Without a window backend (`ACS_BACKEND=none`) the process runs
detached, and its output goes to `prompts/acs-NAME-otel.log`. `--no-otel`
leaves it out; `--no-dashboard` does not affect it.

The last line is [`acs relay`](#acs-relay). It is `alive` when a relay runs
for the board, wherever it was started. If none runs, `acs up` starts one in
the tab `relay` of the project workspace, and the line is `started`. With
`ACS_BACKEND=none` there is no tab, so nothing runs, as for the dashboard.
`--no-relay` leaves it out. `--dry-run` prints
the same lines and changes nothing: no event, no start, no close, no
message. `ACS_BACKEND=cmux|terminal|none` overrides the backend, as for
`acs start`.

## `acs dashboard`

```
acs dashboard [--url] [--port N] [--open] [--no-reexec]
```

Serves the project as an HTTP JSON API, plus one live event stream, on
`127.0.0.1` only. The server is for the human, never an agent: it refuses to
start when `ACS_AGENT` is set, or the shell belongs to a harness
session. A development build that serves a project whose `acs.yaml`
carries `fixture: true` does not refuse: a tester runs it from an agent's
shell. Without `--port`, the port is a stable hash of the project
name, into 7300-7999; if that port is taken, `acs` names `--port` as the
fix. `--open` opens the URL in the browser. `Ctrl-C` stops it.

The page is at `/next/`, and `GET /` sends the browser to it. The page
shows the tasks of the project as a list, live. At the left are the saved
views and the filters. A task opens in a detail beside the list, with its
moves, its notes, its history and what waits for you. See
[The dashboard API](dashboard-api.md) for the page and every endpoint, and
[The dashboard as an installed app](dashboard-app.md) to install the page
as an app and to start the server at login.

The dashboard watches the binary it started from. When a new install
changes it on disk, and the file has stopped changing for 2 seconds, the
dashboard logs one line and restarts itself in place, on the same port;
the page's connection drops and reconnects on its own, the way it does
after any other lost connection. `--no-reexec` turns this off, for a
binary under development that changes often.

The restart waits for each write that the page started and that still runs:
a move, an answer, an acknowledgement, a rejection, a note or a priority
change. The server serves a write that comes during this wait, and waits for
it too. The page says in its header what the restart waits for. While a
restart waits, each write has a limit, counted from the start of the write:
the time limit of a check, 10 minutes, plus the wait that its checks report
for their turn. After that the
dashboard stops the check or the
script of the write, as an interrupted command is stopped (see
[Transitions](concepts.md#transitions)). A move
that is stopped is refused with a message about the restart. A built-in
action has no such stop: one minute later, the restart cuts it.

```
$ acs dashboard --port 7900
http://127.0.0.1:7900
```

`--url` prints the address of the project's dashboard on one line, and
ends. It starts no server, and it does not tell whether a dashboard
runs. The address has the port that the project's name gives, or the
port of `--port`. An agent can run it. It takes no `--open` and no
`--no-reexec`.

```
$ acs dashboard --url --port 7900
http://127.0.0.1:7900
```

## `acs otel`

```
acs otel [--once] [--replay] [--logs]
```

Derives OpenTelemetry spans from the event log and sends them to an
OTLP/HTTP endpoint. One task is one trace; see [Traces](concepts.md#traces)
for the spans. Nothing in the engine is instrumented: the command reads the
log, and never writes to it.

It reads the log from the start, and exports every span whose closing
event has a sequence above its cursor. A span whose closing event is not in
the log yet is not exported, so a trace grows while its task runs, and its
root span arrives when the task reaches a final status. Then it follows
the log, as the dashboard does, and exports each span the moment it closes.
`--once` exports what is pending and exits 0; on an empty log that sends
nothing. `--replay` deletes the cursor first, so the whole history goes
out again. Every ID is a function of the log, so a backend shows one copy of
a re-sent span in the trace view, but a metrics generator counts each copy.
So a replay goes onto a store without the history, or the counts multiply.
`--replay` prints a line on stderr before it sends. The line says that the
send is happening now, and that a store which holds the history counts every
span twice. The command does not check the store and does not stop.

A running `acs otel` loads the project again, before it derives, when
`acs.yaml` or a profile file changed. If the new files do not load, it keeps
the last good project and prints the reason once. The endpoint and the
resource stay as they were at the start.

The trace IDs come from the project name. If you change the name while
`acs otel` runs, later spans get new trace IDs, and an open trace splits.

A task can have a workflow that the profile does not have. `acs otel` then
prints one line for each such workflow, and the line names the first task
that has it. It exports the stays of such a task with an empty
`acs.status.category` and `acs.status.owner`. It
cannot know which status is final, so the task gets no root span. A status
that the profile does not have also gets an empty category and owner. The
cursor moves past these spans. After you put the workflow back in the
profile, only `--replay` sends them again with a category.

`--logs` also sends every event whose subject is a task as one OTLP log
record, so a backend shows a task live, event by event, while its spans are
still open. `otel: {logs: true}` in `acs.yaml` does the same. Logs are off
without one of them, because a backend may bill logs apart from traces. A
record has the body of the short type of the event (`task.noted`), the
time of the event, severity `INFO`, the `TraceId` of the task, and the
`SpanId` of the span the event falls in: the open turn or session for an
event of a session, the interrupt for a question and its answer, else the
open stay, and the root span once the task is final. Its attributes are
`acs.event.seq`, `acs.event.type`, `acs.actor` and `acs.task.id`, then the
data fields of the event, flattened under `acs.` with dots for nesting (a
list is its JSON text). Records go to the logs path of the same endpoint:
`/v1/logs` after `otel.endpoint`, or `OTEL_EXPORTER_OTLP_LOGS_ENDPOINT` and
`OTEL_EXPORTER_OTLP_ENDPOINT` in the environment. With only
`OTEL_EXPORTER_OTLP_TRACES_ENDPOINT` set, `--logs` exits 2.

The cursor is one sequence number in the file `prompts/otel-cursor` of the
project root, written after each successful export of spans and records. A
failed export leaves it, and `acs otel` tries again at the next change of
the log. A record is sent once for each sequence; `--replay` sends it
again.

The endpoint is the one the OpenTelemetry SDK variables name:

| Variable | Use |
|---|---|
| `OTEL_EXPORTER_OTLP_ENDPOINT`, `OTEL_EXPORTER_OTLP_TRACES_ENDPOINT`, `OTEL_EXPORTER_OTLP_LOGS_ENDPOINT` | Where to send. Without them, `otel.endpoint` of `acs.yaml` is used; `OTEL_EXPORTER_OTLP_LOGS_ENDPOINT` also wins over it for log records. |
| `OTEL_EXPORTER_OTLP_HEADERS` | Request headers, for example `x-token=secret`. Only the environment holds them: a project file carries no secret. |
| `OTEL_EXPORTER_OTLP_PROTOCOL` | Only `http/protobuf`. `grpc` is refused. |
| `OTEL_SERVICE_NAME`, `OTEL_RESOURCE_ATTRIBUTES` | The resource. `service.name` is the project name unless set. |

The resource also carries `service.version` (the version of `acs`),
`acs.project` and `acs.prefix`. With no endpoint anywhere, `acs otel` exits
2 with one line that names `OTEL_EXPORTER_OTLP_ENDPOINT` and `otel.endpoint`
in `acs.yaml`. See [Sending traces to a
backend](running-a-project.md#sending-traces-to-a-backend).

```
$ OTEL_EXPORTER_OTLP_ENDPOINT=http://localhost:4318 acs otel --once
$ acs otel
acs otel: no OTLP endpoint: set OTEL_EXPORTER_OTLP_ENDPOINT, or otel.endpoint in acs.yaml
```

## `acs move`

```
acs move ID STATUS [--note TEXT] [--force]
```

Moves a task to `STATUS`, by resolving the one transition, among those
from its current status with no `on:`, whose `restrict` admits the
caller. `--note` records a note with the move. `--force`, human only,
skips the conditions and the checks of the move, and each
[hold](profile-reference.md#holds) of an open item. A move into a status of
the category `done`, forced or not, withdraws each open
[item](concepts.md#items) that holds the task; each other item stays open. The actions of the
transition run, and an action that fails refuses the move. See
[Transitions](concepts.md#transitions).

A `--note` that is only `-` is refused.

```
$ acs move DEMO-1 in-progress
DEMO-1: new -> in-progress
```

When the move's `agent.spawn` finds a live session and cannot wake it, a
second line says so, with the error and the session:

```
DEMO-1: wake failed: wake not confirmed within 10s; send the developer's session (workspace:1) a pointer
```

## `acs ask`

```
acs ask ID [--blocked-by OTHER-ID] [--file F] [TEXT]
```

`--file F` reads the text from the file `F`, in place of `TEXT`; `--file -`
reads standard input. The text keeps its newlines, so a fenced command
needs no shell quoting. Give `TEXT` or `--file`, not both. The dashboard
shows the text as markdown.

A text that is only `-` is refused: to read standard input, write
`--file -`. A text that is one word, starts with `/`, `./` or `~/` and names
a file that exists is refused too: to record the file's content, write
`--file PATH`.

Moves a task to its workflow's decision interrupt, with `TEXT` as the
question, or to its task interrupt with `--blocked-by OTHER-ID` naming
the task it waits for. Works only from a status of category `active`. See
[Interrupts](concepts.md#interrupts).

```
$ acs ask DEMO-1 "which token format: text or binary?"
DEMO-1: in-progress -> awaiting-decision
```

## `acs answer`

```
acs answer ID [--question N] [--file F] TEXT
```

`--file F` reads the text from the file `F`, in place of `TEXT`; `--file -`
reads standard input. The text keeps its newlines, so a fenced command
needs no shell quoting. Give `TEXT` or `--file`, not both. The dashboard
shows the text as markdown.

A text that is only `-` is refused: to read standard input, write
`--file -`.

Records the answer to a decision interrupt, and returns the task to the
status it held before the interrupt.

`--question N` names the question that the text answers. `N` is the
sequence number of the event that asked it, as [`acs show`](#acs-show)
prints it in the history. The answer is refused, and nothing is written,
when that question is not the open question of the task: for example, a
different actor answered it, and the task now asks another. A question
whose answer is recorded and whose return is deferred is still open for
this command, so an answer that names it is accepted. "Needs you" and the
dashboard do not list that question, because it has an answer. Without the
flag, the command answers the open question.

```
$ acs answer DEMO-1 --question 5 "text, it is easier to debug"
acs answer: that question was already answered; the task now asks another
```

```
$ acs answer DEMO-1 "text, it is easier to debug"
DEMO-1: awaiting-decision -> in-progress
```

A wake of the owner's session that fails prints the same `wake failed` line
as [`acs move`](#acs-move) does.

If a limit refuses the return, and the actor is not a human, the answer
is recorded and the return is deferred: the task stays in its interrupt
until the limit has room. See [Work-in-progress
limits](concepts.md#work-in-progress-limits).

```
$ acs answer DEMO-1 "text, it is easier to debug"
DEMO-1: answer recorded; returns to in-progress when a developer slot frees
```

## `acs note`

```
acs note ID [--file F] TEXT
```

`--file F` reads the text from the file `F`, in place of `TEXT`; `--file -`
reads standard input. The text keeps its newlines, so a fenced command
needs no shell quoting. Give `TEXT` or `--file`, not both. The dashboard
shows the text as markdown.

A text that is only `-` is refused: to read standard input, write
`--file -`. A text that is one word, starts with `/`, `./` or `~/` and names
a file that exists is refused too: to record the file's content, write
`--file PATH`.

Records a progress note on a task. Does not move it. A note from an
actor other than an approval's own approver makes that approval stale —
see [Approvals and staleness](concepts.md#approvals-and-staleness).

```
$ acs note DEMO-1 "started reading the grammar"
```

## `acs assume`

```
acs assume ID [--file F] TEXT
```

`--file F` reads the text from the file `F`, in place of `TEXT`; `--file -`
reads standard input. The text keeps its newlines, so a fenced command
needs no shell quoting. Give `TEXT` or `--file`, not both. The dashboard
shows the text as markdown.

A text that is only `-` is refused: to read standard input, write
`--file -`. A text that is one word, starts with `/`, `./` or `~/` and names
a file that exists is refused too: to record the file's content, write
`--file PATH`.

Records a default the caller took instead of asking: it opens an
[item](concepts.md#items) of the type `assumption`. Does not make an
approval stale. See [Assumptions](concepts.md#assumptions).

```
$ acs assume DEMO-1 "use a hand-written recursive descent parser, because the grammar is small"
```

## `acs ack`

```
acs ack ID [SEQ...] | ID SEQ [--file F] NOTE
```

Human only. Acknowledges the assumptions named by `SEQ`, or every open
assumption on the task with no `SEQ`: it closes each with the outcome
`acknowledge`. A `NOTE` after a single `SEQ` is kept with the close, and the line that `acs ack`
prints then names the item. A `SEQ` can start with `#`, in quotes:
`'#6'`. Without quotes, a shell can read it as a comment, and the command then
acknowledges every open assumption. `--file F` reads
the `NOTE` from the file `F`.

When that outcome has a [route](profile-reference.md#route), the
command also delivers its pointers, as `acs item close` does.

```
$ acs ack DEMO-1
DEMO-1: acknowledged by human (from session 77982911)
```

## `acs reject`

```
acs reject ID SEQ [--file F] NOTE
```

`--file F` reads the text from the file `F`, in place of `TEXT`; `--file -`
reads standard input. The text keeps its newlines, so a fenced command
needs no shell quoting. Give `TEXT` or `--file`, not both. The dashboard
shows the text as markdown.

A text that is only `-` is refused: to read standard input, write
`--file -`.

Human only. Rejects the open assumption `SEQ` of a task, with a note that
says why. The note is required. The assumption closes with the outcome
`reject`, and `acs show`
prints the note under it. The task can be in any status, `done` included.
The command moves nothing. It is a waking event for the coordinator. The
command also gives a pointer to the session that the
[route](profile-reference.md#route) of the outcome names, and can resume or
start that session. A failed delivery does not fail the command: `acs show`
lists it.

```
$ acs reject DEMO-1 12 "use the project timeout, not a fixed 10 minutes"
DEMO-1: assumption #12 rejected by human (from session 77982911)
```

## `acs withdraw`

```
acs withdraw ID SEQ [--file F] NOTE
```

`--file F` reads the text from the file `F`, in place of `NOTE`; `--file -`
reads standard input. The text keeps its newlines. Give `NOTE` or `--file`,
not both.

A text that is only `-` is refused: to read standard input, write
`--file -`.

Records that the open assumption `SEQ` of a task no longer holds, with
`NOTE`, which is required, as the reason. The human can withdraw it. So can
the agent type that recorded it, from a session on that task or for the
project; the task of a session is its `ACS_TASK`. The assumption closes with
the outcome `withdraw`, and `acs show` marks it `(withdrawn)` and prints the reason under it. The
command moves nothing and wakes nobody.

```
$ acs withdraw DEMO-1 12 "the plan changed"
DEMO-1: assumption #12 withdrawn by architect
```

## `acs item`

```
acs item open ID TYPE [--arg NAME=VALUE] [--hold] [--file F] [TEXT]
acs item close ID ITEM OUTCOME [--file F] [NOTE]
acs item list [ID]
acs item help [TYPE]
```

Opens, closes and lists the [items](concepts.md#items) of a task, and shows
the types of items of the profile.

- `open` opens an item of the type `TYPE` on the task `ID` and prints its ID.
  `TEXT`, or `--file F`, is the argument `text`. `--arg NAME=VALUE` gives any
  argument of the type, and can be repeated. The type's `open.restrict` says
  who can open it. `--hold` makes the item [hold](profile-reference.md#holds)
  the task; only a type with `hold: opener` takes it.
- For a type whose [options the opener gives](profile-reference.md#a-choice),
  `OUTCOME` is one of the options.
- `close` closes the open item `ITEM` with `OUTCOME`. The outcome's
  `restrict` says who can choose it. An outcome with `note: required` needs
  `NOTE`. The first close of an item wins. When the outcome has a
  [route](profile-reference.md#route), the command delivers its pointers: it can
  type into a session, resume one or start one, and it waits for the turn.
- `list` prints a line for each open item of the task `ID`, or of every task.
- `help` prints each type, or `TYPE`: what an item of it means (the
  `description`), who opens it, what it holds, who chooses each outcome, and
  then the lines that the [composed prompt](prompt-composition.md#3-the-items)
  has for the type, for every role.

Only a human can close an open item whose type is no longer in the profile,
with any outcome.

With a profile that declares the type `remark`, as in
[Items](profile-reference.md#items):

```
$ acs item open DEMO-1 remark "the port is fixed"
DEMO-1: item #12 (remark) opened by developer
$ acs item close DEMO-1 12 seen
DEMO-1: item #12 closed with seen by human
```

## `acs link`

```
acs link ID KIND URL
```

Records an outside reference of a task, for example its pull request.
`KIND` is a free lower-case word; a later link of the same kind replaces
the earlier one.

```
$ acs link DEMO-1 pr https://github.com/example/repo/pull/1
DEMO-1: linked pr https://github.com/example/repo/pull/1
```

## `acs approve`

```
acs approve ID [--note TEXT]
```

Records an approval on a task, as the caller. See
[Approvals and staleness](concepts.md#approvals-and-staleness) for what
clears, and what cancels, one.

A `--note` that is only `-` is refused.

```
$ acs approve DEMO-7 --note "looks correct"
DEMO-7: approved by human (from session 982f9e1d)
```

## `acs render`

```
acs render
```

Writes `BOARD.md` from the log. Every command that changes the log also
renders; run this by hand only to refresh `BOARD.md` with no other
change, for example after a manual `acs restore`.

```
$ acs render
/tmp/demo/BOARD.md
```

## `acs checkpoint`

```
acs checkpoint [--push=false] [--push-only]
```

Commits the log to `refs/acs/boards/<name>` in the project's git
repository, as parts of 4,096 lines, and pushes it, unless `--push=false`
is given. Only `--push` decides: the `checkpoint:` field of `acs.yaml`
sets the checkpoint that follows a write, and this command ignores it.
The command returns when its push has ended, prints the result, and
records it in `BOARD.push`. When the push fails, the command exits 1 and
says that the checkpoint is local.

`--push-only` makes no checkpoint: it pushes the ref that exists. It cannot be
used with `--push=false`. A command that changes a task starts the push of its
checkpoint in this way, as a process of its own, and does not wait for it. See
[Durability](durability.md#checkpoints).

On a board that is not a fixture, a [development build](running-a-project.md#fixtures-and-a-development-build)
refuses the command: it makes no commit and pushes nothing.

```
$ acs checkpoint --push=false
refs/acs/boards/demo 0264a8a23c01b16ed936d46c7e7eb8b8538c6d24: 8 events, unchanged, not pushed
```

## `acs restore`

```
acs restore
```

Compares the local checkpoint ref against the remote, and writes the
log from the newer one, if the local log does not already hold more.
The checkpoint can store the log as parts or as one file; the command
reads both. Refuses if the two are different histories. See
[Durability](durability.md#restore).

On a board that is not a fixture, a [development build](running-a-project.md#fixtures-and-a-development-build)
refuses the command before it fetches.

```
$ acs restore
restored 8 events from refs/acs/boards/demo
```

## `acs log`

```
acs log [-n N] [--since TIME] [--until TIME]
```

Prints events, one line each, in the format `acs show`'s history uses.
With no time flag, it prints the `N` most recent events (default 20).

`--since TIME` keeps the events at or after `TIME`. `--until TIME` keeps
the events before `TIME`: `--until` is exclusive, so two dates name whole
days. A `TIME` is one of two forms:

- A date, `2026-11-16`, which is midnight UTC.
- An RFC 3339 time, `2026-11-16T12:00:00Z`.

Any other form is an error that shows both forms. `--until` at or before
`--since` is an error. The flags filter on the time of the event, the time
that `acs show` prints.

With a time flag and no `-n`, `acs log` prints the whole window. With `-n`,
it prints the `N` most recent events of the window.

```
$ acs log -n 2
#8 2026-09-20 17:07Z human (session 77982911) answered **DEMO-1** awaiting-decision → in-progress (override): text, it is easier to debug
#9 2026-09-20 17:07Z human (session 77982911) linked **DEMO-1** pr: https://github.com/example/repo/pull/1
$ acs log --since 2026-09-20 --until 2026-09-21 -n 1
#9 2026-09-20 17:07Z human (session 77982911) linked **DEMO-1** pr: https://github.com/example/repo/pull/1
```

## `acs wait`

```
acs wait [--after SEQ] [--timeout DURATION] [--poll DURATION] [--settle DURATION] [--every-event] [--full]
acs wait --cursor
acs wait --reset-cursor[=SEQ]
```

Blocks until the log has a **waking** event from an actor other than
the caller: a kind that can need the caller's attention, such as a
task moved, a question asked or answered, a task created, or a failed
check. A **quiet** event, such as a passed check or a note on a task
in its `todo` status, does not end the wait by itself; it still prints
once a waking event does end the wait, in its own place in the order.
See [`acs wait`](running-a-project.md#acs-wait) for the full list of
waking and quiet kinds.

The start point is `SEQ`, or the caller's own stored cursor if `--after`
is not given. With no stored cursor, it is the last event of the log:
the wait does not print an event that came before it, and the same holds
after `--reset-cursor` with no value. `--timeout` gives up after
`DURATION` with no match, and exits 3. `--poll DURATION` (30 seconds
minimum) also runs an `acs poll` pass at that interval while it waits,
so a trigger's own move can end the wait too. While a
[relay](#acs-relay) runs for the board, the wait runs no pass: the relay
does, and its moves end the wait as any event does. The wait prints the
errors in the record of the relay's pass to standard error: each error once,
and again when it comes back after a pass without it. When the relay stops,
the wait runs the pass again at its next interval. A wait that ran a pass
prints the summary line of its last one (see [`acs poll`](#acs-poll)).
`--cursor` prints the caller's stored cursor, how many events follow it,
and how many of those are waking, then exits; `--reset-cursor` (human
only) sets or clears it.

```
$ acs wait --cursor
cursor: 42 (3 event(s) waiting, 1 waking)
```

On a match, `acs wait` prints every event since the start point,
waking and quiet alike, in log order, then a `next: acs wait ...`
line. It does not print on the first waking event it finds: it keeps
reading the log for `--settle DURATION` more (20 seconds by default),
so that a burst of events — a check, a link, a move, and a stopped
session, all from one hand-over — lands in one printed batch instead
of several. `--settle 0` turns this off: `acs wait` then prints as
soon as it finds one waking event, with nothing more collected. With
no waking event, 50 events of other actors, or 30 minutes since the
first of them, also end the wait, and it prints what came in, the
caller's own events included. The events of the caller alone never
end the wait.

`acs wait` also compares the [saved state](durability.md#the-saved-state) with
the state that it holds, about once a minute, and decodes no event of the log
to do it; it reads one line of the log. `--every-event` turns the compare off.
A difference ends the wait: the wait puts the saved state aside as
`BOARD.state.bad`, as `acs check` does, and prints the event
`project.state-differed` as the reason. The compare does nothing in some
cases, for example for a saved state that is ahead of the wait; see
[the saved state](durability.md#the-saved-state).

`acs wait` also ends when a task is stale, and then prints one
`stale: TASK in STATUS, silent DURATION, AGENT idle since TIME` line for
it after the events. A task is reported once for each silence. See
[Stale tasks](running-a-project.md#stale-tasks).

A task whose idle session has background work or a scheduled prompt is not
stale, and does not end a wait. `acs wait` prints a `background:` line for
such a task each time the wait ends on events or on a stale task. It prints
none after `--timeout` or with `--every-event`. The line of a stop names the
work that the session left running, for example `developer finished a turn
on **ACS-12**; a background command runs ("make check")`.

`--every-event` restores the plain rule `acs wait` used before it told
a waking event from a quiet one: the first event of any kind, from an
actor other than the caller, ends the wait at once, with no settling
and no limit on how long a quiet run of events can wait.

By default, `acs wait` prints one short line for each event. It cuts
free text — a note, a question, an answer, or another piece a line has
— to 200 characters. It cuts a `task.asked` question, or the last words
of a stopped or a waiting session (`session.stopped`,
`session.waiting`), to 500. A cut piece ends with ` … (acs show ID)`.

A body edit prints which fields changed, not the values. A created task
prints its title only. `--full` prints each event as `acs log` does,
with no cut.

`acs` keeps one cursor per project and agent type, in a file under
`prompts/cursors` in the project root. A fresh session of the same
agent type thus picks up exactly where the last one stopped.
`--after SEQ` overrides the cursor for that one run only, without
losing it: the stored cursor still moves to where that run stopped.

```
$ acs wait --cursor
no cursor
```

While it runs inside a harness session, `acs wait` also records itself
in a file under `prompts/waits`, named after the session. That file
holds the project, the session, the process ID and the start time; `acs
wait` removes it when it stops, and a record whose process no longer
runs counts as absent. Two waits of the same agent type cannot run at
once: the second is refused, naming the session that already holds one.
See [Watching](agents.md#watching) for what this record is for.

## `acs poll`

```
acs poll [--last]
```

Runs the probe of every `on:` transition from every task's current
status, and moves a task whose probe exits 0. See
[Triggers](running-a-project.md#triggers).

The probes of different tasks run at the same time, at most 8 at once.
The probes of one task run in their order, until one exits 0. The pass
sets the `ACS_*` variables of every probe from the board as it was when
the pass started. An `acs` command that a probe runs reads the current
board, which can already have a move of the same pass.

The pass makes the moves one at a time, in board order: the order in which
the tasks were created. So when a limit has room for only one of two
tasks, the older task moves. The pass does not move a task that changed
status after the pass started, and says so on a `not moved` line. An
earlier move of the same pass can cause such a change. The pass does not
run the probes of a task that was created after it started.

After the moves, the pass tries again each pointer of a
[route](profile-reference.md#route) that was not delivered, on a task that is
not final.

```
$ acs poll
DEMO-1: review -> done (on pr-merged: 4f2a9c1)
DEMO-2: waits for room: review -> in-progress (on pr-conflict): limit in-flight is full (1 of 1): DEMO-3
poll: 2 probes in 1.4s, 1 move, 0 errors, 1 move waits for room
```

The last line is the summary, and `acs poll` always prints it: the probes
that ran, the time, the moves, the errors, and the moves that wait for
room. A move that only limits refuse, a named limit among them, is not an
error: see
[Work-in-progress limits](concepts.md#work-in-progress-limits). A move that
an open item [holds](profile-reference.md#holds), and that no validator
refuses, is not an error either: its line says `held by an item`, and the
summary then ends with `N held by items`. Errors go to standard error.

`acs poll --last` runs no probe. It prints the record of the last pass,
whether `acs poll`, `acs wait --poll` or `acs relay` ran it:

```
$ acs poll --last
last pass: acs wait --poll, started 2026-09-20 17:07:00Z, ended 2026-09-20 17:07:02Z (40s ago)
poll: 3 probes in 1.9s, 0 moves, 0 errors, 0 moves wait for room
```

The record also has the moves, the moves that wait for room, the moves that
were not made and the errors of the pass. Only the record of the last pass stays.
A pass that still runs says `still runs`. A pass whose process stopped
before the pass was complete says `did not end`, and shows what it reached. The record
is the file `prompts/poll/last.json` beside the board. It is not in the
log. With no record, `acs poll --last` prints
`no polling pass is recorded`.

An interrupted pass, of `acs poll` or of `acs wait --poll`, stops its probes
(see [Transitions](concepts.md#transitions)). It makes no more moves, its
record says `did not end`, and the command ends by the signal.

A signal stops [`acs relay`](#acs-relay) in the same way, also during a pass.
It renders and checkpoints the moves that the pass made.

## `acs relay`

```
acs relay
```

Runs the pass of [`acs poll`](#acs-poll) for the board, again and again, until
you stop it. No agent has to run for a trigger to move a task. [`acs
up`](#acs-up) starts it in a tab of the project workspace.

The first pass runs at once. Each next pass starts 90 seconds after the last
one ended. To change the interval, set it in `acs.yaml`, as a duration of 30
seconds or more:

```yaml
relay:
  interval: 2m
```

The relay loads the project again when `acs.yaml` or a file of the profile
changes. When the `acs` binary is installed again, it restarts itself between
two passes. It prints each move. It prints an error once while the error repeats
from pass to pass, and again when it comes back after a pass without it. A changed
profile that does not agree with the log is such an error: the relay keeps the
last good one. An [`acs wait --poll`](#acs-wait) on the board prints, in the
same way, the errors that the record of the pass has: those of its probes and
moves, not those of a reload or of the render and checkpoint after the pass.
Read the last pass with `acs poll --last`.

Ctrl-C, SIGTERM and SIGHUP stop the relay. If the pass does not end, for
example because an action hangs, a second signal ends the process. Without a
second signal, the process ends after 10 seconds.

One relay runs for a board. A second `acs relay` ends with an error that
names the first:

```
$ acs relay
acs relay: a relay already runs for this board (pid 4711, started 2026-09-20T17:07:00Z)
```

The record of the running relay is the file `prompts/relay/relay.json` beside
the board. It is not in the log. The relay removes it when it stops. A record
whose process is gone, or that cannot be read, does not count. While a relay runs, [`acs wait
--poll`](#acs-wait) runs no pass, and the dashboard shows the age of the last
pass; with no relay the dashboard says so.

## `acs workflow`

```
acs workflow [TASK-TYPE...]
```

Prints a Mermaid state diagram of the named task types' workflows, or of
every task type with none given.

```
$ acs workflow feature
%% workflow delivery
stateDiagram-v2
    [*] --> new
    new : new (todo, coordinator)
    in_progress : in-progress (active, developer)
    ...
```

## `acs check`

```
acs check
acs check FILE
acs check DIR...
acs check --event SEQ
```

With no argument, validates the current project: its profile, and its
log against it. It refuses a profile whose log holds old events that
[`legacy:`](profile-reference.md#legacy) does not name, and it warns about
each open item whose type the profile no longer declares. `acs check FILE` validates a profile file alone, with no
project and no log. `acs check DIR...` validates each project directory
in turn, and names every one that fails — the check to run across
several projects before a change to a shared library profile lands.

`acs check` compares the [saved state](durability.md#the-saved-state),
`BOARD.state`, with a full read of the log. If they differ, it names the task
and the field, renames the file to `BOARD.state.bad`, records the event
`project.state-differed`, and exits with a non-zero code for as long as that
file exists. It removes a saved state that is damaged or does not fit the
log, and the temporary files of a saved state that a crash left.

In a project whose `checkpoint:` is `push`, `acs check` also reads the result
of the last push of a checkpoint, `BOARD.push`, and the checkpoint ref of the
remote. It prints a line and exits non-zero when the last push failed, or when the
remote ref is behind the local one. A push that still runs is not a fault. A
remote that `acs check` cannot read adds no line.

`acs check` parses each prose file as a
[template](prompt-composition.md#templates) and executes it with no task. It
prints one line for each file that fails, with the file and the line, and
refuses the project. `acs check FILE` only parses the prose files, because
it has no project to execute them in.

`acs check` makes sure that each script that the profile names is a
file that `acs` can read. It does this for the profile after the merge of its
`extends:` chain:

- a `check` validator of a transition;
- the `probe` of a trigger and the `run` script of an action, also when no
  transition uses them;
- the `check` of `acs.yaml`, at the top level and in each entry of
  `repos:`, for a check of a project.

It looks for each script where the engine looks when it runs the script.
The first word of a `check` command names a script when it contains a `/`,
or when it ends in `.sh` and is not a command in `PATH`. A command such as
`make check` names no script, and neither does a first word with shell
syntax, such as `$HOME/check.sh`.

`acs check` looks for the script of a `check` beside the profile file that
sets the transition, or beside `acs.yaml` for its own `check`. If it is not
there:

- A relative path with a `/` can be in a workdir, because the check runs
  there. For a profile, that is the workdir of the project or of a
  repository. For `acs.yaml`, it is the workdir of that repository.
- A word with no `/` can be a command in `PATH`.

`acs check FILE` has no workdir. It does not report a relative path with a
`/` that is not beside the profile.

Each missing script is one line with what names it and its path beside the
file that names it, and `acs check` exits with a non-zero code. It does not
run a script.

```
transition superseded of workflow delivery: check checks/pr-merged.sh not found at /src/demo/checks/pr-merged.sh
```

`acs check` also reads the prose files that a composed prompt includes.
These are the agent files of each agent type, from the last level of the
profile chain that sets `prompt_mode: replace`; the nearest
`notes/STATUS/ROLE.md` file for each status and role; and the
`activities/STATUS/SKILL.md` file of the owner of a status when no level
has a note file for it. It finds every `acs move TASK STATUS` command in
them. TASK is `$ACS_TASK`, `ID` or a task id such as `ACS-12`.
`acs check` refuses a command when no transition that the role of the file
may run leads to STATUS. For a note file, only a transition out of the
status of the note counts. A transition that fires on a trigger counts for
no role. A human may run every declared transition, so the prose of the
human names any declared status. Each refusal is one line with the file,
the line, the role, the status and the statuses that the role may move to,
and `acs check` exits with a non-zero code:

```
profiles/personal/agents/tester.md:25: acs move … human-review: the tester has no transition to human-review; it may move to in-development
```

A check of the current project also compares the [settings](profile-reference.md#settings)
that the profile chain declares with the values in `acs.yaml`. It refuses
a setting with no value, with a line that names the setting, the profile
file that declares it and `acs.yaml`. It warns about a value that no
profile declares, and the check passes.

```
setting "review_team" (the team that reviews a pull request) is declared in /src/lib/profile.yaml, and /src/demo/acs.yaml supplies no value for it
```

A check of the current project also examines `prompts/waits/` for a
stale wait record. A stale record is one where the process is gone, or
where a different process holds that pid at this time. `acs check`
removes it, gives a warning about it, and names its file. It does the
same for a stale record in `prompts/sessions/`, the record of a session
that ended, or whose window closed, and did not start again after that.
It adds to the [session index](agents.md#hooks) each record that it
keeps and that names this board. See
[Spawning a session](troubleshooting.md#spawning-a-session) for more
information about wait records.

This cleanup follows the guard of a development build. The `acs check` of a
development build removes no record from a board whose `acs.yaml` does not
carry `fixture: true`, unless `ACS_ALLOW_LIVE_BOARD=1` is set. The warning
then says that the record was left in place, and why. The exit status does
not change. Only `acs check` follows the guard here: another command that
reads one stale wait record still deletes it, in a development build too.

```
$ acs check
project demo, profile personal (/src/acs/examples/personal/profile.yaml): valid, 1 tasks agree with it
```

No `acs` command writes an event that its own fold would refuse; the
only way the log can hold one anyway is a hand edit or a different `acs`
version. `acs check` then fails, naming the event's sequence, its type,
and the `BOARD.log` line it is on. `--event SEQ` prints that one event
whole, straight from the log, even though the fold itself cannot get
past it:

```
$ acs check --event 42
BOARD.log line 42:
#42 2026-09-20 22:02Z human moved **DEMO-7** new → done
{
  "specversion": "1.0",
  ...
}
```

## `acs profile`

```
acs profile show [--merged] [--origin]
acs profile migrate FILE
```

`acs profile show` prints the current project's profile, merged over its
full `extends:` chain; `--origin` marks each entry with the profile file
that last set it. `--merged` is accepted, because it is the documented
form, but changes nothing: the merged document is the only one there is.
`acs profile migrate FILE` rewrites `FILE`'s deprecated `transitions:`
list into the current, named-map form, in place. See
[Profile inheritance](profile-reference.md#profile-inheritance) and
[Transitions](profile-reference.md#transitions).

```
$ acs profile show | head -5
profile: personal
description: Solo work with agents. A human starts each task and reviews it.
agents:
    coordinator: {scope: project, model: opus, watch: true}
    developer: {model: sonnet}
```

## `acs repair`

```
acs repair
```

Removes a partial last line from the log, left behind by a write that
stopped part way through, for example a crash. It also removes the
[saved state](durability.md#the-saved-state), `BOARD.state`.
On a board that is not a fixture, a [development build](running-a-project.md#fixtures-and-a-development-build)
refuses the command.

```
$ acs repair
the log has no partial line
```

## `acs whoami`

```
acs whoami
```

Prints the actor `acs` detects for the caller, and the project's name.
With `ACS_AGENT` empty in a harness session that has a session record
(see [Hooks](agents.md#hooks)), it acts as that record's own agent
instead. It prints the task, from `ACS_TASK` or else from the record, and
says which value comes from the record. With `ACS_AGENT` set and `ACS_TASK`
not set, it prints the task of a record that names the same agent, and says
so.

```
$ acs whoami
human (from session 77982911) on project demo
$ acs whoami
developer on task DEMO-3, project demo (agent and task from the session's record; ACS_AGENT is not set in the environment)
$ acs whoami
developer on task DEMO-3, project demo (task from the session's record)
```

## `acs hook`

```
acs hook EVENT
```

Records one harness hook event — `session-start`, `turn-start`, `stop`,
`session-end`, `waiting`, `permission-request`, `tool-start`, `tool-use`,
`tool-failure` or `stop-failure` — reading the harness's
own JSON from standard input. `turn-start` records `session.turn-started`,
or `session.prompt-queued` when the session's turn is in flight, each with
the [origin of the turn](agents.md#the-origin-of-a-turn). A prompt
after an interrupt records the end of the interrupted turn first (see
[A turn with an error or an interrupt](agents.md#a-turn-with-an-error-or-an-interrupt)).
`stop-failure` records `session.stopped` with the reason `error`. `waiting`
and `permission-request` both record `session.waiting`, and the second
adds the tool and the kind of the wait; neither records anything for a
session that already waits (see
[Sessions waiting for input](agents.md#sessions-waiting-for-input)). The
other three events, `tool-start`, `tool-use` and `tool-failure`, record no
event in the log: they write the session's heartbeat file (see
[Hooks](agents.md#hooks)). A `tool-start` of a shell command that
`forbidden_commands` matches does not write the heartbeat: it prints the
refusal and, in a session's own run, records `session.command-refused` (see
[Refused commands](agents.md#refused-commands)). `acs hook` prints no
stale-prompt notice and no version notice.

Like other commands, `acs hook` starts from the
[saved state](durability.md#the-saved-state): it reads the file and only the
events after it, so its time does not grow with the log. When the file
does not fit the log, it reads the whole log.

Meant to run from a hook dispatcher's drop-in, never by hand: it always
exits 0, so that a hook never stops or slows the session that calls it,
and prints nothing in almost every case. The three exceptions: a watching
session's refused stop, a refused shell command, and a `session-start` for a session that
continues a conversation it already had (a resume, a compaction or a
clear), which prints what changed in its prompt since, and its wait
status if it watches. See [Hooks](agents.md#hooks) and
[After a compaction, a resume or a clear](agents.md#after-a-compaction-a-resume-or-a-clear).

## `acs hooks`

```
acs hooks install [--dir DIR]
acs hooks status [--dir DIR]
acs hooks uninstall [--dir DIR]
```

Installs, inspects, or removes the hook drop-ins of the harness in `DIR`
(the drop-in directory of the harness, by default). With a project root,
it also links executables of the project into the matching `EVENT.d/`
directories next to them. It links each executable in a `hooks/EVENT.d/`
directory of the project, for example `hooks/Stop.d/check.sh`. It does
not link an executable placed directly in `hooks/`, and it does not say
so. When the harness cannot refuse a tool call, `install` says that, so
that [`forbidden_commands`](profile-reference.md#forbidden-commands) has
no effect. `status` reports `outdated` for a drop-in that an earlier
version of acs installed. `install` rewrites an `outdated` drop-in the
same way it writes a missing one.

```
$ acs hooks status
hook directory ~/.claude/local/hooks
project root /tmp/demo
  SessionStart.d/50-acs.sh: installed
  UserPromptSubmit.d/50-acs.sh: installed
  Stop.d/50-acs.sh: installed
  SessionEnd.d/50-acs.sh: installed
  Notification.d/50-acs.sh: installed
  PostToolUse.d/50-acs.sh: installed
  PermissionRequest.d/50-acs.sh: installed
  PreToolUse.d/50-acs.sh: installed
  PostToolUseFailure.d/50-acs.sh: installed
  StopFailure.d/50-acs.sh: installed
```

## `acs version`

```
acs version
```

Prints the version of the running `acs` binary on its first line, so a
script can still capture it alone, then its build kind on a second line
— `dev` or `release` — and nothing else. `make install` sets the version
from `git describe --tags --always --dirty` and the build kind to
`release`; `make build` sets the version the same way and the build kind
to `dev`, and a binary built with no flags (`go build`, `go run`) prints
`dev` for both. See
[Adoption](running-a-project.md#adoption) and
[Fixtures and a development build](running-a-project.md#fixtures-and-a-development-build).

```
$ acs version
a1b2c3d
release
```

## `acs adopt`

```
acs adopt [VERSION]
```

Records that this project adopts `VERSION`, the running binary's own
version by default. Only an actor named in the profile's own
`project.adopt.restrict` list can run it. A human not on the list can run
it too, and the log records that as an override. A different actor gets a
refusal. See [Adoption](running-a-project.md#adoption).

```
$ acs adopt
adopted acs a1b2c3d
```

## Filters

`acs list --where KEY=VALUE` keeps tasks where `KEY` has `VALUE`;
`KEY!=VALUE` keeps the rest; `KEY~TEXT` keeps a task where `KEY`
contains `TEXT`. A comma in `VALUE` is an OR; giving `--where` more than
once is an AND. `--status`, `--owner` and `--type` are shortcuts for
`--where status=`, `--where owner=` and `--where type=`.

| Key | Matches |
|---|---|
| `id`, `title`, `type`, `workflow`, `status`, `category`, `owner` | One value; `=`/`!=` match it in full, `~` matches part of it. |
| `priority` | As text; `priority=1` keeps priority 1, `priority=none` keeps a task with none. |
| `stacked_on` | One value, the ID of the base task; `=`/`!=` match it in full, `~` matches part of it. |
| `blocked_by`, `blocks`, `waits_for`, `after`, `awaited_by` | A list of task IDs; `=`/`~` match if one element matches, `!=` if none does. |
| `has_link` | The kinds of a task's links; `=`/`~` match if one kind matches, `!=` if none does. |
| `open_blockers` | `true` or `false`, with `=`/`!=` only: whether the task has an undone blocker. |

An unknown key is an error that lists the known ones. The filter runs
before the output format, so every format (`table`, `yaml`, `json`,
`csv`, `mermaid`) sees the same, filtered tasks. An empty result still
exits 0: an empty list in `yaml`, `json` and `csv` (its header row
alone), `no tasks match` in `table`, and `flowchart LR` alone in
`mermaid`.

`acs list --label NAME=VALUE` keeps a task whose label `NAME` is exactly
`VALUE`; `acs list --label NAME` (no `=`) keeps a task that carries
`NAME` with any value. `--label` is repeatable; every clause must match
(AND) — unlike `--where`, a `--label` clause takes no comma-separated OR.
`NAME` must match the label name rules (see [Tasks](concepts.md#tasks)).
