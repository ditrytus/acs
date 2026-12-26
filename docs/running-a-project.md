# Running a project

This chapter follows a project through a day: who does what, how the
board tells a human where to look, and how an outside event such as a
pull request merging reaches it.

## Roles

The example profile, `examples/personal/profile.yaml`, declares two
agent types: `coordinator`, project-scope, and `developer`, task-scope.
A richer profile can add more agent types the same way. An architect
can plan work across the whole project, also project-scope. A deployer
can install a change once it is accepted, task-scope but with
`cwd: root`, so its session always reaches the project's own board and
profile, not one task's worktree.

See [Agent scope](profile-reference.md#agent-scope) and
[Where a session works](profile-reference.md#where-a-session-works) for
the fields that make each kind of role work the way it does. The engine
gives no role a meaning beyond those fields: a project's own profile
decides which roles it needs, and what each one owns.

A **task-scope** agent type, such as `developer`, is a session the
coordinator starts, or wakes, per task: it works one task, hands it on,
and its session ends or waits for the next one. A **project-scope**
type, such as `coordinator` or an architect, keeps one running session
for the whole project instead.

## The board

`acs render` — run automatically after most commands that change the
log — writes `BOARD.md`: a header with the project's name and task
count, a "Needs you" section, one section per status category, and a
list of recent events. A human reads `BOARD.md` directly; it is never
edited by hand.

"Needs you" is the section a human actually acts on: one block per task
whose current status a human owns, with that status's `needs:` line, an
excerpt of the task (its body or its last note), and every transition
open to a human as a command ready to copy and run:

```
### T-2 Fix the login bug
`review` since 2026-09-18 12:00Z

Review the PR and merge it. Then accept the task, or send it back with a note.

> PR https://example.com/acs/pull/1

- review-to-done: `acs move T-2 done`
- review-to-in-progress: `acs move T-2 in-progress --note "..."`
```

Below the per-task blocks, "Needs you" also lists "Failed moves" (a move that a
trigger fired and whose action failed, with the action's output, until the move
is made), questions that wait for
an answer (from `acs ask`) and open assumptions (from `acs assume`), each
with the command that clears it, and an "Unwatched" line for any agent
type with `watch: true` and no live `acs wait` right now — see
[Watching](agents.md#watching). A task that asked keeps its status, so a task of
a human status can be in both lists. While the
[saved state](durability.md#the-saved-state) is switched off, "Needs you" has
a "Saved state" line that says so and what to do.

## `acs wait`

The coordinator is the one session that must always be watching. It runs
`acs wait` in the background: the command blocks until the log has a
**waking** event from a different actor, prints every event since it
last ran, then returns, so no session has to poll.
`acs wait --poll DURATION` also runs an `acs poll` pass at that
interval while it waits, so a trigger firing (below) ends the wait
too. While a [relay](command-reference.md#acs-relay) runs for the board,
the relay runs the pass and the wait runs none; its moves end the wait, and
the wait prints the errors in the record of its pass. Every other session can safely end its turn the moment it has
nothing left to do: the coordinator's wait is what wakes the next one.

Not every event needs the coordinator's attention. A wait sleeps
through events that cannot need it, and prints them at the coordinator's
next wake-up instead of ringing the bell for each one on its own. An
event is **waking** when it is one of these, and its actor is not the
caller itself:

- a task moved, by anyone, the system included;
- an item that keeps a task in its status, opened or closed: a question asked,
  answered or withdrawn;
- a wait for another task, started or ended (`task.asked`, `task.answered`);
- a task created;
- an `item.closed` that objects to the item: its outcome needs a note and
  its `restrict` does not name `opener`, such as the rejection of an assumption;
- the first failed attempt to [deliver a pointer](profile-reference.md#route)
  (`item.delivered`). A later failure of the same pointer is quiet. The
  delivery itself needs no step of the coordinator;
- `session.waiting` (a session waits for a human in its own window);
- `session.ended` on a task whose status is active, or with no task at
  all (a project-scope session's own end);
- a `check.ran` or an `action.ran` that failed;
- an `action.ran` of `agent.spawn` whose result is `found`: the action
  found a live session and its wake failed (`wake_error` says why), so the
  coordinator sends that session a pointer itself. A wait skips the
  caller's own events, so `acs move` also prints `wake failed` for its own
  spawns, and `acs answer` says when it could not deliver its pointer;
- a note on a task whose status is active, or is an interrupt, or a task that
  [waits](concepts.md#waiting);
- `session.unwatched`, and every other event with no task at all;
- `session.stopped`, but only if, once `--settle` (below) has passed,
  the task is still in a status the stopped session's own agent type
  owns, and no move or question by that same agent type landed on the
  task after the stop, and the task does not wait. A session that stops right
  after handing its
  task on is quiet: the hand-over's own move already woke the
  coordinator. A session that stops mid-task, with nothing else having
  moved it, stays waking. The end of an interrupted turn is always quiet.

Every other event is quiet: `session.started`, a passed `check.ran` or
`action.ran`, `task.linked`, any other `item.opened`, an `item.closed` that does not
object to the item (an objection is an outcome that needs a note and whose
`restrict` does not name `opener`, such as the rejection of an assumption), a prompt
acknowledgement, an `item.delivered` that is not a first failure,
`task.edited`, and a note on a task in a `todo`, a `done`, or a frozen
non-interrupt status.

Once the first waking event lands, `acs wait` does not return at once:
it keeps reading the log for `--settle DURATION` more (20 seconds by
default), so that a burst of events — the check, the link, the move
and the stopped session a hand-over makes, all within a few seconds —
reaches the coordinator as one wake-up, not several.
`acs wait --settle 0` turns this off, and returns on the first waking
event, the way it always did. With no waking event, 50 events of other
actors, or 30 minutes since the first of them, also end the wait. The
events of the caller, and of its own sessions, do not count: they alone
never end the wait. `acs wait --every-event` drops waking events
altogether and restores the plain rule `acs wait` used before it told
one kind of event from another: the first event of any kind, from a
different actor, ends the wait.

### Stale tasks

A stall is the absence of events, so a wait cannot wake on it by itself.
`acs wait` also ends when a task is **stale**, and prints one line for
each:

```
stale: ACS-12 in in-progress, silent 25m, developer idle since 12:03Z
```

A task is stale when all of these hold:

- its status has an owner that is a task-scope agent type (a task that a
  human owns is never stale);
- its last event is older than the `stale_after` of that agent type (20
  minutes when the profile sets none);
- the last session of that agent type on the task is idle (it stopped),
  ended, gone (its harness process has exited), or there is none.

A session that started and did not stop is at work, however long the
turn takes, so its task is not stale. A tool use that is newer than the
session's last stop counts as activity too: the session is at work, and
its task is not stale (see [Hooks](agents.md#hooks)). So does a tool that
started after the stop and still runs. A call that the harness labels as a
subagent's counts in this way only when the stop recorded no background
work (see [Hooks](agents.md#hooks)). A session that waits for a human
in its window is not stale either: that already wakes the coordinator.

A task is not stale either when the last stop of its idle session
recorded background work or a scheduled prompt (see [Background
work](agents.md#background-work-at-the-end-of-a-turn)). `acs list
--stale` lists such a task apart, after the stale tasks:

```
background: ACS-12 in in-progress, no event for 25m, developer idle since 12:03Z, a background command runs ("make check")
```

Such a task does not end a wait. `acs wait` prints the same line for it
each time the wait ends on events or on a stale task, but not after
`--timeout` or with `--every-event`. Such a task is also not listed as
silent in "Needs you", and has no `stale` or `silent` entry in the
dashboard API. acs sets no time limit on the work or the prompt. The record
of a stop is old after a later turn starts. A session with an old record,
or with work that is not known, counts as one with no work.
`-o yaml`, `-o json`, `-o csv` and `-o mermaid` of `acs list --stale`
hold only the stale tasks.

The dashboard page does not mark a stale task. The API of the dashboard
gives the same tasks: `stale` in `GET /api/tasks`, and `silent` in `GET
/api/needs-you` (see [The dashboard API](dashboard-api.md#get-apineeds-you)).

`acs wait` also loads the profile again after each read of the log, when
a file of it has changed. A profile that does not load, or whose statuses
the log does not agree with, does not end the wait. The wait keeps the last
good profile and prints the reason once on stderr, with one of these
messages:

```
could not reload the project, keeping the last good one: PATH: yaml: unmarshal errors: ...
the reloaded profile does not agree with the log, keeping the last good one: the log does not agree with the profile: task T-1 is in status "review", which workflow w does not have
```

`acs wait` computes the moment that the first task can turn stale and
wakes then. It reports a task once for each silence: a task is reported
again only after it gets a newer event and goes silent again.
Each agent type keeps its own record of the stale tasks that its waits
reported. Only a human can run `acs wait --reset-cursor`, and it clears the
record of the type `human`, so the next wait of a human reports every stale
task again. It does not clear the record of the coordinator, and no command
does: the coordinator's wait reports a stale task again only after the task
gets a newer event and goes silent again. `acs wait --every-event` does not report stale tasks.
Staleness is an observation: the log records nothing about it. Look at
the session (its last turn, its window) before you wake it again or
report the task. `acs list --stale` lists the tasks that are stale now,
with the same line for each. Its table then lists the `background:` tasks.

## Triggers

A transition can fire on an outside event instead of an actor choosing
to do it. The event is a **trigger**: a probe script the profile names
under `triggers:`, that exits 0 when the event happened, 1 when it has
not (yet), and any other code, or a probe that runs past its 30-second
limit, as an error. A trigger's name is a label only — the engine gives
it no meaning beyond running its probe.

The example profile's two triggers read GitHub, through the `gh` CLI, on
the task's own `pr` link (`acs link ID pr URL`):

```yaml
triggers:
  pr-merged:        {probe: triggers/github-pr-merged.sh}
  review-submitted: {probe: triggers/github-review-submitted.sh}

# in workflows.delivery.transitions:
accept-on-merge:     {from: review, to: done,        restrict: human, on: pr-merged,        order: 1}
send-back-on-review: {from: review, to: in-progress, restrict: human, on: review-submitted,  order: 2}
```

`triggers/github-pr-merged.sh` reads the task's `ACS_LINK_PR` variable,
asks `gh pr view` for the pull request's state, and prints the merge
commit and exits 0 once GitHub reports it merged and the default branch
of the repository contains that commit; with no `pr` link, it exits 1. A
pull request that merged onto a branch that is not in the default branch,
a stacked pull request whose base has not merged yet, exits 2: `acs poll`
reports an error on each pass and moves nothing, until the default branch
contains the commit. `triggers/github-review-submitted.sh` reads the same link, and
exits 0 once a review or a top-level comment lands after
`ACS_STATUS_SINCE` while the pull request is still open, with the pull
request's own URL as its evidence. `acs poll` runs both transitions'
probes, in `order:` (the lower number first), and moves the task on
whichever one exits 0 first, as the actor `system`, recording the
evidence with the move. Every engine rule still applies: a validator
that refuses the move leaves the task where it was, and the next poll
tries again. A task whose status changed after the pass started is not
moved. The pass prints a `not moved` line for it, and the next poll runs
the probes of its new status.

[`acs relay`](command-reference.md#acs-relay), which `acs up` starts, runs
the pass with no agent, so a task moves with no coordinator too. While no
relay runs, the pass runs only when a wait polls or when you run `acs poll`.

To see that polling works, run `acs poll --last`. It shows when the last
pass started and ended, which command ran it, how many probes ran, and
what the pass moved, which moves wait for room or for an item or were not made, and what failed. A last pass that ended longer ago
than the interval of the relay, or of the wait with no relay, means that nothing polls now. See
[`acs poll`](command-reference.md#acs-poll).

The engine knows no forge. A trigger on a CI run, a file appearing, or a
different forge entirely is a different script and one line in
`triggers:` — no change to the engine.

## Merging a pull request

`examples/personal/` has the scripts of a `merge` move for a workflow whose
status `human-review` is where the human reviews a pull request. The
example profile does not declare the move, because its `delivery` workflow
has no such status. A profile that has one copies these files beside its
profile, and then adds the YAML below:

- `actions/pr-merge-when-green.sh`, `actions/pr-merge-again.sh` and
  `actions/pr-merge-cancel.sh`;
- `triggers/github-merge-behind.sh`, the probe of the trigger
  `merge-behind`;
- `lib/pr-merge.sh`, and `lib/gh-out.sh` that the scripts need, with
  `gh` and `jq` on the path;
- `actions/pr-merge.test.sh`, the test of the scripts; run it with
  `sh actions/pr-merge.test.sh`.

```yaml
actions:
  pr-merge-when-green: {run: actions/pr-merge-when-green.sh}
  pr-merge-again: {run: actions/pr-merge-again.sh}
  pr-merge-cancel: {run: actions/pr-merge-cancel.sh}
triggers:
  merge-behind: {probe: triggers/github-merge-behind.sh}

# in the transitions of the status human-review:
merge: {from: human-review, to: human-review, restrict: human, actions: [pr-merge-when-green]}
merge-again: {from: human-review, to: human-review, on: merge-behind, order: 7, actions: [pr-merge-again]}
```

The `merge` move keeps the task in `human-review` (a transition can leave
the status as it is: see [Transitions](concepts.md#transitions)). Its action
updates the branch of the task's pull request from its base, by rebase when
the repository allows it, marks a draft pull request ready, and turns on the
auto-merge of GitHub, so GitHub merges the pull request when its required
checks pass. It refuses a pull request that has a conflict, a pull request
whose base is not the default branch, and a repository that allows no
auto-merge. The task leaves `human-review` when the trigger `pr-merged`
fires.

Where the base asks for an up-to-date branch, the base can move before the
merge. The probe `github-merge-behind.sh` then fires, and `merge-again`
updates the branch once more. The `merge` move counts as the first update.
After the third, the board stops, records an assumption on the task that asks
the human, and leaves auto-merge on. The label `merge-updates` names the
pull request and its number of updates.

`pr-merge-cancel.sh` turns auto-merge off. Put it first in the `actions` of
each other transition from `human-review` that does not go to `done`, so that
GitHub does not merge a commit pushed after the task left the human. The
profile also needs the triggers `pr-merged` (its probe is
`triggers/github-pr-merged.sh`), and, for a task that returns when a check
fails, a trigger such as `checks-red`; this repository has no probe for it.

## A merged base

When the pull request of a base task is merged, the pull request of each
[stacked](concepts.md#tasks) task can need work: its branch can still sit on
the old base. The coordinator points the stacked tasks that its profile's
status note for a finished task names, with the words of that note.

## Actions

A transition's own `actions:` list can also run a script the profile
declares under `actions:`, next to a built-in name such as
`branch.create`. This is for a side effect no built-in action does —
pushing the task's status to an issue tracker, labeling a pull request,
posting a comment — that prose would otherwise ask a session to
remember by hand.

The example profile declares one, `tracker-push`, and runs it on
`hand-over`, the move from `in-progress` to `review`:

```yaml
actions:
  tracker-push: {run: actions/tracker-push.sh}

# in workflows.delivery.transitions:
hand-over: {from: in-progress, to: review, restrict: developer, actions: [tracker-push]}
```

`actions/tracker-push.sh` reads `ACS_TASK` and `ACS_TO`, the transition's
target status, and prints what it would push. A real integration would
call the tracker's own API there instead. Exit 0 succeeds; any other
exit code refuses the move, the same as a failed built-in action, with
the exit code and the tail of the script's output in the `action.ran`
event that records it. Idempotence is the script's own duty: a move an
action refused before must be safe to try again, so a real tracker push
should check what is already there before it writes.

## Multiple repositories

A project's own board can carry work across more than one repository — a
web application, an infrastructure repository, and a library it depends
on, for example. `acs.yaml` maps each one under `repos:`:

```yaml
workdir: ~/src/web
repos:
  infra:
    workdir: ~/src/infra
  lib:
    workdir: ~/src/lib
    worktrees: ~/src/lib-worktrees
```

A task with no `repo` label works in the project's own default,
`~/src/web` above — a task in the web application needs no label at all.
A task in the infrastructure repository gets one at creation:

```
acs create --title "Add the new queue" --type feature --label repo=infra
```

From there, `acs` treats that task the same as any other: `branch.create`
and `worktree.create` make its branch and its worktree in
`~/src/infra`, not `~/src/web`; a `check:` validator on its transitions
runs in that worktree; and its session, `cwd: task` by default, starts
there too. `acs show ID` names the resolved repository in its header.

A `repo` label that names no entry — a typo, or a repository the project
does not map yet — refuses the move, naming the label and the entries
`acs.yaml` does know, so the mistake shows at the move that needs the
repository, not later as a session lost in the wrong directory.

## Adoption

`acs` carries its own version, set at build time (see
[`acs version`](command-reference.md#acs-version)). A project records the
version it adopted, as a fact on its own board. `acs init` records the
version of the binary that made the project. `acs adopt [VERSION]`
(see [`acs adopt`](command-reference.md#acs-adopt)) records a different
version, default the running binary's own. Only an actor named in the
profile's own `project.adopt.restrict` list can run it, a human by
default (see [Project](profile-reference.md#project)). A human not on
the list can run it too, and the log records that as an override.

When the running binary's version is not the version a project adopted,
the first `acs` command of an agent's session prints one line to
standard error, ending with who adopts, from that same restrict list:

```
acs is v0.5.0; this project adopted v0.4.1. Read the entries added to docs/changelog/ since v0.4.1. Only human adopts; if that is not you, do nothing.
```

If the adoption of a project was recorded before the changelog folder
started (2026-12-01 14:56 UTC), the line names `docs/changelog/` and
`docs/CHANGELOG.md`, because the older entries are in `docs/CHANGELOG.md`.
The notice reads the time of the adoption, not the date of the version: if
a project adopts an old version after that time, the line names only
`docs/changelog/`.

It prints this line once for that session, never again, and never for
`acs version`, `acs adopt` or `acs hook`. `acs check` prints the same
warning every time it runs, since a human at a terminal has no session of
its own to remember. A project with no adopted version at all — one made
before this feature existed, that has also never run `acs adopt` — gets
no notice: there is nothing to compare.

The coordinator reacts to this notice too. Once it sees one, it points the
architect at it, and the architect makes an ops task, "adopt acs VERSION",
whose body is the changelog entries from the old version to the new one, and
releases it. [The changelog README](changelog/README.md) says how to list
them. A profile with no architect agent type has the coordinator make and
propose the task itself. Once the task is done, its deployer runs
`acs adopt`.

## Fixtures and a development build

`acs` also carries a build kind, `acs version`'s second line: `dev` for
`make build`, `go build`, or `go run`, `release` for `make install`. A
shell keeps whatever `ACS_BOARD` a developer's worktree inherits from it,
so a development build run by hand can reach a real project by accident.
A development build refuses every command that would write to the log,
unless the project's own `acs.yaml` carries `fixture: true`, or
`ACS_ALLOW_LIVE_BOARD=1` is set for that one command (see
[Troubleshooting](troubleshooting.md#the-log-itself)). The same rule
applies to `acs checkpoint`, `acs restore` and `acs repair`, which change
the checkpoint ref, the remote or the log file. The cleanup of stale
records by [`acs check`](command-reference.md#acs-check) follows the same
guard; another command that reads one stale wait record still deletes it.
Reading — `acs show`, `acs list`, and the rest — is unaffected. A release
build ignores all of it.

`acs init` from a development build writes `fixture: true` into a fresh
`acs.yaml` by default, so a scratch project a developer makes to try
something out is never mistaken for a real one; `acs init --live` skips
this, for a project that is not a fixture. `--live` only changes what
gets written: the init itself is still a write, so it also needs
`ACS_ALLOW_LIVE_BOARD=1` to go through, the same as any other command
against a project with no `fixture: true`. A release build's `acs init`
never writes the field, and ignores `--live`.

`acs check` warns when a project's own `acs.yaml` carries `fixture: true`
but its checkpoint ref already exists on the configured remote: a
fixture is not meant to be pushed, but the flag does not stop a push:
`acs checkpoint`, and the automatic checkpoint after a change, push the
checkpoint of a fixture to its remote (`origin`, or the `remote` of
`acs.yaml`) as they do for any project. So the
warning means either a real project was marked by mistake, or a fixture
kept the flag after it was pushed. Remove the line. A
fixture that has an `origin` and must stay local sets `checkpoint: local`
or `checkpoint: off` in its `acs.yaml`.

## The daily flow of a human

A human's day with ACS is mostly reading `BOARD.md` and running the
commands "Needs you" already wrote out:

1. Open the board. "Needs you" is the only section that asks for
   attention; everything under it is a task, a question or an
   assumption with a ready command.
2. Answer a question with `acs answer ID TEXT`, or acknowledge an
   assumption with `acs ack ID`.
3. Move a task with the command the board printed — accept it, send it
   back with `--note`, or do whatever else that status's transitions
   allow.
4. If "Unwatched" names an agent type, wake it, or start its session
   again: nothing else reacts to new events on its own while its wait is
   down.
5. After a restart: open cmux, then run `acs up`, or let
   [cmux run it at its start](dashboard-app.md#cmux-starts-the-dashboard).
   `acs up` brings back the
   project's own sessions, the dashboard, the relay, and the trace exporter
   when an endpoint is set. For each task, it brings back only the session of the
   agent type that owns the task now. A different session of the task comes
   back when the task moves to its agent type. `acs up --all` brings back
   every session that acs did not close. A session that comes back and
   whose process died is resumed in a new window at the same place, with
   the same conversation. Such a session gets a message when it has work
   now; an idle one gets none. A session that runs is left alone, so a second `acs up`
   changes nothing. See [After a restart of
   cmux](troubleshooting.md#after-a-restart-of-cmux) and [`acs
   up`](command-reference.md#acs-up).

A human can also do any transition, even one whose profile does not
name `human`: the `restrict` rule always lets a human through. `acs`
records this as an override, so the board and the log both show that a
person, not the role the profile expected, made that particular move.

## Sending traces to a backend

`acs otel` sends every task as an OpenTelemetry trace to any OTLP/HTTP
endpoint: a collector, Jaeger, Tempo, or a hosted backend. To point a
project at one, set the endpoint, and the headers if the backend needs
them, in the shell that runs `acs up`:

```
export OTEL_EXPORTER_OTLP_ENDPOINT=https://otlp.example.com
export OTEL_EXPORTER_OTLP_HEADERS='authorization=Bearer ...'
```

or name the endpoint in `acs.yaml`. The environment wins over the file, and
the file holds no header, so a project carries no secret:

```yaml
otel:
  endpoint: https://otlp.example.com
```

To see a task live, event by event, add `logs: true` under `otel:` (or run
`acs otel --logs`): every event is then also an OTLP log record in the trace
of its task.

Then `acs up` runs `acs otel` in the tab `otel` of the project workspace.
To send the history of the project once, run `acs otel --replay --once`;
the IDs are the same each time, so a backend merges the spans. See
[`acs otel`](command-reference.md#acs-otel) and [Traces](concepts.md#traces).
