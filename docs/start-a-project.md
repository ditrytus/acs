# Start a new project

This chapter takes a bare directory to a running coordinator, in two
commands: `acs init` and `acs start`. Every command below was run for
real, against a temporary directory, and its output is copied below. See
[Getting started](getting-started.md) for the install step and the rest
of a task's own lifecycle.

## Write the project's own profile

`acs init` needs a library profile to build on: a workflow, its agent
types, and its own prose. This repository ships one small example,
`examples/personal/profile.yaml`. Point `--profile` at it (a path, or a
name the profile search path resolves — see
[Finding a profile](profile-reference.md#finding-a-profile)):

```
$ acs -C /tmp/demo init --name demo --prefix DEMO --profile ~/src/acs/examples/personal/profile.yaml
wrote profile.yaml (extends ~/src/acs/examples/personal/profile.yaml) and agents/coordinator.md
project demo in /tmp/demo, profile personal
2 placeholder(s) left to fill in; run `acs check` to see them
```

Four files now exist in `/tmp/demo`: `acs.yaml`, the project's own small
configuration, and `BOARD.log`, an empty event log — both from every
`acs init` — plus the two this run wrote because `--profile` was given:

- `profile.yaml`, the project's own profile. `extends:` names the library
  profile; `agents: {coordinator: {}}` declares the coordinator at this
  level too, with no field of its own, so that `agents/coordinator.md`,
  below, joins the coordinator's own composed prompt. Everything else —
  the workflow, the coordinator's model, its prose — still comes from the
  library profile, through the one merge rule. A comment block at the top
  says what belongs in this file: the project's own facts, its own rules,
  and any change to the library's workflow. See
  [Profile inheritance](profile-reference.md#profile-inheritance).
- `agents/coordinator.md`, with the project's own facts: where the code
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

## Find, and fill in, a placeholder

`acs check` reports every `<<FILL: ...>>` marker under the project root,
by file and line, as a warning — it does not fail the command:

```
$ acs -C /tmp/demo check
project demo, profile personal (/tmp/demo/profile.yaml): valid, 0 tasks agree with it
acs check: warning: agents/coordinator.md:3: unfilled placeholder <<FILL: where the code is>>
acs check: warning: agents/coordinator.md:5: unfilled placeholder <<FILL: where the knowledge (design notes, decisions) lives>>
```

A composed prompt is stricter: it refuses outright, rather than hand a
session prose that still says what to fill in instead of the fact
itself.

```
$ acs -C /tmp/demo prompt --role coordinator
acs prompt: /tmp/demo/agents/coordinator.md still has a placeholder left: <<FILL: where the code is>> (fill it in, or see what acs check reports)
```

Edit `agents/coordinator.md` by hand, replacing each placeholder with the
real fact:

```
## Project facts

The code is in ~/src/demo.

Design notes and decisions are in ~/wiki/demo.
```

`acs check` now reports nothing, and `acs prompt --role coordinator`
composes the coordinator's full prompt: the root's own prose (what is
true of the tooling in any project), the library's own prose for this
workflow, then the project's own facts, then a generated entry for every
status of every workflow. See
[Prompt composition](prompt-composition.md).

```
$ acs -C /tmp/demo prompt --role coordinator | head -3
You are the coordinator of demo, a project that ACS
coordinates. `ACS_AGENT` names your agent type; `ACS_BOARD` names the
project root. You never act as the human: only a human uses `--force`.
```

## Start the coordinator

`acs start TYPE` starts the session for a project-scope agent type: the
coordinator, always, or a different one the profile declares, such as an
architect. It is for a human only, in a real terminal — it refuses when
the calling shell belongs to an agent. With no override, it opens a real
`cmux` workspace or terminal window and hands it a real coding-agent
session; `ACS_BACKEND=none` proves the command without opening one, the
way [`acs spawn`](command-reference.md#acs-spawn) already does — this
walkthrough uses it, so it never opens a window of its own:

```
$ ACS_BACKEND=none acs -C /tmp/demo start coordinator
acs-demo-coordinator: not started (ACS_BACKEND=none) none:1 on none (harness claude-code)
```

Unlike `acs spawn`, `acs start` never finds and reuses a live session
silently while its window is still open: a second `acs start coordinator`
then refuses outright, naming the session it already recorded —
`coordinator already has a live session (REF); pass --force-new to start
another` — so a human never starts a second coordinator by mistake.

A window can go without the session ending cleanly, though — a restart of
the backend, a closed terminal — leaving the log still calling the
session live with no window there to refuse over. `acs start` checks the
backend for that session's own workspace, by title (ACS-107), before it
refuses: finding none, it resumes the session instead, continuing the
harness session it already had on record (from an earlier
`session.started` hook event), in the same environment and cwd a fresh
start would use:

```
$ ACS_BACKEND=none acs -C /tmp/demo start coordinator
acs-demo-coordinator: not resumed (ACS_BACKEND=none) none:1 on none (harness claude-code)
acs start: resumed harness session 3f1a2b9c-...
```

`ACS_BACKEND=none` never opens a real workspace, so a real backend never
finds one either — every `acs start` past the first behaves this way
under it. With no harness session ID on record yet for the agent type —
the first session never got as far as its own first hook — `acs start`
starts a wholly new session in the gone one's place instead, and says why
on stderr rather than resuming nothing or refusing over a session it
cannot back up:

```
acs start: note: coordinator's live session (none:1) has no harness session ID on record to resume; starting a new one instead
```

If the harness itself has no way to resume the recorded session ID, `acs
start` refuses that instead of silently starting a fresh session in its
place, and names `--force-new` as the way past it.

`--force-new` skips all of this — the live check, the workspace check,
the resume — and starts a session regardless, for one that hangs. `acs
start` also refuses a task-scope agent type — there is no task to own:

```
$ acs -C /tmp/demo start developer
acs start: "developer" is not a project-scope agent type (known: coordinator)
```

The session starts in the project root, named `acs-<project>-<type>`,
with `ACS_AGENT` and `ACS_BOARD` in its environment — no `ACS_TASK`,
since a project session works on no one task. Its first message is
always the same, `Start: read the board.`: the composed prompt already
says, in its own "At the start of a session" section, what to do from
there. See [Starting the coordinator](agents.md#starting-the-coordinator).
