# Prompt composition

`acs prompt` builds the text a session reads at the start of its turn: a
**composed prompt**. This page names each part, and each file path that
feeds it. See [`acs prompt`](command-reference.md#acs-prompt) for the
command line, and `internal/profile/root` for the built-in root profile's
own files.

`acs prompt --role NAME` prints the whole prompt of an agent type. A task
session's own prompt, which `acs spawn` writes and `acs prompt ID` prints,
holds only one generated entry (see [part 5](#5-the-generated-entries)).

## The chain

Every profile extends one parent, `extends: NAME` in its own file. The
binary carries a built-in root profile. A profile that names no `extends:`
of its own still gets the root as its parent, the same as a named one
would be. So a chain always has three kinds of level, root first:

1. **The built-in root**, inside the binary. It declares the agent type
   `coordinator`, with scope `project`, and carries the prose that is true
   of the tooling in any project. The coordinator is mandatory: a merged
   profile without it is an error, and no level can remove it.
2. **A library profile**, shared by more than one project.
3. **The project's own profile**, where the project's own facts and rules
   live.

`acs profile show --origin` names the root's own entries `builtin`.

## The five parts

A composed prompt is five parts, in order. A blank line separates two
parts that are both there. An empty part adds nothing.

### 1. What the role is

The role is an agent type name, or `coordinator`. Each agent type has a
**kind**. `coordinator` is one kind. A different **project-scope** type,
for example an architect, that works on the whole project is a second
kind. A **task-scope** type, for example a developer, that works on one
task is the third kind.

- A task-scope or a different project-scope role starts with the root's
  own generic prose for that kind: `base/task-agent.md` or
  `base/project-agent.md`, inside the root. The coordinator has none of
  its own here. It is a kind of one, not a kind that more than one agent
  type can be.
- Then comes the root's own `agents/NAME.md`, if the root has that file
  and does not declare the agent type. Only `agents/architect.md` is such
  a file. A profile that declares an `architect` gets its text. A profile
  with no `architect` gets no new agent type from it.
- Then, for each level of the chain, root to leaf, that declares the
  agent type, that level's own prose file appends: `agents/NAME.md`,
  relative to that level's own directory, or the path that its own
  `prompt:` field names.

The task-scope base text (`base/task-agent.md`) carries a found-work rule
that defers to the profile: a task-scope role reports found work the way
the profile's prose says. When the profile has no such rule, the role
creates the task.

A level's own file is optional. `acs prompt` skips it in silence if it
is not there. Two levels are different. An explicit `prompt:` path is a
deliberate claim that the file is there, so it must exist. The last
level that declares the type must have a file too: the one that `acs
prompt ID` always needed. `acs check` does not report a missing file of
either kind. Only `acs prompt`, a spawn or a move fails, with a message
that names the file.

An agent entry can set `prompt_mode: replace`. It drops everything that
the composed prompt built for that type up to that level. This includes
the `agents/NAME.md` of the root, and the base text of the root for the
kind of the type: `base/task-agent.md` for a task-scope type,
`base/project-agent.md` for a project-scope type. The base text holds
the sentence that tells the agent to end processes only by the id that
it recorded. With `replace`, the agent does not get that sentence.
Composition then starts again from the own file of that level, in place
of adding to what came before.

### 2. The harness section

This part is true of the coding agent that runs the session, not of ACS
itself. It says how to message and list a different session, and how to
keep a command running in the background. It also says whether the
session keeps or loses its in-window question tool — the agent type's
own `questions:` field decides which. Each harness supplies both
variants of its own text, for each kind. See
`internal/harness/claudecode/prompt_*.md` for Claude Code's own text.

### 3. The items

A generated part with the heading `Items`. It says which
[items](concepts.md#items) the role can open and close, from the
[types of items](profile-reference.md#items) of the profile. For each type it
holds one block:

```
acs assume ID TEXT
  TEXT: What you chose, and why it is safe.
  You made a choice that the task does not state and that is cheap to change. Record it and go on.
  Close: acs withdraw ID SEQ NOTE
    The default no longer holds. Do not leave it for the human to clear.
```

- When the role can open an item of the type: the usage line, the `help` of
  each argument, `open.when` and the sentence under `open.roles` for this
  role.
- For each outcome that the role can choose: the command, the outcome's
  `when` and the sentence under its `roles` for this role.
- An open or an outcome with no `command` shows `acs item open` or
  `acs item close`.

A role can open an item, or choose an outcome, when the `restrict` of that
`open` or outcome names the role: by its own name, `any`, `owner` (the role
owns a status), `project` (the role has the scope `project`) or, for an
outcome, `opener` (the role can open the type). A
command that only the human runs is in no agent's part. The `description` of a
type is not in the prompt. A type that the role can neither open nor close
has no block, and a role with no block has no `Items` part.

### 4. The root rules

For the coordinator only, from the root: the sentence that processes are
ended only by the id that the session recorded (each other agent type
has it in part (1), unless it sets `prompt_mode: replace`), and one
paragraph, the three ownership rules:

- A status passes to a human: tell the human.
- A status passes to an agent: the move's own action starts or wakes the
  session. When `acs answer` or `acs move` prints `wake failed`, or an
  `action.ran` in `acs wait` says `found` with a wake error, wake the
  session with a pointer.
- A status passes to a status the coordinator itself owns: that is its
  move.

### 5. The generated entries

One entry for each status the role's prompt covers:

- The coordinator's prompt, and a different project-scope role's, covers
  each status of each workflow. A project-scope role works on the whole
  project, not one task.
- A task-scope role's prompt, as `acs prompt --role` prints it, covers
  only the statuses that its own type owns, plus the interrupt statuses
  of each workflow. The prompt that a task session gets covers one
  status: the current status of the task in its own workflow. When
  another role owns the task now, it covers the status that the session
  was spawned into.

Each workflow's own entries come in the order of a walk: from the
workflow's initial status, along its transitions, one step at a time. The
merge itself keeps the parent's own statuses first, and appends the
child's own new statuses last. This walk is what keeps that fact out of
the composed prompt: a status a child profile adds gets the place the
walk finds for it, not the last place in the merge.

An interrupt status and a final status always come last, since a task's
own path does not step through either one. The profile's own declared
order breaks a tie. It puts in order a status the walk does not find on
its own. It also puts the interrupt and final statuses in order among
themselves. This order is for the generated entries alone. `acs profile
show` and the board still list statuses in the profile's own declared
order.

Each entry names the status's owner, the owner's limit and each named
limit that holds the status, then every
transition from that status: its name, its target status, who may do it,
its validators and its actions in words, and whether it starts or finds a
session.

Inside an entry, the **note** for that (status, role) pair appends, if
there is one:

- `notes/STATUS/ROLE.md`, at the nearest chain level, leaf to root, that
  has one. A child's own note replaces the parent's. It does not merge
  with it.
- The status's own owner has a different rule when no such file is at
  any level: the status's own activity prose stands in as the note.
  The path is `activities/STATUS/SKILL.md` by default, or the path its
  own `activity:` field names. The file at the default path is optional.
  A path that `activity:` names must exist.

A note's own file name gives its status and its role, not its workflow.
Two workflows can declare a status of the same name, so both of their
entries can point at the same note. The first of these entries prints the
note in full. Each later entry points at the first one, instead of
printing the note again: `Note: as for STATUS (WORKFLOW) above.` The
transitions above the note stay in each entry, one set for each workflow,
since these are not the same.

Two workflows can generate the same entry for a status: the same text
after the heading, and the same note. The prompt then holds one entry,
under a heading that names both workflows: `### awaiting-decision
(delivery, operations)`. Two entries that differ stay apart, one for each
workflow. The entry of the decision interrupt tells an agent that, when
its question asks the human to move the task, the human answers first,
which returns the task, and then moves it.

## Frontmatter

Every prose file this page names can double as something else — a wiki
page, or an Agent Skill's own SKILL.md — and so can start with a YAML
frontmatter block of its own. `acs prompt` strips that block wherever it
reads a file this way: a first line that is exactly `---`, through the
next line that is exactly `---`, plus the blank lines right after it. This
covers every source above, the built-in root's own files and the harness
section included, so a composed prompt never carries one; a `---` that is
not a file's first line, a horizontal rule in the body, is left alone.

## Templates

Each text of a composed prompt is a Go
[`text/template`](https://pkg.go.dev/text/template): the prose files of the
agent types, the notes of a status, the harness section and the rules. It is
parsed and executed on its own, so a condition opens and closes in one file.
A generated entry is not a template, because it quotes strings of the
profile, such as a check command; only `{{project.NAME}}` and
`{{setting.NAME}}` are filled in it. The [items part](#3-the-items) is not a
template either: its text is that of the profile, with nothing filled in. A template has the whole language and
these names:

| In the text | Gives |
|---|---|
| `{{project.name}}`, `{{project.prefix}}`, `{{project.root}}` | the name, the prefix and the root of the project |
| `{{setting.NAME}}` | the value of the [setting](profile-reference.md#settings) |
| `{{task.id}}`, `{{task.type}}`, `{{task.workflow}}`, `{{task.repo}}` | the facts of the session's task; `task.repo` is the name of the repository that the engine uses for the task, empty for the project's own `workdir` |
| `{{label "NAME"}}` | the value of that label of the task, or the empty text |
| `{{link "KIND"}}` | the link of that kind of the task, or the empty text |

For example, this paragraph reaches only a session whose task has the label
`repo`:

```
{{if label "repo"}}
This task works in the repository {{task.repo}}. Open its pull request there.
{{end}}
```

A line that holds only an action stays as an empty line. Write `{{-` or
`-}}` to remove the white space before or after an action. An agent file or
a note that is blank after execution adds nothing to the prompt.

A template gets no data. The dot, `.`, and `$` have a value only in the
block of a `with` or a `range` (the dot), and in a named template that each
call gives a value. A read in any other place, such as `{{.}}`, refuses the
composition.

A prompt is composed for a role, a status and a task. A project session,
such as the coordinator's, has no task: each `task` fact, each `label` and
each `link` gives the empty text. `acs prompt --role TYPE --task ID` prints
the prompt for a task.

The output is deterministic: no function reads the time, the environment or
a file.

A text that does not parse, or that fails when it is executed, refuses the
composition, and the error names the file and the line. A setting that the
project does not supply also refuses it; that error names the setting and the
prose files that use it. `acs check` parses each prose file of the project and
its
libraries, and executes it with no task. Thus it does not execute the text
inside a condition that is false with no task, such as
`{{if label "repo"}}`. An error there, such as a setting with no value, can
pass the check and show only when a prompt is composed for a task.

A literal `{{` in prose must be written as a template action, for example
`{{"{{"}}`.

A change of a fact, such as a new label, changes the prompt of the task's
sessions only when it changes the text. See [Stale prompts](#stale-prompts).

## Worked example

A project's own profile, with no `extends:` of its own, still composes
against the root:

```
root (built-in)
├── agents/coordinator.md, agents/architect.md
└── base/task-agent.md, base/project-agent.md, rules.md
project/profile.yaml
├── agents/coordinator.md      # appends after the root's own coordinator prose
├── agents/developer.md        # the developer's only prose, no other level sets it
└── notes/
    └── in-progress/
        └── developer.md       # the developer's note for its own status
```

`acs prompt --role coordinator` prints the root's coordinator prose, then
the project's own. Next come the harness section, the items and the three rules,
then one entry for each status of each workflow.

`acs prompt --role developer` prints the root's generic task-agent base,
then the project's own developer prose, then the harness section and the
items. Its
entries are `in-progress`, the developer's own status, and each
workflow's interrupt statuses. The developer's own note appends inside
the `in-progress` entry.

## Stale prompts

A binary install, a profile change, a prose edit or a change of a fact
of the task can leave the composed prompt of a running session out of
date. A session started through `acs spawn`, `acs start` or the
`agent.spawn` action learns this by itself, from the SHA-256 hash of the
composed prompt.

- **At spawn or start time**, the environment of the session carries
  `ACS_PROMPT_HASH` (the hash) and `ACS_PROMPT_FILE` (the path of the
  prompt file), and its `session.spawned` event records the hash too, as
  `prompt_hash`.
- **Every `acs` command that loads a board and runs with
  `ACS_PROMPT_HASH` set** (for example not `acs init`, `acs version` or
  `acs check FILE`, which load none) recomposes the prompt that a spawn
  would hand the role of the session on its task now, and compares the
  hash. When the role owns the task's current status,
  that prompt holds the status of the task's own workflow only, so a
  status that two workflows share does not make a session stale. When
  the role does not own it, such as after a hand-over or while the task
  waits on a question, that prompt holds the status that the session was
  spawned into, in the task's workflow. A later move that wakes the
  session in a status of its role gives it that status instead. A session
  that `acs up` resumes, or starts fresh, while another role has the task
  gets the same prompt as the session before it. If the prompt differs, the
  command prints one line to stderr — never stdout, and never a reason its
  own exit code changes — at most once every 10 minutes for that session,
  tracked in a small state file under `prompts/`. `acs hook` never prints
  it, because the harness does not give a hook's stderr to the session;
  the next other command of the session prints it:

  ```
  your prompt changed since this session started; run: acs prompt --diff
  ```

- **`acs prompt --diff`** shows what changed, as a unified diff grouped
  by the composition's own named parts (what you are, harness, items, rules,
  or one generated entry, by name) — against the prompt the session started
  with, or, once acknowledged, the version `acs prompt --ack` last
  recorded.
- **`acs prompt --ack`** records that the session has read the change:
  it appends a `session.prompt-acked` event, with the old and the new
  hash, and makes that new version the session's own reference, so the
  notice stops until something changes again.
- **`acs show`** marks each live session's own prompt `current`, `acked`
  (acknowledged, and still matching), or `stale`, recomposed the same way
  at render time — not folded into the log, so a line clears the moment
  a session's reference catches up. A task whose live session has run on
  a stale prompt for more than 30 minutes gets its own line in the
  board's "Needs you" section, under "Stale prompts".
- **A restored session** has no `ACS_*` variable. The notice, `--diff` and
  `--ack` take the agent and the task from the session's record, as [every
  command does](troubleshooting.md). The
  record holds no prompt file and no hash: the notice still needs
  `ACS_PROMPT_HASH`, and the two commands still need `ACS_PROMPT_FILE`.
- **A session started by hand**, with no `ACS_PROMPT_HASH`, gets no
  notice, and `acs show` marks nothing: there is no reference to compare
  against.
- **`acs prompt --diff` and `acs prompt --ack` work for a project session
  too** (the coordinator, or another project-scope agent type), the same
  as for a task session, once its environment carries `ACS_PROMPT_FILE`.
  `acs start` writes the reference of a project session, as `acs spawn`
  does for a task session. A project session started by hand has no
  reference, exactly like the point above.

Recomposing is cheap — the same files and merged profile every `acs`
command already loads — so this check adds no daemon and no separate
cache of its own.

See [After a compaction, a resume or a clear](agents.md#after-a-compaction-a-resume-or-a-clear)
for how a `SessionStart` hook uses this same diff to catch a session up
right after its own context stops being a reliable record of it.
