# The ACS user manual

ACS, the Agent Coordination System, coordinates standalone coding-agent
sessions and a human that work on one project. This manual describes what
the installed `acs` command does, chapter by chapter:

1. [Introduction](introduction.md) — what ACS is, and is not.
2. [Getting started](getting-started.md) — install `acs`, and take
   the first task from creation to its end.
3. [Start a new project](start-a-project.md) — the one walk-through for
   a new project: `acs init` and `acs start`, from a bare directory to a
   running coordinator, in two commands.
4. [Concepts](concepts.md) — tasks, statuses, workflows, transitions,
   interrupts, approvals, assumptions, limits and actors.
5. [The profile reference](profile-reference.md) — every field of a
   profile, the project file `acs.yaml`, and the user config file.
6. [The command reference](command-reference.md) — every `acs` command,
   its flags, its output formats, and its exit codes.
7. [Agents](agents.md) — agent prose, the harness, spawning a session,
   hooks, and how to write a brief.
8. [Running a project](running-a-project.md) — roles, the board,
   `acs wait`, triggers with a worked GitHub example, and declared
   actions with a worked tracker-push example.
9. [Durability](durability.md) — the log format, checkpoints, restore
   and repair.
10. [Troubleshooting](troubleshooting.md) — every refusal message of the
    engine, what it means, and what to do about it.

[Prompt composition](prompt-composition.md) is a reference page that
[Agents](agents.md) and [Concepts](concepts.md) both point to: the exact
four parts of the text a session reads at the start of its turn.

[The dashboard as an installed app](dashboard-app.md) tells how to
install the dashboard from Chrome and start it at login.

[The dashboard API](dashboard-api.md) is a reference page that
[The command reference](command-reference.md) points to: the page of
`acs dashboard` and every endpoint of its HTTP API.

[The changelog](changelog/README.md) tells how to list the changes between
two versions, one file for each change. The entries before 2026-12-01 14:56 UTC
are in the file [`CHANGELOG.md`](CHANGELOG.md).

[CI of the acs repository](ci.md) tells which jobs run on each push to the
source code of `acs`, and which of them a merge is to
require.

This manual describes the installed engine only: no plans, and no
history. The design records behind a decision live in the owner's
private wiki, and this manual links none of them.
