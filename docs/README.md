# The ACS user manual

ACS, the Agent Coordination System, coordinates standalone coding-agent
sessions and a human that work on one project. This manual describes what
the installed `acs` command does, chapter by chapter:

1. [Introduction](introduction.md) — what ACS is, and is not.
2. [Getting started](getting-started.md) — install `acs`, start a
   project, and take one task from creation to its end.
3. [Concepts](concepts.md) — tasks, statuses, workflows, transitions,
   interrupts, approvals, assumptions, limits and actors.
4. [The profile reference](profile-reference.md) — every field of a
   profile, the project file `acs.yaml`, and the user config file.
5. [The command reference](command-reference.md) — every `acs` command,
   its flags, its output formats, and its exit codes.
6. [Agents](agents.md) — agent prose, the harness, spawning a session,
   hooks, and how to write a brief.
7. [Running a project](running-a-project.md) — roles, the board,
   `acs wait`, and triggers, with a worked GitHub example.
8. [Durability](durability.md) — the log format, checkpoints, restore
   and repair.
9. [Troubleshooting](troubleshooting.md) — every refusal message of the
   engine, what it means, and what to do about it.

[Prompt composition](prompt-composition.md) is a reference page that
[Agents](agents.md) and [Concepts](concepts.md) both point to: the exact
four parts of the text a session reads at the start of its turn.

[The dashboard API](dashboard-api.md) is a reference page that
[The command reference](command-reference.md) points to: every endpoint
of `acs dashboard`'s HTTP API.

This manual describes the installed engine only: no plans, and no
history. The design records behind a decision live in the owner's
private wiki, and this manual links none of them.
