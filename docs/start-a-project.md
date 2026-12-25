# Start a new project

This chapter takes an empty folder to a running coordinator: `git init`,
`acs init`, a fill-in of the placeholders, and `acs start`. It is the one
place that describes these steps. The folder is `/tmp/demo`, and `~/src/acs`
is your clone of this repository. Use a release build (`make install`); a
development build refuses a project whose `acs.yaml` has no `fixture: true`.
Run the commands in a plain terminal, not in the shell of an agent session:
there, `acs init` refuses until `ACS_AGENT=human` is set (see
[Getting started](getting-started.md#environment-variables)).
Your ids, dates, hashes and paths differ from the ones shown. See
[Getting started](getting-started.md) for the install step and for a task
from its creation to its end.

## Make the folder a git repository

A project keeps a checkpoint of its log in a git ref of the project
root's own repository (see [Durability](durability.md)), and most writes
make one. Without a git repository, each of those writes prints a warning.
So the first command makes the folder a repository:

```
$ git init /tmp/demo
Initialized empty Git repository in /tmp/demo/.git/
$ cd /tmp/demo
```

The rest of this chapter, and [Getting started](getting-started.md),
run from inside `/tmp/demo`, with no `-C`.

## Run `acs init`: the project's own profile

`acs init` needs a library profile to build on: a workflow, its agent
types, and its own prose. This repository ships one small example,
`examples/personal/profile.yaml`. Point `--profile` at it (a path, or a
name the profile search path resolves — see
[Finding a profile](profile-reference.md#finding-a-profile)):

```
$ acs init --name demo --prefix DEMO --profile ~/src/acs/examples/personal/profile.yaml
wrote profile.yaml (extends ~/src/acs/examples/personal/profile.yaml) and agents/coordinator.md
project demo in /tmp/demo, profile personal
2 placeholder(s) left to fill in; run `acs check` to see them
```

`acs init` wrote these files in `/tmp/demo`:

- `acs.yaml`, the project's own small configuration.
- `BOARD.log`, the event log. It holds one event, `project.created`.
- `BOARD.md`, the board, rendered from the log.
- `.gitignore`, with the lines `/BOARD.log` and `/BOARD.md`, and the lines
  for the [saved state](durability.md#the-saved-state). The log
  and the board file stay out of your commits; the log goes to the
  checkpoint ref instead. `acs.yaml` is not ignored: commit it.
- `profile.yaml` and `agents/coordinator.md`, because `--profile` was given:
  - `profile.yaml` is the project's own profile. `extends:` names the library
    profile; `agents: {coordinator: {}}` declares the coordinator at this
    level too, with no field of its own, so that `agents/coordinator.md`,
    below, joins the coordinator's own composed prompt. Everything else —
    the workflow, the coordinator's model, its prose — still comes from the
    library profile, by the merge rule of
    [profile inheritance](profile-reference.md#profile-inheritance). A
    comment block at the top says what belongs in this file: the project's
    own facts, its own rules, and any change to the library's workflow.
  - `agents/coordinator.md` holds the project's own facts: where the code
    is, from `--workdir`, and where its design notes and decisions live,
    from `--knowledge`. Neither flag was given here, so both are left as a
    placeholder, in the exact form `acs check` looks for:

```
## Project facts

The code is in <<FILL: where the code is>>.

Design notes and decisions are in <<FILL: where the knowledge (design notes, decisions) lives>>.
```

`acs init` never overwrites a `profile.yaml` that is already there, so
running it again over the same directory is safe.

A new repository has no `origin` remote, so the push of each checkpoint
fails and prints a warning. Until the project has a remote, add this line
to `acs.yaml`; the field is described in [Durability](durability.md):

```
checkpoint: local
```

The warning reads `acs: warning: the checkpoint ... is local, but the push
failed`.

## Find, and fill in, a placeholder

`acs check` reports every `<<FILL: ...>>` marker under the project root,
by file and line, as a warning — it does not fail the command:

```
$ acs check
project demo, profile personal (/tmp/demo/profile.yaml): valid, 0 tasks agree with it
acs check: warning: agents/coordinator.md:3: unfilled placeholder <<FILL: where the code is>>
acs check: warning: agents/coordinator.md:5: unfilled placeholder <<FILL: where the knowledge (design notes, decisions) lives>>
```

A composed prompt is stricter: it refuses outright, rather than hand a
session prose that still says what to fill in instead of the fact
itself.

```
$ acs prompt --role coordinator
acs prompt: /tmp/demo/agents/coordinator.md still has a placeholder left: <<FILL: where the code is>> (fill it in, or see what acs check reports)
```

Edit `agents/coordinator.md` by hand, replacing each placeholder with the
real fact:

```
## Project facts

The code is in ~/src/demo.

Design notes and decisions are in ~/wiki/demo.
```

`acs check` now prints its summary line and no warning, and `acs prompt
--role coordinator` composes the coordinator's full prompt: the rules that
hold in every project, the library profile's prose for this workflow, then
the project's own facts, then a generated entry for every status of every
workflow. See [Prompt composition](prompt-composition.md).

```
$ acs prompt --role coordinator | head -3
You are the coordinator of demo, a project that ACS
coordinates. `ACS_AGENT` names your agent type; `ACS_BOARD` names the
project root. You never act as the human: only a human uses `--force`.
```

## Start the coordinator

`acs start TYPE` starts the session for a project-scope agent type: one
that serves the whole project, not one task. That is the coordinator,
always, or a different type the profile declares, such as an architect
(see [Agent scope](profile-reference.md#agent-scope)).

It is for a human only, in a real terminal: it refuses when the calling
shell belongs to an agent. With no override, it opens a real `cmux`
workspace or terminal window and hands it a real coding-agent session.
(`cmux` is the terminal multiplexer that ACS opens sessions in.)
`ACS_BACKEND=none` proves the command without opening one, the way [`acs
spawn`](command-reference.md#acs-spawn) already does; this walkthrough
uses it, so it never opens a window of its own:

```
$ ACS_BACKEND=none acs start coordinator
acs-demo-coordinator: not started (ACS_BACKEND=none) none:1 on none (harness claude-code)
```

The session's name is `acs-demo-coordinator`. `none:1` is where the
backend put the session: its workspace and its tab, here `none` and `1`.

### A second start

While the coordinator's session is alive, a second `acs start` refuses and
names that session, so that a human never starts a second coordinator by
mistake:

```
$ ACS_BACKEND=none acs start coordinator
acs start: coordinator already has a live session (none:1); pass --force-new to start another
```

`acs start` reads the log to decide whether the session is alive:

- A session is alive while its harness process runs and the harness has
  not reported that the session ended. The harness is the coding-agent
  program, and its hooks send the `session.started` event.
- A session that was spawned but has sent no `session.started` yet counts
  as alive for ten minutes.

`ACS_BACKEND=none` starts no harness process, so no `session.started`
comes, and the refusal above is what you see for ten minutes.
`--force-new` skips the decision and starts a session regardless, for one
that hangs.

When the session is not alive — its harness process is gone, or it has
ended, as after a restart of cmux or a closed terminal — `acs start`
resumes it in a new window, with the same environment and directory as a
fresh start. Two fall-backs end in a fresh session and a note on stderr
that says why, not in a refusal:

- The log holds no harness session ID to resume.
- The harness cannot resume the recorded ID, or the resumed session sends
  no `session.started` within 30 seconds.

[Starting the coordinator](agents.md#starting-the-coordinator) lists the
whole decision.

After a restart of the machine or of cmux, run `acs up` instead of
`acs start`: it brings back the coordinator, the dashboard, the
[relay](command-reference.md#acs-relay) and the sessions that should run now (a session of a task comes back only when
its agent type owns the task's status; `--all` brings back every one),
and leaves alone what runs. `--dry-run` changes nothing and says what each
one would get:

```
$ acs up --dry-run
coordinator: alive
dashboard: started fresh: it does not answer on port 7714
otel: skipped: not configured
acs up: dry run, nothing changed
```

See [`acs up`](command-reference.md#acs-up).

### A task-scope type

`acs start` also refuses a task-scope agent type — there is no task to
own:

```
$ acs start developer
acs start: "developer" is not a project-scope agent type (known: coordinator)
```

### What the session gets

The session starts in the project root, named `acs-<project>-<type>`,
with `ACS_AGENT` and `ACS_BOARD` in its environment — no `ACS_TASK`,
since a project session works on no one task. Its first message is
`Start: read the board.`; the composed prompt already says, in its own
"At the start of a session" section, what to do from there. A resumed
session gets `This session was restored after an interruption. Read the
board and continue.` instead. See
[Starting the coordinator](agents.md#starting-the-coordinator).
