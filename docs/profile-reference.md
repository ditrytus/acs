# The profile reference

A profile is a YAML file. It is parsed strictly: an unknown field is an
error, so a typo cannot pass silently. This chapter names every field the
engine reads. `internal/profile/testdata/full.yaml`, in the repository,
uses most of them in one file, including the fields the engine parses
but does not run yet (below).

## Finding a profile

A reference that is a path resolves the same way everywhere it appears —
`acs.yaml`'s own `profile:` field, a profile's own `extends: NAME`, and
the `REF` of `acs init --profile REF` (which writes `REF` as it is
into the new profile's own `extends:` line, and also resolves it: when
`REF` does not resolve, or the profile it names does not validate,
`acs init` refuses and writes nothing):

| Form of the reference | Resolves to |
|---|---|
| Starts with `~/` | That path, under the caller's home directory. |
| Contains a `/`, or ends in `.yaml` | That path, relative to the directory of the file that named it (the project root, for `acs.yaml`'s own `profile:` field). |

A bare name — anything else — resolves differently in the two places
that accept one:

| Reference | Resolves to |
|---|---|
| `acs.yaml`'s own `profile:` field | Always `~/.config/acs/profiles/NAME/profile.yaml`. |
| A profile's own `extends: NAME` | The first of `NAME/profile.yaml` or `NAME.yaml` that exists, tried in this order of directory: the directory of the file that named it (the project root, for the profile `acs init --profile REF` writes); then `~/.config/acs/profiles`; then each directory `ACS_PROFILE_PATH` lists, colon-separated. |

## Top-level fields

| Field | Type | Meaning |
|---|---|---|
| `profile` | string, required | The profile's own name. |
| `description` | string | One line, for a human reading the file. |
| `extends` | string | The name of one parent profile. See [Profile inheritance](#profile-inheritance). |
| `harness` | string | The harness every session in this profile uses, unless an agent type names its own. Default: `claude-code`. |
| `tracker` | [Tracker](#tracker) | A remote issue tracker. Parsed, not used yet: see [Fields the engine parses but does not run](#fields-the-engine-parses-but-does-not-run). |
| `project` | [Project](#project) | Facts about the project as a whole, rather than about any one workflow. |
| `agents` | map of name to [Agent](#agents) | The agent types this profile declares. |
| `resources` | map of name to [Resource](#resources) | The shared resource types this profile declares. |
| `task_types` | map of task type to workflow name | Which [workflow](#workflows) each task type uses. |
| `triggers` | map of name to [Trigger](#triggers) | The outside events a transition can fire `on:`. See [Running a project](running-a-project.md#triggers). |
| `actions` | map of name to [Action](#declared-actions) | The script actions a transition's own `actions:` list can name next to a built-in one. See [Declared actions](#declared-actions). |
| `settings` | map of name to string | The values that a project must supply in its own `acs.yaml`: a setting name, and one line that says what the value is. See [Settings](#settings). |
| `workflows` | map of name to [Workflow](#workflows) | The workflows this profile declares. |
| `limits` | map of name to [Limit](#limits) | The most tasks that can be in a named set of statuses at one time. |
| `items` | map of name to [Item type](#items) | The types of items, the things that are open on a task until an outcome closes them. |
| `legacy` | map of kind to the name of an item type | Which type takes the old events of each kind that the log can hold. See [Legacy](#legacy). |
| `forbidden_commands` | map of name to [Forbidden command](#forbidden-commands) | The shell commands that acs refuses before a session of an agent runs them. |

## Tracker

```yaml
tracker: {kind: jira, project: XX, task_ids: tracker, sync: push}
```

| Field | Meaning |
|---|---|
| `kind` | The tracker's kind, for example `jira`. |
| `project` | The tracker's own project key. |
| `task_ids` | Where a task's tracker ID comes from. |
| `sync` | The sync direction. |

The engine parses this field, but does not sync a tracker yet. See
[Fields the engine parses but does not run](#fields-the-engine-parses-but-does-not-run).

## Project

Facts about the full project, not one workflow.

```yaml
project:
  adopt: {restrict: [deployer, human]}
```

| Field | Type | Default | Meaning |
|---|---|---|---|
| `adopt.restrict` | one agent type or a list | `human` | Who can run `acs adopt`. This field has the same rule as `restrict` on a transition: a human not on the list can run it too, and the log records that as an override. See [Adoption](running-a-project.md#adoption). |

`acs check` validates this list the same as it validates `restrict` on a
transition: each name must be an agent type that this profile declares,
or a known actor (`human`, `coordinator`).

## Agents

```yaml
agents:
  coordinator: {model: opus, watch: true, compact_at: 35}
  developer: {model: sonnet, limit: 2}
  deployer: {model: opus, cwd: root}
```

| Field | Type | Default | Meaning |
|---|---|---|---|
| `model` | string | — | The model name the harness starts the session with. An empty value is always valid; the harness validates a non-empty one when a session actually starts. |
| `prompt` | path | `agents/NAME.md` | The agent type's own prose file, relative to the directory of the profile file that sets this field. See [Agents](agents.md#agent-prose). |
| `prompt_mode` | `replace` | — | With `replace`, this level's own prose drops everything a composed prompt built for the type so far, in place of appending. See [Prompt composition](prompt-composition.md). |
| `harness` | string | The profile's own `harness` | The harness this agent type's sessions use. |
| `limit` | whole number, 1 or more | none | The most tasks that may count against this agent type at once, across every workflow. See [Work-in-progress limits](concepts.md#work-in-progress-limits). |
| `scope` | `task` or `project` | `task` | `task`: the type works one task at a time, for example `developer`. `project`: it serves the whole project, for example `coordinator` or an architect. See [Agent scope](#agent-scope). |
| `cwd` | `task` or `root` | `task` | Where a session starts. See [Where a session works](#where-a-session-works). |
| `watch` | boolean | `false` | The type's session must keep a live `acs wait` armed at all times. See [Watching](agents.md#watching). |
| `compact_at` | whole number, 1 to 100 | none | The percent of its context at which the type's own sessions compact early. See [Early compaction](agents.md#early-compaction). |
| `stale_after` | duration, above zero, for example `20m` | `20m` | How long a task in a status this type owns may have no event, while its session is idle or gone, before `acs wait` reports it stale. A session that left background work or a scheduled prompt is not reported. See [Stale tasks](running-a-project.md#stale-tasks). |
| `questions` | `board` or `window` | `board` | `board`: a session loses the harness's own in-window question tool at launch. `window`: it keeps the tool instead. See [In-window questions](#in-window-questions). |

`coordinator` is mandatory: the built-in root profile declares it, and no
profile, at any level of an `extends:` chain, can remove it. `human` and
`system` are reserved names: a profile cannot declare an agent type under
either one.

### Agent scope

A **task-scope** agent type (`scope: task`, the default) works on one
task at a time, for example `developer`. A **project-scope** type
(`scope: project`) serves the whole project instead, for example
`coordinator` or an architect that plans work across every task.

`acs spawn` starts a session only for the owner of a status that is a
task-scope agent type. It refuses for a different owner — a human, the
system, a project-scope type, or no owner — naming the task, the status,
the owner, and the task-scope agent types the profile declares, for
example: "ACS-50 is in 'new', which the coordinator owns; acs spawn
starts only task agents (developer, deployer)." The `agent.spawn` action
treats a non-task-scope owner the same way: it does nothing, without an
error.

### Where a session works

`cwd: task`, the default, starts a session in the task's own worktree, if
`worktree.create` made one, else the workdir of the task's own resolved
repository (the project's own workdir with no `repo` label, or the
`repos:` entry the label names — see [Multiple
repositories](#multiple-repositories)), else the project root. `cwd: root`
always starts a session in the project root,
whatever the task's own worktree is — the setting for an agent type, such
as a deployer, whose session must reach the project's board and profile,
not one task's own code. `acs spawn ID --cwd DIR` overrides either
setting for that one run; `agent.spawn`, an action, has no such
override, and always follows the target status owner's own `cwd` field.

### In-window questions

`questions: board`, the default, is today's behaviour: `acs spawn`, the
`agent.spawn` action and `acs start` remove the harness's own in-window
question tool at launch, so the only way such a session can ask a human
anything is `acs ask`, which the board shows. `questions: window` keeps
the tool instead, for an agent type a human means to talk to directly in
its own window, such as a design partner or an investigator; `acs ask`
still works for it too, for a question the human is not there to
answer. See [The harness](agents.md#the-harness).

A harness that has no in-window question tool at all has nothing for
`questions: window` to keep; `acs check` warns about it, as a warning,
not an error, naming the agent type and its harness.

## Limits

```yaml
limits:
  in-flight:
    max: 8
    statuses:
      delivery: [in-development, reading-pr, in-review, blocked]
```

| Field | Type | Meaning |
|---|---|---|
| `max` | whole number, 1 or more, required | The most tasks that can be in the set at one time. |
| `statuses` | map of workflow name to list of status names, required | The set. The statuses of all the workflows that it names share one count. |

A move into the set is refused when the set is full. A move inside the
set is not. See [Work-in-progress
limits](concepts.md#work-in-progress-limits).

A status can be in more than one limit. The profile is refused when:

- A limit names a workflow or a status that does not exist.
- A limit names an interrupt status or a final status.
- A limit names no status.
- `max` is not a whole number of 1 or more.

A profile that extends another merges
`limits` by name, as it merges `agents`: see [Profile
inheritance](#profile-inheritance).

## Items

An [item](concepts.md#items) is open on one task until an outcome closes it.
`items:` declares the types of items. The maps of `items:` are merged over the
[parent profile](#profile-inheritance) key by key; `null` removes a type or an
outcome. The built-in root declares the type `assumption`.

```yaml
items:
  remark:
    description: A remark on the task.
    args:
      text: {kind: text, required: true, help: "What you noticed."}
    open: {restrict: any, when: You see something that the human must know.}
    response: none
    show: {card: true}
    outcomes:
      seen: {restrict: human, done: seen}
```

| Field | Type | Meaning |
|---|---|---|
| `description` | string | What an item of the type means for its task. `acs item help` prints it. |
| `args` | map of name to argument | What the opener gives. An argument has `kind` (`text`, or `options` for [the options of a choice](#a-choice)), `required` and `help`. |
| `open` | map | Who opens an item: `restrict` (required), `command` (see [Commands](#commands-of-a-profile)), and `when` and `roles`, which say when to open one. `roles` maps an agent type to a sentence for it, for example `roles: {developer: "Open one for a port."}`. |
| `response` | `none`, `text` or `choice` | How a close answers. Default: `none`. Each card has a box for a note. With `text`, the box asks for the answer, and every button of the card sends it, so no button is an objection. With `choice`, see [A choice](#a-choice). |
| `outcomes` | map of name to outcome, at least one | The ways an item closes, see below. |
| `show` | map | `card: true` draws a card in "Needs you" while the item is open and the human can close it. |
| `holds` | list of holds | The moves of the task that an open item refuses, see [Holds](#holds). Default: none. |

An outcome has `restrict` (required), `note: required` when the close needs a
note, `when` and `roles` as for `open`, `command` (see
[Commands](#commands-of-a-profile)), and `done`, the word for an item that this
outcome closed (default: the name of the outcome, and `withdrawn` for
`withdraw`). `route` names who gets a pointer when the outcome closes an item;
see [Route](#route).

`restrict` is one name or a list. A name is an agent type, `human`, `any`,
`opener` (the agent type that opened the item, from a session on its task or
for the project; only for an outcome), `owner` (the owner of the task's
status) or `project` (an agent type of the scope `project`, from a session of
the project).

A card offers the outcomes that the human can choose on the task. An outcome is
"for the opener" when its `restrict` names `opener`, such as a withdrawal. The
card leaves these out, although the human can also choose them with
`acs item close`. When each outcome that the human can choose is for the
opener, the card offers them all.

With `response: none`, one outcome of the card can be an objection: it is the
only one that needs a note, and the card has others that need none. The card
names its button "Object with this text".

An item keeps the type and the arguments that it was opened with. The outcomes
of its type, and how it is drawn, are read from the profile each time, so a
changed type applies to the
open items at once.

### A choice

With `response: choice`, the card has one button for each option, and no main
button: no key press chooses for the human. Each button takes the text of the
box as its note, which is optional unless the outcome has `note: required`.

The options are the outcomes that the card offers. A button shows the name of
the outcome with spaces for its hyphens: `not-at-all` reads "not at all".

A type can let the opener give the options, with one argument of the kind
`options`: the options, with a comma between them.

```yaml
items:
  pick:
    description: A choice that the opener offers.
    args:
      text: {kind: text, required: true, help: "What to choose."}
      colors: {kind: options, required: true, help: "The colors, with a comma between them."}
    open: {restrict: any}
    response: choice
    show: {card: true}
    outcomes:
      picked: {restrict: human}
      withdraw: {restrict: [opener, human], note: required}
```

`acs item open ID pick --arg colors=red,blue "Which color?"` opens one, and
`acs item close ID ITEM red` closes it. The card has the buttons "red" and
"blue". The close records the outcome `picked` with the option `red`, and the
item reads `red` everywhere that it would name the outcome. So the type needs
exactly one outcome that the human can choose and that is not for the opener:
it gives the option its `restrict`, `note` and `route`, and it has no
`command`. A type has at most one argument of the kind `options`, it is
required, and `response` is `choice`. An option is one line with no control character, is not empty, is not given
twice, is not the name of an outcome of the type, and is not a word that an item
reads as its state: `open`, or the word of an outcome.

### Holds

```yaml
items:
  stop:
    description: The task stays where it is.
    open: {restrict: any, hold: opener}
    holds: [{leave: current}]
    outcomes:
      seen: {restrict: human}
```

Each entry of `holds` has one key:

- `leave: SET`: while the task is in a status of the set, no move takes it out
  of that status.
- `enter: SET`: no move takes the task from outside the set into it.

`SET` is `current` (the status of the task at the time the item was opened), a
list of status names, or `{category: NAME}`.

With `hold: opener` under `open`, the opener chooses whether an item holds, with
`acs item open ... --hold`; an item opened without the flag holds nothing.
Without `open.hold`, each item of the type holds.

A held move is refused with the list of the items that hold it, for each actor
and also for a [trigger](running-a-project.md#triggers). The human's `--force`
passes. A transition with [`ignores_holds: true`](#transitions) passes too; set
it on the moves that drop, park or block a task. `acs ask`, `acs answer` and the
return from an [interrupt](concepts.md#interrupts) are not transitions, and no
item holds them.

A move into a status of the category `done` closes, with the outcome
`withdraw`, each open item that holds the task: its type has `holds`, and with
`open: {hold: opener}` it was opened with the hold. A type need not declare that
outcome: its item then shows as withdrawn.

Each other open item stays open on the finished task, and its outcomes work as
before. A final status can have no owner, and then
nobody can choose an outcome for `owner`. Give a type that can outlive its task
an outcome that the human can choose.

An item whose type the profile no longer has also stays open. It has no card,
and only a human can close it, with `acs item close`.

`when` and `roles` are prose for the agent. The
[composed prompt](prompt-composition.md#3-the-items) of a role holds the `when`
of each item that the role can open and of each outcome that it can choose,
with the sentence under `roles` for that role. `acs item help` prints them for
every role. Because each turn pays for this text, a `when` and a sentence under
`roles` have at most 40 words. `acs check` refuses a longer one and names the
type. No other command and no hook does: the profile still loads. A change of this text makes the prompt of a running session
[stale](prompt-composition.md#stale-prompts).

A type cannot have a name that the dashboard page uses for a kind of its own:
`answer`, `blocked`, `move`, `note`, `nothing`, `permission`, `proposal`,
`question`, `review` or `status`. `opener` is not a name for `open.restrict`.

### Commands of a profile

`command` on `open` or on an outcome gives `acs` a command of that name. The
root profile's type `assumption` names `assume`, `ack`,
`reject` and `withdraw` in this way. A project renames one with a new `command:` on `open`, for `assume`,
or on the outcome, for the others. `command: null` removes one:

```yaml
items:
  assumption:
    outcomes:
      acknowledge: {command: ok}
```

`acs --help` lists these commands under "Commands of the profile", and
[Commands of the profile](command-reference.md#commands-of-the-profile) says what
each takes.
More than one type can name the same command on an outcome, such as
`withdraw`. `acs withdraw ID ITEM NOTE` then closes the item `ITEM`, of
whichever of these types it is, with the outcome that its type gives the
command. A command that opens an item is the command of one type only.

The types that share a command take one form of it: all need a note, or all
have `response: text`, or none does either. A command works on items of the
types that name it. A profile that removes the type
(`items: {assumption: null}`) removes its commands.

`acs check`, and every command that loads the profile, refuses a `command` that
is the name of a command of acs, and a name that the profile gives twice:
twice on one type, or once for an open and once more for any other command. So a
later version of acs with a new command can refuse a profile that loaded before.
`flag`, on `open` or on an outcome, is kept for a flag of `acs create` and
`acs edit`. acs does not do it yet: a profile that names one is refused as not
implemented, and a name
that acs already has as a flag is refused with that reason.

### Route

`route:` is a list of entries. The engine gives each entry one pointer when
the outcome closes an item. The built-in root routes `reject` of an
assumption to its opener:

```yaml
reject:
  restrict: human
  note: required
  route: [{to: opener, else: architect, say: "The human rejected this default. Read the note."}]
```

| Key | Meaning |
|---|---|
| `to` | Required. An agent type, `opener` (the agent type that opened the item) or `owner` (the owner of the task's status). One `to` cannot be there twice. |
| `else` | The same names as `to`. It gets the pointer when the engine cannot reach `to`: an agent type of the scope `task` that has no session on the task and does not own its status, or whose session is dead on a final task. With no `else`, or when the engine cannot reach `else` either, the coordinator gets it. An agent type of the scope `project` is always reached: with no live session, the delivery fails. |
| `say` | A sentence that the pointer carries. It is one line: `acs check` refuses a line break, a tab, and a backslash followed by `n`, `r` or `t`, because the terminal reads each of them as a key. The same holds for `done`. |

The pointer names the task, the item, the outcome and the `say` sentence, for
example `DEMO-1: assumption #12 rejected: The human rejected this default.
Read the note. Read acs show DEMO-1`. The note of the close stays on the board.

| The recipient | What the engine does |
|---|---|
| An agent type with a live session on the task | Types the pointer into the session. |
| An agent type whose session on the task is dead | Resumes the session with the pointer. A final task gets no resume: `else` is used. |
| The owner of the task's status, with no session | Starts the session, with the pointer in its first message. |
| Another agent type with no session on the task | Uses `else`, and then the coordinator. |
| An agent type of the scope `project` | Types the pointer into its live session of the project. With none, the delivery fails. |

The command that closes the item delivers the pointer. The withdrawal that a move to a `done`
status makes for each open item that holds the task gives no pointer. The log holds each
attempt as `item.delivered`. A failed attempt stays in `acs show` as
`not delivered`, and each pass of `acs poll`, `acs relay` or `acs wait --poll`
tries it again until it succeeds or the task is final. The first failed attempt
wakes the coordinator. With `ACS_BACKEND=none` there is no session, and a close
owes no pointer.

`acs check` refuses a `to` or an `else` that is not an agent type, `opener` or
`owner`. One exception: a profile with no architect keeps the root's route.
There the coordinator gets the pointer when the engine cannot reach the
opener.

## Legacy

An earlier version of acs wrote the assumptions to the log as `task.assumed`,
`task.assumption-acked`, `-rejected` and `-withdrawn`. acs does not convert
the log: it reads these events as item events. `legacy:` says which type takes
them:

```yaml
legacy:
  assumption: assumption
```

The kind `assumption` is the only kind. A project whose log holds old
assumption events and whose profile has no `legacy: {assumption: ...}` is
refused by every command that reads the state, `acs check` included. The type
that the map names must have the outcomes `acknowledge`, `reject` and
`withdraw`.

## Forbidden commands

```yaml
forbidden_commands:
  force-push:
    pattern: '^git push( .*)? (-f|--force)( |$)'
    message: "Do not force a push. Ask the human."
  pkill: null   # removes the entry of the root profile
```

Before a session of an agent runs a shell command, the `tool-start` hook
matches the command against each entry. On a match the command does not run,
and the agent reads `message`. A refusal in a session's own run is recorded
as a `session.command-refused` event (see
[Refused commands](agents.md#refused-commands)).

| Field | Type | Meaning |
|---|---|---|
| `pattern` | string, required | A regular expression, in the [Go syntax](https://pkg.go.dev/regexp/syntax). `acs check` refuses one that does not compile. |
| `message` | string, required | What the agent reads: why the command is refused, and what to do. |

The merge rule of [Profile inheritance](#profile-inheritance) applies: a
later layer adds an entry, changes one field of an entry, or removes an
entry with `NAME: null`.

The root profile has four entries:

| Name | Refuses |
|---|---|
| `pkill` | `pkill` |
| `killall` | `killall` |
| `kill-searched` | `kill` that `xargs` runs, or whose target comes from `pgrep`, `ps` or `lsof` in the same command |
| `kill-everything` | `kill` with the target `-1`, `0` or a negative number written in the command |

A pattern does not match the raw text of the shell. acs reads the text as a
shell does, and matches each command on its own, as one line:

- The line holds the words of the command, joined by one space, with the
  quotes removed and the command word without its directory. So `^pkill( |$)`
  matches `/usr/bin/pkill -f x`, and does not match `grep pkill notes.md`.
- A quoted argument, a comment and the body of a heredoc are not commands.
  A substitution inside one is, and so is the string of `sh -c`, `eval` or
  `trap`.
- A shell that reads its script from its standard input runs what the command
  line gives it there: a heredoc, a here-string, or the output of `echo`,
  `printf` or a heredoc through a pipe.
- A command that `sudo`, `doas`, `env`, `exec`, `time`, `nohup`, `nice`,
  `timeout`, `stdbuf`, `setsid`, `command`, `builtin` or `xargs` runs has a
  line of its own. Each command that `xargs` runs, also one inside its
  `sh -c` string, has a second line with `xargs ` before it.
- A substitution stays in its word, as `$(…)`. A variable that the same text
  set from a substitution is replaced by it, so `p=$(pgrep x); kill $p` has
  the line `kill $(pgrep x)`.
- A text that is not valid in bash or zsh is split at `;`, `&`, `|`,
  parentheses, backticks and line ends, also inside quotes.

The limit: acs reads the text of the command. It does not see a command inside
a script file that the shell runs, or in a script that comes from a variable,
a substitution or another program.

## Resources

```yaml
resources:
  test-env: {policy: exclusive, prompt: resources/test-env.md}
```

| Field | Meaning |
|---|---|
| `policy` | The sharing rule. `exclusive` is the only known value: one holder at a time. |
| `prompt` | Prose that tells a session how to use the resource. |

A status can name resources it needs with `holds:` (below). Holding a
resource — a lease with a queue, a heartbeat and a sweep — is not built
yet: see [Fields the engine parses but does not run](#fields-the-engine-parses-but-does-not-run).

## Task types

```yaml
task_types: {feature: delivery, bug: delivery, chore: delivery}
```

A flat map from a task type name to the name of the [workflow](#workflows)
it uses. `acs create --type T` must name a key of this map; a profile
with exactly one task type lets `acs create` leave `--type` out.

## Triggers

```yaml
triggers:
  pr-merged:        {probe: triggers/github-pr-merged.sh}
  review-submitted: {probe: triggers/github-review-submitted.sh}
```

| Field | Meaning |
|---|---|
| `probe` | The path of a script, relative to the directory of the profile file that sets this trigger, that exits 0 when the event happened. |

A trigger's name is a label only: the engine gives it no meaning of its
own beyond running its probe. A transition names a trigger with `on:`
(below). See [Running a project](running-a-project.md#triggers) for how
`acs poll` uses a trigger, with a worked GitHub example.

## Declared actions

```yaml
actions:
  tracker-push: {run: actions/tracker-push.sh}
```

| Field | Meaning |
|---|---|
| `run` | The path of a script, relative to the directory of the profile file that sets this action, resolved the same way a trigger's `probe` is. |

A declared action's name cannot be one of the built-in names in
[Actions](#actions) below; a profile that tries is a validation error
naming both. A transition names a declared action in its own `actions:`
list (below) next to a built-in one, anywhere before `agent.spawn`. See
[Running a project](running-a-project.md#actions) for a worked example, a
tracker push.

## Workflows

```yaml
workflows:
  delivery:
    initial: new
    statuses: { ... }
    transitions: { ... }
```

| Field | Meaning |
|---|---|
| `initial` | The status a new task of a type using this workflow starts in. Default: the first status the file declares. It must not be an interrupt or a final status. |
| `statuses` | Map of status name to [Status](#statuses). |
| `transitions` | Map of transition name to [Transition](#transitions). See also the deprecated list form, below. |
| `was` | List of former names of the workflow. A task that the log recorded under a former name is read as this workflow. A former name must not be the name of a live workflow, and two workflows must not claim the same one. A child profile that sets `was` replaces the inherited list, as for any list. To rename a workflow: write the new name as its key, point `task_types` at it, and list the old name here; a second rename keeps every former name. Keep `was` while any task, a done task included, still has the old name in the log. |

### Statuses

```yaml
statuses:
  new:         {category: todo,   owner: coordinator}
  in-progress: {category: active, owner: developer, instance: reuse}
  review:      {category: active, owner: human, needs: "Review the PR.", excerpt: note}
  in-testing:  {category: active, owner: tester, instance: new, holds: [test-env]}
  done:        {category: done,   final: true}
  awaiting-decision: {category: frozen, interrupt: decision}
```

| Field | Type | Meaning |
|---|---|---|
| `category` | `todo`, `active`, `frozen` or `done`, required | See [Statuses and categories](concepts.md#statuses-and-categories). |
| `owner` | actor name | Who acts while a task is here: a human, `coordinator`, `system`, or an agent type. Required unless the status is `final` or an interrupt. |
| `instance` | `reuse` or `new` | Whether `acs spawn` and `agent.spawn` reuse the owner's existing session for this task (`reuse`), or close it and start a fresh one (`new`). A dead session is not resumed for `new`. A return from an interrupt keeps the live session. Default: engine and backend decide (see [Agents](agents.md)). |
| `holds` | list of resource names | The resources this status needs. Not enforced yet: see [Fields the engine parses but does not run](#fields-the-engine-parses-but-does-not-run). |
| `interrupt` | `decision`, `resource` or `task` | Marks this status as the workflow's interrupt of that kind. Its category must be `frozen`. A workflow has at most one status of each kind. See [Interrupts](concepts.md#interrupts). |
| `final` | boolean | True if and only if the category is `done`. |
| `activity` | path | The status's own activity prose, relative to the directory of the profile file that sets this status. Default: `activities/NAME/SKILL.md`. See [Agents](agents.md#activity-prose). |
| `needs` | string | One line the board's "Needs you" section shows for a human-owned status. |
| `excerpt` | `body` or `note` | Which text the board shows beside `needs`: the task's current body (cut to eight lines), or its last note. Default: the last note. |
| `shortcuts` | list of transition names | The moves that a row of the dashboard offers as shortcuts for a task in this status, in this order. See [Shortcuts](#shortcuts). |

### Shortcuts

```yaml
human-review: {category: active, owner: human, shortcuts: [accept, human-sends-back]}
```

- Each name is a transition from the status. A name of no transition from the status is a profile error, which names the workflow, the status and the name.
- A row offers the listed moves that the human can make by hand, in the order of the list, and no other move. A listed transition that does not name `human` in `restrict`, or that has `on:`, is not offered.
- `shortcuts: []` offers no move.
- A status with no `shortcuts` key offers the first two moves of the human, in the profile's order.
- The menu of a row lists every move: the shortcuts first, in their order.
- A row too narrow for a list shows the first moves of the list that fit. The menu has the others. A row of a status with no `shortcuts` key shows its two moves whatever the width, except when the list is 430 pixels wide or less, where every row shows only `⋯`.
- The list changes only the row. The detail of a task, its card under What waits for you and the key `m` use the profile's order.
- A child profile that sets `shortcuts` replaces the inherited list, as for any list; `shortcuts: null` removes it. `acs profile show --merged --origin` names the file that a list comes from.

### Transitions

```yaml
transitions:
  start: {from: new, to: in-progress, restrict: [coordinator, human], validate: [blockers: done]}
```

| Field | Type | Meaning |
|---|---|---|
| `from`, `to` | status names, required | The move this transition permits. The two can be the same status. A move that keeps the task in its status still opens a new stay: the time `since` starts again, and an earlier approval no longer counts. |
| `restrict` | one actor name, or a list | Who may do this transition through `acs move`. See [Transitions](concepts.md#transitions). |
| `validate` | list of [Validator](#validators) | Conditions that must all pass first. |
| `actions` | list of action names | Effects that run after validation, before the move is written. See [Actions](#actions). |
| `on` | trigger name | Fires this transition through `acs poll` instead of `acs move`. See [Triggers](running-a-project.md#triggers). |
| `order` | whole number | Among the transitions with `on:` from one status whose probes are correct at the same poll, the lowest `order:` wins, then the name. Default: 100. Has no effect on a transition with no `on:`. |
| `ignores_holds` | `true` or `false` | The move passes although an open item [holds](#holds) it. |
| `carries` | string | A free label a project's own prose can read; the engine gives it no meaning. |

A transition's own name is lower case, digits and hyphens. Two
transitions cannot share the same `from`, `to` and `on` (empty counting
as one value); a `from`/`to` pair can have more than one transition
between them as long as their `on:` differs, for example a
human-restricted `accept` next to an `accept-on-merge` that fires
`on: pr-merged`. A transition needs `restrict`, `on`, or both: one with
neither is a profile error.

`transitions:` also accepts a list, with no names — the form the schema
used before transitions had names, read for one release for backward
compatibility. Each list entry gets a generated name,
`<from>-to-<to>` (`<from>-to-<to>-on-<on>` if it has an `on:`), and its
position in the list as its `order:`. `acs check` warns about a workflow
that still uses this form; `acs profile migrate FILE` rewrites the file
in place, to the current map form, keeping a comment above the
`transitions:` line but not one attached to a single list entry.

### Validators

```yaml
validate: [approval: human, blockers: done, after: done, check: make check, repo-check: true]
```

Each entry sets exactly one field:

| Field | Value | Meaning |
|---|---|---|
| `approval` | `human` (the only known value) | Passes when the log has an approval from that actor, recorded after the task entered its current status. See [Approvals and staleness](concepts.md#approvals-and-staleness). |
| `blockers` | `done` (the only known value) | Passes when every task this task is blocked by has reached a `done` status. |
| `stacked_on` | `branched` or `done` | `branched` passes when the task has no base task, its base has a branch (`branch.create` ran on it), or its base is in a `done` status. `done` is an alias of `after: done`; write `after: done`. See [Tasks](concepts.md#tasks). |
| `after` | `done` (the only known value) | Passes when every task in the task's after list, and its base task if it has one, is in a `done` status, as `blockers: done` judges; a dropped task counts. The tasks may be in any workflow and any repository. See [Tasks](concepts.md#tasks). |
| `check` | a shell command | Passes when the command exits 0. See [Transitions](concepts.md#transitions) for its environment and time limit. The command can report the time that it waits for its turn in the file that `ACS_CHECK_WAIT_FILE` names. |
| `repo-check` | `true` (the only known value) | Runs the check that the task's repository declares, as a `check` does. If its first word names a file, that file is looked up beside `acs.yaml`, not beside the profile. The command is the first of: `check` in the task's entry under `repos:` in `acs.yaml`; the top-level `check` of `acs.yaml`, for a task on the project's own repository; `make check`. |

If a `check` command's first word names a file that exists, resolved the
way [Finding a profile](#finding-a-profile) resolves a probe path, `acs`
runs that file directly, in place of the word; otherwise the whole
string runs as a shell command, for example `check: make check`. `acs`
picks the directory the command runs in, in this order: the task's own
workdir, if `worktree.create` gave it one; the caller's own directory, if
it is a git worktree of the same repository; the workdir of the task's
own resolved repository ([Multiple repositories](#multiple-repositories)),
or the project root if that repository names none. `acs show` cannot
know a check's result before the move runs it, so it shows only that the
command runs at the time of the move. For `repo-check` it shows the
resolved command. [`acs check`](command-reference.md#acs-check) reports a
script that a profile or `acs.yaml` names and that is not there.

## Actions

Five built-in actions are built. A transition runs its own `actions:`
list, in order, after every validator passes:

| Action | Effect |
|---|---|
| `branch.create` | Fetches `origin`, then prunes the remote-tracking branches that `origin` deleted, except the branch of a task that is not in a final status: that ref, with its reflog, is the evidence of the third test of `worktree.remove`, and stays until `worktree.remove` has run on the task. The `action.ran` note names each ref it kept, for example `kept origin/acs-7-x (ACS-7 is in in-review)`. It then makes the branch `<prefix in lower case>-<number>-<slug>` (the slug: the task's title, lower case, `a-z0-9-` only, cut to 30 characters at a word boundary) in the workdir of the task's own resolved repository ([Multiple repositories](#multiple-repositories)). The start is `origin/<default branch>`. A stacked task starts from the branch of the nearest base up the stack that exists on `origin` or locally, else from the default branch. The `action.ran` note names the start and each base that it skipped, for example `from main: the branch of ACS-205 is gone`. Reuses a matching branch if one already exists. |
| `worktree.create` | Adds a git worktree for the task's branch at `<worktrees>/<TASK-ID>`, in the task's own resolved repository (`worktrees` there; default the repository's own workdir with `-worktrees` appended, next to it). Needs a branch from `branch.create`, earlier in the list, or from elsewhere. The other source is a `branch` link (`acs link ID branch <name>`) that names an existing branch of `origin`: when the task has no branch of its own, the action fetches it and checks it out on a local branch of the same name that tracks `origin/<name>`, and records `workdir` and `branch`. A task that has both uses its own branch, and the `action.ran` says so. A link whose branch is not on `origin` refuses the move with git's message. |
| `worktree.remove` | Removes the task's worktree and deletes its branch with `-D`. Refuses, and removes nothing, if the worktree has uncommitted or untracked files, or if the local branch has commits that are not on `origin`. It passes at the first of three tests: the commits of the branch that are not on `origin/<branch>` (else `origin`'s default branch) number 0, so a branch that was never pushed, or one that `origin` merged and deleted, is removed, and its `action.ran` says "branch X removed (on origin/main; origin/X is gone)"; the tip is an ancestor of `origin`'s default branch ("tip on origin/main"); or the tip is, or is an ancestor of, a value that the reflog of `origin/<branch>` holds, which is a branch the remote has since rewritten or merged ("tip HASH was on origin/X at @{N}"); `branch.create` keeps that ref while the task is not final. It never prunes, because that deletes the reflog. Passes with no error if the task has no worktree. It finds the worktree by its own recorded path, not by the task's current `repo` label, so a label change since `worktree.create` never stops it. |
| `agents.close` | Closes every session this task has spawned, except the one running the current move. Each session gets a `session.closed` event with `closed`, `gone`, or `cannot-close` — none of the three is an error. The backend closes a session by its reference and its own place together: the title of the task's workspace and the name of the session's tab. It closes the tab, or the whole workspace when that is the last tab, only when the listing still shows the place there (cmux). A different place, or none at all, sends it back to its own list of workspaces and tabs to look the place up again, for a session that survived a backend restart, or a plain reused reference number, with no `acs spawn` in between to notice. Found under a new reference, that is the one it closes. Found nowhere, the result is `gone`. |
| `agent.spawn` | Starts, or finds, the session that owns the status the transition moves the task *into*. Does nothing for an owner that is not a task-scope agent type. A session it finds is sent a wake — a fixed pointer naming the task and its new status — on a backend that can deliver one (cmux); a backend that cannot, or a delivery that fails, is recorded on the event but does not fail the move. Must be the last action in the list — profile validation refuses a list where it is not. |

`pr.create` and `pr.merge` are also known action names, but not built
yet: see [Fields the engine parses but does not run](#fields-the-engine-parses-but-does-not-run).

A transition's own `actions:` list can also name an action the profile
itself declares under `actions:` — see [Declared actions](#declared-actions)
— anywhere before `agent.spawn`. Its script runs the same way a check
validator's command does: `sh PATH`, in the same directory, with the
same environment (`ACS_TASK`, `ACS_BOARD`, `ACS_STATUS`,
`ACS_STATUS_SINCE`, one `ACS_LINK_<KIND>` per link and one
`ACS_LABEL_<NAME>` per label, one `ACS_SETTING_<NAME>` per setting, and the four stack variables
`ACS_STACKED_ON`, `ACS_STACKED_ON_BRANCH` (the current branch of the base task,
which a restack changes), `ACS_STACKED_ON_STATUS`
and `ACS_STACKED_BY`, and the two after variables `ACS_AFTER` and
`ACS_AFTER_REMAINING`) plus `ACS_TO`, the transition's target
status, and the same 10-minute time limit. It gets the same `ACS_ACTOR` and `ACS_AGENT`
as a check, and an interrupted `acs` stops it as it stops a check (see
[Transitions](concepts.md#transitions)). Exit 0 succeeds; any other
exit code refuses the move, the same as a failed built-in action.

Each action is idempotent — a declared one by its own script's own duty,
the five built ones by the engine: if what an action would produce is
already there and correct, it succeeds without redoing the work, so a
move an action refused before is safe to try again. `acs move` records
an `action.ran` event for each action it runs, with its name, how long
it took, and its error text if it failed — for a declared action's
script, the exit code and the tail of its output. A failed action
refuses the move; the task's status does not change. A move that a trigger
fires records a failed action only when its action or its output differs from
the last failure of that move since the task entered its status; the poll
still runs the action at each pass where the trigger fires.

## Who made the move

A check, a `repo-check`, a probe and a declared action get `ACS_ACTOR`: the actor that the move's event records,
which is an agent type, `human` or `system`. A probe gets `system`.
`ACS_AGENT` is different: it is the agent of the process that runs the move.
On a trigger's move, `ACS_ACTOR` is `system`, and `ACS_AGENT` is the agent of the poller, for example `coordinator`.
On a human's move, `ACS_ACTOR` is `human`, and `ACS_AGENT` is only what the process itself carries.

## Fields the engine parses but does not run

`tracker:`, a status's `holds:` (leases on a shared resource), and the
actions `pr.create` and `pr.merge` are all part of the schema: a profile
using them is valid. A transition that would actually need one of them
at run time stops instead, with the message "not implemented yet" — the
same message an unbuilt validator would give. A human can use `--force`
to move past it anyway: the move then does not run an action that is not
built, and runs the other actions of the transition.

## Settings

A library profile can need a value that is different in each project, such
as the name of the team that reviews a pull request. It declares the value
under `settings:`: a name, and one line that says what the value is. A name
is lower-case letters, digits and underscores, and starts with a letter;
`acs check` refuses a profile with a name of another shape. A child profile
adds to the map by the usual merge rule, and
`acs profile show --merged --origin` names the file that declared each one.

```yaml
# examples/settings/profile.yaml
settings:
  review_team: the team that reviews a pull request
```

The project supplies each value under `settings:` in its own `acs.yaml`
(see [The project file](#the-project-file-acsyaml)): a string, a number or a
boolean. A string that starts with `~/` is expanded to the home directory
of the user that runs `acs`, as `workdir` is; no other expansion happens.

```yaml
# examples/settings/acs.yaml
settings:
  review_team: platform
```

A setting reaches the project in two ways:

- A check, a declared action and a trigger's probe get one
  `ACS_SETTING_<NAME>` variable for each value that the project supplies,
  with NAME in upper case: `ACS_SETTING_REVIEW_TEAM`. A project with no
  settings adds nothing. Before it adds them, `acs` removes any
  `ACS_SETTING_<NAME>` variable that its own process already has.
- A note or an agent file names the value as `{{setting.NAME}}`, and the
  composed prompt carries it. Each prose file is a template, which can also
  hold a condition on the facts of the session's task. See
  [Templates](prompt-composition.md#templates).

`acs check` refuses a project when the profile chain declares a setting and
`acs.yaml` supplies no value for it. The refusal names the setting, the
profile file that declares it and `acs.yaml`. A value with no declaration is
a warning, and the check passes. A profile with no `settings:` and a project
with no `settings:` see no change. A setting has no default value: a
library that wants one writes it into the prose. A value in `acs.yaml` that
is not a scalar, or a name of another shape, is a configuration error that
names the key.

## Profile inheritance

A profile can extend one other profile, with `extends: NAME`, resolved
the way [Finding a profile](#finding-a-profile) describes, above. Every
profile gets the engine's built-in root profile as its ultimate parent,
even one with no `extends:` of its own. The root declares the
`coordinator` agent type, and the prose every role's prompt starts
from. See [Prompt composition](prompt-composition.md).

The merge follows one rule, applied to the whole document, with no
knowledge of what a status or a transition is: a map merges key by key; a
scalar or a list is replaced whole; a `null` value removes the entry. The
merged result is validated as a whole, so a removal that leaves a
transition pointing at a status the child just removed is a validation
error.

A path inside a profile — a trigger's probe, an agent's prompt, a
status's activity, a check's script — resolves against the directory of
the profile file that last set the field that names it. This is why a
parent's own probe stays found in the parent's own directory, even
after a child changes a different field of the same transition.

```yaml
# examples/child.yaml
extends: personal
profile: personal-with-triage
description: The personal profile, with one extra status a project of its own needed.

workflows:
  delivery:
    statuses:
      triaged: {category: todo, owner: human}
```

`acs profile show [--merged] [--origin]` prints the merged document that
results. `--origin` marks each top-level entry, the `was` list of a workflow, each
status, the `shortcuts` of a status and each transition
with a comment naming the profile file, among the chain, that last set
it — the way to trace a surprise in a merge back to its source.
`acs check DIR...` validates several project directories at once, the
check to run across every project before a change to a shared library
profile lands.

## The project file, `acs.yaml`

Every project root has one `acs.yaml`, made by `acs init` and tracked in
git. It is not a profile: it names the project, and the one profile the
project uses.

```yaml
name: acs
prefix: ACS
profile: examples/personal/profile.yaml
workdir: ~/src/acs
worktrees: ~/src/acs-worktrees
checkpoint: push
remote: origin
backends:
  cmux:
    group: ACS
```

| Field | Required | Meaning |
|---|---|---|
| `name` | yes | The project's name: lower case, digits, hyphens and underscores, with a dot only between two other characters, because it is part of a git ref. |
| `prefix` | yes | The prefix of every task ID, for example `ACS`: upper-case letters and digits, starting with a letter. |
| `profile` | yes | The profile this project uses, resolved the way [Finding a profile](#finding-a-profile) describes. |
| `workdir` | no | The directory of the project's own code, if different from the project root. A leading `~` expands to the caller's home directory. |
| `worktrees` | no | The directory `worktree.create` makes task worktrees under. Default: `workdir` with `-worktrees` appended, next to it. |
| `checkpoint` | no | `push` (default), `local`, or `off`. See [Durability](durability.md#checkpoints). |
| `remote` | no | The git remote checkpoints push to. Default: `origin`. |
| `fixture` | no | `true` marks the project as a fixture, one a development build of `acs` may write to. Default: `false`. See [Fixtures and a development build](running-a-project.md#fixtures-and-a-development-build). |
| `emoji` | no | One emoji for the project. It is before the project's name in the title of the project's cmux workspace, and `GET /api/project` of the dashboard gives it. The dashboard page shows it before the project's name in the top bar, and uses it as the icon of the tab and of the installed app. `acs check` refuses a value that is not exactly one emoji. |
| `repos` | no | A map of repository name to its own `workdir` and `worktrees`, for a project whose work spans more than one repository. See [Multiple repositories](#multiple-repositories) below. |
| `otel` | no | The trace exporter, `acs otel`. Its keys are `endpoint`, the base URL of an OTLP/HTTP receiver, used when `OTEL_EXPORTER_OTLP_ENDPOINT` and `OTEL_EXPORTER_OTLP_TRACES_ENDPOINT` are not set, and `logs`, which when `true` also sends every event of a task as an OTLP log record, as `acs otel --logs` does (default `false`). It holds no header. See [Sending traces to a backend](running-a-project.md#sending-traces-to-a-backend). |
| `relay` | no | The relay, `acs relay`. Its key is `interval`, the time from the end of a pass to the start of the next, a duration of 30 seconds or more. Default: `90s`. |
| `check` | no | The command that the `repo-check` validator runs for a task on the project's own repository. A string. Default: `make check`. |
| `settings` | no | The values that the profile chain declares under its own `settings:` key, by name. Each value is a string, a number or a boolean. See [Settings](#settings). |
| `backends` | no | Each backend's own options, by backend name — see [Workspace groups](agents.md#workspace-groups) for the one option a backend defines today, `group`. |

### Multiple repositories

A project's work can span more than one repository: a monorepo, an
infrastructure repository, a library, a documentation repository. Each
one gets an entry under `repos:`, by name:

```yaml
repos:
  web:
    workdir: ~/src/web
  infra:
    workdir: ~/src/infra
    worktrees: ~/src/infra-worktrees
```

Each entry's `workdir` is required. `worktrees` defaults to `workdir`
with `-worktrees` appended, next to it, the same default the project's
own `workdir`/`worktrees` have. A leading `~` expands the same way it
does above. `acs init` does not write `repos:`; add it to `acs.yaml` by
hand.

A task selects an entry with its own `repo` label: `acs create --label
repo=infra` at creation, or `acs edit ID --label repo=infra` later. `acs`
resolves the task's own repository once per command:

- the `repo` label's own entry, when the label names one;
- the project's own `workdir`/`worktrees` above, when the task carries no
  `repo` label at all, or the project declares no `repos:`;
- a refusal, naming the label's own value and the entries `acs.yaml`
  does know, when the label names none of them.

An entry may also set `check:`, the command that the `repo-check` validator
runs for a task on that repository; without it, `make check` runs. A path in that command resolves against the folder of `acs.yaml`.

`branch.create`, `worktree.create`, `worktree.remove`, the directory a
`check:` validator runs in, and `cwd: task` all resolve a task's
repository this way — see [Where a session
works](#where-a-session-works) and [Validators](#validators) below.
`acs show` prints the resolved repository in its header once a project
declares `repos:`.

`worktree.remove` removes the worktree it made, by path, even if a
task's `repo` label changed since: it never re-resolves the repository
by label at that point.

A `workdir` may be a git directory with no working tree next to it: a bare
repository, a mirror clone, or a yadm repository (`core.worktree` set).
`worktree.create` and `worktree.remove` make and remove worktrees against
it the same way.

## The user config file

`~/.config/acs/config.yaml` holds a human's own display defaults for
`acs show`. It is a personal file, not part of any project, and `acs`
reads it only when `acs show`'s own output goes to a terminal — so it
never changes what an agent, or a script, reads.

```yaml
show:
  sections: [header, transitions, body]
  color: always
```

| Field | Meaning |
|---|---|
| `show.sections` | The default section list for `acs show`'s text output. See [`acs show`](command-reference.md#acs-show). |
| `show.color` | The default color mode: `auto`, `always` or `never`. |

A `--sections` or `--color` flag on the command line always overrides
the file.
