# Introduction

This chapter says what ACS is, and what it is not. Later chapters give the
detail: [Start a new project](start-a-project.md) sets up a first project,
[Getting started](getting-started.md) takes a task through it, and
[Concepts](concepts.md) names every idea this chapter only points at.

## What ACS is

ACS, the Agent Coordination System, coordinates several standalone coding
agent sessions and a human that work on one project. A **task** moves
through a **workflow** of named statuses, for example `new`, `in-progress`
and `done`. An agent session works one task at a time. A **coordinator**
session reads the state of the project, starts and wakes agent sessions,
and asks the human only when a decision needs one.

ACS is a command-line program, `acs`. It has three parts:

- **The engine.** A Go program that knows tasks, statuses, transitions,
  actors and an append-only log. It knows no status names of its own, and
  no project: it reads all of that from a profile.
- **Profiles.** A YAML file that gives a project its workflow: the task
  types, the statuses, the transitions between them, the agent types, and
  the shared resources, if any. One profile can serve many projects.
- **Prose.** Markdown files that tell an agent what to do: an agent type's
  own description, and the activity for one status. The engine renders it
  as a template — conditions on the task's type, labels and repository, and
  the project's and the profile's own values — and composes a session's
  prompt from it (see [Prompt composition](prompt-composition.md)). It
  refuses a prompt that still holds a `<<FILL: ...>>` placeholder. `acs check`
  also reads each `acs move` that the prose tells an agent to run, and
  refuses one that the agent's type may not run.

The rule that separates the three: structure decides *whether* something
can happen, and *who* does it. That is the engine and the profile. Prose
decides *how*. A condition that a command can examine is a validator, in
the profile, not an instruction in the prose.

## What ACS is not

ACS does not run a coding agent. It starts one, in a **harness** — the
program that runs an agent session, for example Claude Code — and it talks
to that harness through hooks and a launcher script. See
[Agents](agents.md) for the harness.

ACS does not have a database. A project is a directory; its state is a
file that a human, or a script, can read. `acs dashboard` does serve
that same state as a web page and a JSON API, for a human to watch it
live — see [The dashboard API](dashboard-api.md). What it shows comes from
the log, with two additions that are no event of the log:

- the heartbeat of each session, read from its session record: the last
  tool it used, how long it has run, a dialog it waits on;
- whether the session's process is gone, read from the process table.

## The log is the truth

Every change to a task, and to the project's own configuration, is one line
in `BOARD.log`, the project's **event log**. A heartbeat of a session is
not a change: the hooks that report one write no event.

`acs` renders that log into `BOARD.md`, a board a human can read at a
glance. A human never edits `BOARD.md` by hand: the next render
overwrites it.

Because the log is the truth, a task's state is never stored on its own.
`acs` folds the log into the current state. It keeps a copy of that state in
a file, so that it need not read the old events again, but the log alone
decides what the state is. Because the log decides, two commands that read and
write at the same time cannot disagree: a write locks the log, brings the
state up to its last event, checks its rule, and appends, as one step. See
[Durability](durability.md) for the log's format, and how it moves between
machines.

## How a profile describes a workflow

A profile gives a project's workflow: which statuses a task type passes
through, and which moves between them are correct. Each status carries a
**category** — `todo`, `active`, `frozen` or `done` — so the board can
group any profile's tasks the same way, with no knowledge of its status
names.

A move between two statuses is a **transition**. A transition has three
parts, after the pattern that issue trackers use:

- **restrict**, who may do it: a human, an agent type, or the system;
- **validate**, what must be true first: a human approval, a finished set
  of blockers, the tasks that it is after, a shell command that exits 0
  (a project's own, or the check of the task's repository), and a limit on
  the tasks in a set of statuses;
- **actions**, what happens after: make a git worktree, start or wake the
  next agent's session.

A transition can also fire on an outside event instead of a person or an
agent choosing to do it — a pull request that merges, for example. See
[Concepts](concepts.md) for transitions in full, and
[Running a project](running-a-project.md) for a worked trigger.

## How coordination works, in one paragraph

An agent session works its task, then hands it to the next status with
`acs move`. If that status belongs to a different agent type, the move's
own `agent.spawn` action starts, or wakes, that agent's session; so does
`acs answer`, which returns a task from `awaiting-decision`. The
coordinator acts only when the wake fails, or when a session is gone and
needs `acs spawn`.

A session that has nothing to do ends its turn; that costs nothing,
because no session polls. The coordinator alone watches the log with one
background command, `acs wait`, which returns the moment a new event
lands. This is why ACS needs one, and only one, session that never stops
watching: everyone else can safely go idle.

A trigger needs no session: `acs relay` runs its probe.

## Where to read next

- [Getting started](getting-started.md): install `acs` and take one task
  from creation to its end.
- [Start a new project](start-a-project.md): `git init`, `acs init` and
  `acs start`, from an empty folder.
- [Concepts](concepts.md): every idea this chapter named, in full.
- [The profile reference](profile-reference.md) and
  [The command reference](command-reference.md): the two chapters you come
  back to.
- [Agents](agents.md), [Running a project](running-a-project.md),
  [Durability](durability.md) and [Troubleshooting](troubleshooting.md):
  the rest.
