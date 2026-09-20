# Introduction

This chapter says what ACS is, and what it is not. Later chapters give the
detail: [Getting started](getting-started.md) sets up a first project, and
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
  own description, and the activity for one status. The engine loads this
  prose; it does not read it.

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
live — see [The dashboard API](dashboard-api.md) — but nothing it shows
comes from anywhere but the log.

## The log is the truth

Every change to a project is one line in `BOARD.log`, the project's
**event log**. `acs` renders that log into `BOARD.md`, a board a human can
read at a glance. A human never edits `BOARD.md` by hand: the next render
overwrites it.

Because the log is the truth, a task's state is never stored on its own.
`acs` folds the whole log, every time, into the current state. This is
also why two commands that read and write at the same time cannot
disagree: a write locks the log, folds it, checks its rule, and appends,
as one step. See [Durability](durability.md) for the log's format, and how
it moves between machines.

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
  of blockers, or a shell command that exits 0;
- **actions**, what happens after: make a git worktree, start the next
  agent's session.

A transition can also fire on an outside event instead of a person or an
agent choosing to do it — a pull request that merges, for example. See
[Concepts](concepts.md) for transitions in full, and
[Running a project](running-a-project.md) for a worked trigger.

## How coordination works, in one paragraph

An agent session works its task, then hands it to the next status with
`acs move`. If that status belongs to a different agent type, the
coordinator starts, or wakes, that agent's session. A session that has
nothing to do ends its turn; that costs nothing, because no session polls.
The coordinator alone watches the log with one background command,
`acs wait`, which returns the moment a new event lands. This is why ACS
needs one, and only one, session that never stops watching: everyone else
can safely go idle.

## Where to read next

- [Getting started](getting-started.md): install `acs`, start a project,
  and take one task from creation to its end.
- [Concepts](concepts.md): every idea this chapter named, in full.
- [The profile reference](profile-reference.md) and
  [The command reference](command-reference.md): the two chapters you come
  back to.
- [Agents](agents.md), [Running a project](running-a-project.md),
  [Durability](durability.md) and [Troubleshooting](troubleshooting.md):
  the rest.
