# Getting started

This chapter installs `acs`, starts a project, and takes one task from
creation to its end. Every command in it was run, against a temporary
project, and its output is copied below.

## Install

`acs` needs Go 1.26 or later. Clone the repository, then run:

```sh
make install     # installs acs into $GOBIN
make check       # formats, vets, lints and tests the source
make hooks       # once per clone: a pre-push hook runs make fmt vet lint
```

`make test` runs the unit tests and the end-to-end scenarios under `e2e/`.
The scenarios need Node, npm and `golangci-lint` v2. The first `make test-e2e`
installs Playwright and its Chromium; `make e2e-setup` does the same by hand.

`make lint` needs `golangci-lint` v2 on your `PATH`; it prints the install
command when the binary is missing. `make hooks` sets `core.hooksPath` to
`.githooks`, which every worktree of the clone shares. The hook refuses a push
when one of its targets fails or `make fmt` changes a file. It runs no test:
in this repository, CI runs the whole check ([CI](ci.md)). Never push with
`--no-verify`. A project that adopts the conventions of this repository
does the same: a versioned hook directory, and `make hooks` once per clone.

`make install` runs `go install ./cmd/acs`. Make sure `$GOBIN` (or
`$GOPATH/bin`, if `$GOBIN` is not set) is on your `PATH`, so a plain `acs`
finds the binary.

## Start a project

A project is a directory with a profile. This repository ships one small
example profile, `examples/personal/profile.yaml`, for one human who works
with agents. Point `acs init` at it to start a new project:

```
$ acs -C /tmp/demo init --name demo --prefix DEMO --profile ~/src/acs/examples/personal/profile.yaml
wrote profile.yaml (extends ~/src/acs/examples/personal/profile.yaml) and agents/coordinator.md
project demo in /tmp/demo, profile personal
2 placeholder(s) left to fill in; run `acs check` to see them
```

- `--name` is the project's name. It becomes part of the checkpoint ref
  (see [Durability](durability.md)), so it follows git ref naming: lower
  case, digits, hyphens and underscores.
- `--prefix` is the prefix of every task ID this project creates, for
  example `DEMO-1`.
- `--profile` names a library profile — a path, or a name the profile
  search path resolves. See
  [The profile reference](profile-reference.md#finding-a-profile).

`acs init` makes `acs.yaml`, the project's own small configuration, and
starts an empty `BOARD.log`, adding both to `.gitignore`. With
`--profile`, it also writes the project's own `profile.yaml`, which
extends it, and `agents/coordinator.md`, with the project's own facts
filled in or left as a placeholder for `acs check` to find. See
[The project file, acs.yaml](profile-reference.md#the-project-file-acsyaml)
for what `acs.yaml` holds, and
[Start a new project](start-a-project.md) for the rest of this
walkthrough: filling in the placeholders and starting the coordinator
with `acs start`.

`-C DIR` tells `acs` where the project root is. The rest of this chapter
leaves it out and works from inside the project directory instead; the
`ACS_BOARD` environment variable does the same job, and is the one an
agent session normally uses. See
[Environment variables](#environment-variables), below.

## Create the first task

```
$ acs create --title "Write the parser" --type feature
DEMO-1 Write the parser (new)
```

The example profile declares three task types (`feature`, `bug`,
`chore`), so `--type` is necessary; a profile with one task type does not
need it. The new task starts in `new`, the workflow's initial status.

```
$ acs list
DEMO-1  none  new  Write the parser
```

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

`acs show` names the transitions the caller can do from the task's
current status. This session ran inside a Claude Code window, with
`ACS_AGENT=human` set by hand — a harness session refuses an empty
`ACS_AGENT`, since an agent that has not named its type must not be
recorded as a human by accident — but a human working inside a
coding-agent's own session is unusual, so the board names the session
anyway. See [Actors](concepts.md#actors).

## Move the task, and record its progress

```
$ acs move DEMO-1 in-progress
DEMO-1: new -> in-progress
```

`start` is restricted to `coordinator, human`; a plain `acs move` picks
the one transition, among those with no outside trigger, that goes from
the task's current status to the status you name. See
[Transitions](concepts.md#transitions).

A session records what it is doing with a note, and can record a default
it took instead of asking:

```
$ acs note DEMO-1 "started reading the grammar"
$ acs assume DEMO-1 "use a hand-written recursive descent parser, because the grammar is small"
```

A human reviews an assumption later, with `acs ack`:

```
$ acs ack DEMO-1
DEMO-1: acknowledged by human (from session 77982911)
```

## Ask a question, and answer it

A session that needs a decision it cannot make on its own asks, instead
of guessing:

```
$ acs ask DEMO-1 "which token format: text or binary?"
DEMO-1: in-progress -> awaiting-decision
```

`acs ask` moves the task to the workflow's decision interrupt — a status
of category `frozen` that exists for exactly this. The board lists it in
its "Needs you" section until someone answers:

```
$ acs answer DEMO-1 "text, it is easier to debug"
DEMO-1: awaiting-decision -> in-progress
```

`acs answer` returns the task to the status it was in before the
question, `in-progress`.

## End the task

The example profile has two ways out of `in-progress`: `hand-over`, to
`review`, and `abandon`, straight to `dropped`. From `review`, the only
way to `done` is a transition that fires `on: pr-merged` — an outside
event a trigger's probe detects, never a status a plain `acs move` can
reach by itself. See [Running a project](running-a-project.md#triggers)
for how that trigger works, with the pull request it watches.

This walkthrough has no real pull request to merge, so it ends the task
the other way:

```
$ acs move DEMO-1 dropped
```

A task also refuses an edit once it is done:

```
$ acs edit DEMO-1 --title "a new title"
acs edit: DEMO-1 is done; a done task is not edited
```

See [Troubleshooting](troubleshooting.md) for this, and every other
refusal, in one place.

## Keep a backup

`acs checkpoint` commits the log into a git ref, so that it has a backup
and can move to a different machine. A project with no `origin` remote
yet can still checkpoint locally:

```
$ acs checkpoint --push=false
refs/acs/boards/demo c25a625d01a9: 8 events, unchanged, not pushed
```

See [Durability](durability.md) for checkpoints, restore, and repair in
full.

## Environment variables

Three environment variables carry a session's identity. `acs init` and
the examples above use `-C DIR` instead, so that they work with no setup;
an agent session sets these instead of passing `-C` on every command.

| Variable | Names |
|---|---|
| `ACS_BOARD` | The project root, in place of `-C`. |
| `ACS_AGENT` | The caller's agent type from the profile, or `coordinator`. Empty means a human — but a human is refused in a shell a registered harness recognizes as its own, unless `ACS_AGENT` is set, because Claude Code sets `CLAUDECODE` in every session it starts. |
| `ACS_TASK` | The task a session works on. `acs` itself never reads this one; a profile's prose, and a project's own scripts, use it. |

`acs spawn` and the `agent.spawn` action set two more, so a session can
tell when its own prompt goes stale — see
[Stale prompts](prompt-composition.md#stale-prompts):

| Variable | Names |
|---|---|
| `ACS_PROMPT_HASH` | The SHA-256 of the prompt the session started with. |
| `ACS_PROMPT_FILE` | Where that prompt is written. |

For a [stacked](concepts.md#tasks) task they also set these two — see
[Agents](agents.md):

| Variable | Names |
|---|---|
| `ACS_STACKED_ON` | The ID of the base task. |
| `ACS_STACKED_ON_BRANCH` | The current branch of the base task, which a restack changes. Not set when the base task has no branch. |

`acs` finds the project root in this order: `-C`, then `ACS_BOARD`, then,
in a harness session, the board that the session index names for it, then
the current directory and its parents. See
[The command reference](command-reference.md) for every command this
chapter used, with its full set of flags.
