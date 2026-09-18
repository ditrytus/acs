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
- Tasks, transitions, the `restrict` rule, and the `blockers`, `approval` and `check` validators.
- Interrupts: `acs ask` moves a task to wait for a decision or for a different task. `acs answer` returns the task to its previous status.
- The board, and checkpoints with restore.
- `acs prompt`: it prints the agent and activity prose for a task.
- `acs spawn`: it starts, or finds, the session that owns the current status of a task.

A profile can also contain actions, a resource interrupt (for leases), and transitions that an external event starts. The engine parses these fields, but it does not do them at this time. If a transition uses one of them, `acs` stops with the message "not implemented yet". The engine does not skip a rule without a message. A human can use `--force` to do the transition.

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

Only `acs init` and `acs restore` make `BOARD.log`. The other commands stop if there is no log. Thus, a command in the wrong directory, for example in a git worktree, cannot start a different history.

`acs` finds the project root in this order: the `-C` flag, the `ACS_BOARD` variable, then the current directory and its parents.

If a write stops part of the way, `acs` removes the partial event. After a crash, `acs repair` removes a partial last line.

## Actors

The `ACS_AGENT` variable names the actor.

- An agent sets `ACS_AGENT` to its agent type from the profile, or to `coordinator`.
- A human does not set `ACS_AGENT`. But in a Claude Code session, `acs` refuses to operate if `ACS_AGENT` is not set, because Claude Code sets `CLAUDECODE` in the shells of its agents.
- A human can do each transition that the workflow declares. If the `restrict` list of the transition does not name `human`, the event records an override.

The environment is a convention, not a security boundary.

## Checkpoints

`acs checkpoint` commits the log to the ref `refs/acs/boards/<name>` in the git repository of the project root. Each checkpoint has the previous checkpoint as its parent. A checkpoint does not change the index, the working tree, or a branch.

The log of each checkpoint must start with the log of the previous checkpoint. If the log is shorter, or if it is a different history, `acs checkpoint` stops with an error. Thus, the ref can only get longer.

By default, `acs` makes a checkpoint and pushes it after each `create` and each `move`. The `checkpoint` field in `acs.yaml` changes this: `push` (the default), `local`, or `off`. If the push is not successful, `acs` shows a warning and keeps the change. The push does not run the hooks of the repository, and it stops after 30 seconds.

`acs restore` compares the local checkpoint ref with the remote ref, and uses the newer one. The local ref is newer if it has checkpoints that a push did not send. If the two refs have different histories, `acs restore` stops with an error.

`acs restore` writes the log in these conditions:

- There is no local log.
- The local log is a prefix of the checkpoint.

If the local log has more events, `acs restore` changes nothing. If the two logs are different histories, `acs restore` stops with an error.

Only one machine can write to a project at a time. To move a project, make a checkpoint on the first machine, then restore it on the second machine.

## acs wait

`acs wait [--after SEQ] [--timeout DURATION]` stops when the log has a new event from an actor that is not the caller. It prints the new events, then it stops.

A match is an event with a sequence number more than SEQ, from an actor that is not the caller. An event from the actor `system` is always a match. Without `--after`, SEQ is the last sequence number in the log when the command starts. Give the last sequence number that you read as SEQ. Then no event can fall between two waits.

If the log has a match when `acs wait` starts, it stops immediately.

On a match, `acs wait` prints each event with a sequence number more than SEQ, in the format of `acs log`. This list can include events from the caller. Then it prints one more line: `next: acs wait --after N`. N is the last sequence number that it printed. The exit code is 0.

With `--timeout`, if no match comes before the time ends, `acs wait` prints only the `next:` line. N is then the last sequence number in the log. The exit code is 3. Without `--timeout`, `acs wait` waits with no limit.

`acs wait` reads the log. It does not write to it. It refuses a root with no log, like the other commands.

## Profiles

See `examples/personal/profile.yaml` for a small profile. See `internal/profile/testdata/full.yaml` for each field that the schema knows.

Each status has a category: `todo`, `active`, `frozen` or `done`. The board groups tasks by category, so that it can show each profile without knowledge of its status names.

A status can set `needs:`, one line of text that tells the human what to do. A status can also set `excerpt:`, `body` or `note`. The board uses these two fields in its "Needs you" section, for each status that a human owns.

With `excerpt: body`, the board shows the first paragraph of the current body of the task, cut to eight lines. With `excerpt: note`, the board shows the last note. With no `excerpt:` field, the board shows the last note too.

A transition has these parts:

- `restrict`: the actors that can do it.
- `validate`: the conditions that must be correct.
- `actions`: the effects that come after it.

An `approval` validator names an actor, for example `approval: human`. It passes when the log has an approval from that actor, recorded after the task entered its current status. `acs approve ID` records an approval as the actor that runs it.

A note on the task, after the approval, can make the approval stale.

- A note from an actor other than the approver, after the approval, cancels it.
- A note from the approver itself does not cancel its own approval.
- `acs move` and `acs show` name the stale approval and the note that canceled it.
- Give the approval again to clear the staleness.

A `check` validator names a shell command, for example `check: make check`. `acs move` runs the command through `sh -c`. The command gets the environment of the caller, plus `ACS_TASK` and `ACS_BOARD`. `acs` finds the directory for the command in this order:

- the workdir of the task, when the engine has one (ACS-10 adds this).
- the directory of the caller, when it is a git worktree of the same repository as the workdir of the project.
- the workdir of the project, or the project root when the project names no workdir.

The time limit is 10 minutes. If the command does not stop before the limit, `acs` kills the full process group. The exit code of the command is then not 0. `acs move` does not hold the log lock while a check runs. Thus, a long check does not stop other agents.

Each run of a check adds a `check.ran` event to the log, with the exit code of the command. If the exit code is not 0, `acs move` refuses the move, and shows the exit code and the tail of the output: the last 20 lines, 2 KB at most. Checks run in list order. If a check has an exit code that is not 0, subsequent checks in the list do not run. A human with `--force` skips checks, like the other validators.

`acs show` cannot know the result of a check before the move. For a check validator, it shows only that the command runs at the time of the move.

`acs workflow` shows a workflow as a Mermaid state diagram. `acs check FILE` validates a profile.

An agent type can set `prompt`, the path of its prose file. The default path is `agents/NAME.md`, relative to the profile file.

A status can set `activity`, the path of its activity prose file. The default path is `activities/STATUS/SKILL.md`. The file at the default path is optional. `acs prompt` skips it if it does not exist. If `activity` names a path, that file must exist, or `acs prompt` stops with an error.

`acs prompt ID` prints the agent prose and the activity prose for the current status of a task.

`acs spawn` starts the session that owns the current status of a task: its model, its prompt, and ACS_BOARD, ACS_TASK and ACS_AGENT in its environment. Give it a worktree with `--cwd`. `acs spawn` does not make the worktree. If the status has `instance: reuse`, `acs spawn` looks first for a session with the same title. If it finds one, `acs spawn` starts no new session.

`acs spawn` picks its backend by machine: cmux if the machine has cmux on its PATH, a new Terminal.app window if not. `--permission-mode` sets the mode of the new session. The default is `auto`: a spawned session can speak to the coordinator, or to a human. It is not necessary to disable all permission checks.

## Harnesses

A harness is the program that runs an agent session, for example Claude Code. A backend is where its window opens: see `acs spawn` above. Every harness can run in every backend.

`internal/harness` holds the interface between the engine and a harness. It has three parts:

- launch: build the command line for a session.
- vocabulary: examine a model name and a permission mode, and give the default permission mode.
- detection: find if a shell belongs to one of its sessions, and its session ID.

`internal/harness/claudecode` is the harness for Claude Code, the only one today.

A profile can set `harness:` at the top level, or on an agent type. An agent type without its own harness uses the harness of the profile. A profile without one uses `claude-code`. An unknown name is a profile error.

A new harness is a new package. It implements the interface. It registers itself under its own name.
