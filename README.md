# acs: the Agent Coordination System

`acs` coordinates standalone agent sessions and humans that work on one project.

- A **profile** gives the workflow: the statuses, the transitions, and who can do each transition.
- An **event log**, `BOARD.log`, records each change. The log is the only source of truth.
- `acs` renders the log into `BOARD.md`, a board that a human can read quickly.
- `acs` keeps checkpoints of the log in a git ref, so that the log has a backup and can move to a different machine.

## Status

This is the first core. ACS uses it to coordinate its own development.

These parts work:

- Profiles, with strict validation. An unknown field is an error.
- The event log, with locks for writers in different processes.
- Tasks, transitions, the `restrict` rule, and the `blockers` validator.
- The board, and checkpoints with restore.

A profile can also contain approvals, check commands, actions, leases, interrupts, and transitions that an external event starts. The engine parses these fields, but it does not do them at this time. If a transition uses one of them, `acs` stops with the message "not implemented yet". The engine does not skip a rule without a message. A human can use `--force` to do the transition.

## Install

```sh
make install     # installs acs into $GOBIN
make check       # formats, vets and tests
```

## Start

```sh
acs -C path/to/project init --name demo --prefix DEMO --profile ~/src/acs/examples/personal/profile.yaml
acs create --title "Write the parser"
acs show DEMO-1
acs move DEMO-1 in-progress
acs checkpoint
```

## The project root

A project root is a directory with these files:

| File | Git | Content |
|---|---|---|
| `acs.yaml` | tracked | The project name, the task ID prefix, and the profile. |
| `BOARD.log` | ignored | The event log. One CloudEvents 1.0 event on each line. |
| `BOARD.md` | ignored | The rendered board. Do not edit it: the next render overwrites it. |

`acs init` adds the two board files to the `.gitignore` file of the project root.

`acs` finds the project root from the `-C` flag, from the `ACS_BOARD` variable, or from the current directory and its parents.

## Actors

The `ACS_AGENT` variable names the actor.

- An agent sets `ACS_AGENT` to its agent type from the profile, or to `coordinator`.
- A human does not set `ACS_AGENT`. But in a Claude Code session, `acs` refuses to operate if `ACS_AGENT` is not set, because Claude Code sets `CLAUDECODE` in the shells of its agents.
- A human can do each transition that the workflow declares. If the `restrict` list of the transition does not name `human`, the event records an override.

The environment is a convention, not a security boundary.

## Checkpoints

`acs checkpoint` commits the log to the ref `refs/acs/boards/<name>` in the git repository of the project root. Each checkpoint has the previous checkpoint as its parent. A checkpoint does not change the index, the working tree, or a branch.

By default, `acs` makes a checkpoint and pushes it after each `create` and each `move`. The `checkpoint` field in `acs.yaml` changes this: `push` (the default), `local`, or `off`. If the push is not successful, `acs` shows a warning and keeps the change.

`acs restore` gets the checkpoint from the remote and writes the log in these conditions:

- There is no local log.
- The local log is a prefix of the checkpoint.

If the local log has more events, `acs restore` changes nothing. If the two logs are different histories, `acs restore` stops with an error.

Only one machine can write to a project at a time. To move a project, make a checkpoint on the first machine, then restore it on the second machine.

## Profiles

See `examples/personal/profile.yaml` for a small profile. See `internal/profile/testdata/full.yaml` for each field that the schema knows.

Each status has a category: `todo`, `active`, `frozen` or `done`. The board groups tasks by category, so that it can show each profile without knowledge of its status names.

A transition has these parts:

- `restrict`: the actors that can do it.
- `validate`: the conditions that must be correct.
- `actions`: the effects that come after it.

`acs workflow` shows a workflow as a Mermaid state diagram. `acs check FILE` validates a profile.
