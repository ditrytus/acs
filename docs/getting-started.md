# Getting started

This chapter installs `acs` and takes one task from creation to its end,
in the project that [Start a new project](start-a-project.md) makes. The
commands print the output shown, with the ids, dates and hashes of your run.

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

`make install` builds a release build and installs it:
`go install -ldflags "..." ./cmd/acs`, with `Build=release` among the
flags. A plain `go install ./cmd/acs` gives a development build, which
refuses to write to a project whose `acs.yaml` has no `fixture: true`: do
not use it for a real project. Make sure `$GOBIN` (or `$GOPATH/bin`, if
`$GOBIN` is not set) is on your `PATH`, so a plain `acs` finds the binary.

`make check`, `make test`, `make test-unit`, `make test-race`,
`make test-e2e` and `make test-claude-code` run one at a time on a
machine, over every clone and worktree. A run that has to wait says how
many are ahead of it: let it wait, and do not start a second one.
`make test-race` is what CI runs for the job `race`; it is not part of the local
routine.
`make check-queue` shows who runs and who waits.

## Start a project

A project is a directory with a profile, in a git repository. [Start a new
project](start-a-project.md) makes one: `git init`, `acs init` and `acs
start`, with the files each one writes. This chapter goes on from there,
in the project's directory, with `/tmp/demo` as the example. Its
`acs.yaml` has `checkpoint: local`, because the new repository has no
`origin` remote yet.

`-C DIR` tells `acs` where the project root is. This chapter leaves it
out, because every command runs from inside the project directory; the
`ACS_BOARD` environment variable does the same job, and is the one an
agent session normally uses. See [Environment
variables](#environment-variables), below.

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
status new (todo, owner coordinator) since 2026-12-06 13:23Z
priority none

transitions for human:
  start: -> in-progress  (coordinator, human)
  drop: -> dropped  (human)

history:
  #3 2026-12-06 13:23Z human created **DEMO-1** Write the parser
```

The history starts at `#3` because `acs init` and `acs start` wrote the
events `#1` and `#2` first. `acs show` names the transitions the caller
can do from the task's current status. In a terminal with no `ACS_AGENT`
set, the caller is the human. Inside a harness session, such as a Claude
Code window, an empty `ACS_AGENT` is refused, since an agent that has not
named its type must not be recorded as a human by accident; set
`ACS_AGENT=human` there. See [Actors](concepts.md#actors).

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
DEMO-1: acknowledged by human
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

`acs show DEMO-1` now lists the ways out of `in-progress`, with the agent
types that each one is for:

```
transitions for human:
  hand-over: -> review  (developer)
       actions: tracker-push run at the time of the move
  block: -> blocked  (developer, coordinator)
  abandon: -> dropped  (human)
  ask -> awaiting-decision  (developer)
  ask --blocked-by -> awaiting-task  (developer)
```

The example profile has three: `hand-over`, to `review`, `block`, to
`blocked`, and `abandon`, straight to `dropped`. A human can make each of
them; on one that names only agent types, such as `hand-over` and `block`,
the move is recorded as an override. From `review`, the only way to `done`
is a transition that fires `on: pr-merged` — an outside event a trigger's
probe detects, never a status a plain `acs move` can reach by itself. See
[Running a project](running-a-project.md#triggers) for how that trigger
works, with the pull request it watches.

This walkthrough has no real pull request to merge, so it ends the task
the other way:

```
$ acs move DEMO-1 dropped
DEMO-1: in-progress -> dropped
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
and can move to a different machine. The project root must be in a git
repository, as [Start a new project](start-a-project.md) makes it; outside
one, the command fails. A project with no `origin` remote yet can still
checkpoint locally:

```
$ acs checkpoint --push=false
refs/acs/boards/demo b1676deeb7492c74167ca7ab97674b3a087fd504: 12 events, unchanged, not pushed
```

The line names the full 40-character hash of the commit. See
[Durability](durability.md) for checkpoints, restore, and repair in
full.

## Environment variables

Three environment variables carry a session's identity. The examples above
run from inside the project directory, with no `-C DIR`; an agent session
sets these instead of passing `-C` on every command.

| Variable | Names |
|---|---|
| `ACS_BOARD` | The project root, in place of `-C`. |
| `ACS_AGENT` | The caller's agent type from the profile, `coordinator`, or `human`. Empty means a human — but a human is refused in a shell a registered harness recognizes as its own, unless `ACS_AGENT` is set, because Claude Code sets `CLAUDECODE` in every session it starts. |
| `ACS_TASK` | The task a session works on. `acs` itself never reads this one; a profile's prose, and a project's own scripts, use it. |

`acs start`, `acs spawn` and the `agent.spawn` action set two more, so a
session can tell when its own prompt goes stale — see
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
