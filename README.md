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
- `acs edit` changes the title, the body or the blockers of a task while its status has the `todo` category. The log keeps each version.
- A task has a `priority` field, a number where 1 is first. Set it with `acs create --priority N` or `acs edit --priority N`. `acs list`, `acs show` and the board show it, and the `To do` table on the board sorts by it. A task with no priority sorts last.
- Interrupts: `acs ask` moves a task to wait for a decision or for a different task. `acs answer` returns the task to its previous status.
- Assumptions: `acs assume` records a default that an actor took instead of asking. `acs ack` marks it as reviewed.
- The board, and checkpoints with restore.
- `acs prompt`: it prints a role's composed prompt, built along a profile's extends chain from the built-in root down.
- `acs spawn`: it starts, or finds, the session that owns the current status of a task. It records a session.spawned event for each session it starts.
- Actions: `branch.create`, `worktree.create`, `worktree.remove`, `agents.close` and `agent.spawn`. The first two give a task its workdir and its branch. The next two remove them and close the task's sessions. The last one starts, or finds, the session that owns the status the task moves into.
- Triggers: `acs poll` runs the probe of each `on:` transition, and moves a task when one probe exits 0. `acs link` records an outside reference of a task, such as its pull request.
- Profile inheritance: `extends: NAME`, one merge rule, `acs profile show [--merged] [--origin]`, and `acs check` across many projects at the same time.

A profile can also contain a resource interrupt (for leases), and the actions `pr.create` and `pr.merge`. The engine parses these fields, but it does not do them at this time. If a transition uses one of them, `acs` stops with the message "not implemented yet". The engine does not skip a rule without a message. A human can use `--force` to do the transition.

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
- A human can do each declared transition that has no `on:`. If the `restrict` list of the transition does not name `human`, the event records an override. A transition with `on:` fires only by its trigger, through `acs poll` — see Triggers, below.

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

A match is an event with a sequence number more than SEQ, from an actor that is not the caller. An event from the actor `system` is always a match. Without `--after`, SEQ comes from the stored cursor of the agent type of the caller. With no stored cursor, SEQ is the last sequence number in the log when the command starts.

`acs wait` stores this cursor itself. A sequence number in the memory of the caller is not necessary. It keeps one cursor for each agent type of each project, in a file in `prompts/cursors` in the project root.

Each time `acs wait` stops, it stores the last sequence number that it saw as the new cursor: after a match, after a timeout, and after a run with `--after`. Thus a subsequent plain `acs wait` of the same agent type continues from that point, in a new session too. `--after SEQ` overrides the cursor for that one run only.

If the log has a match when `acs wait` starts, it stops immediately.

On a match, `acs wait` prints each event with a sequence number more than SEQ, in the format of `acs log`. This list can include events from the caller. Then it prints one more line: `next: acs wait`, plus `--poll` or `--timeout` when the command used them. The exit code is 0.

With `--timeout`, if no match comes before the time ends, `acs wait` prints only the `next:` line: `next: acs wait`, plus `--poll` or `--timeout` when the command used them. The exit code is 3. Without `--timeout`, `acs wait` waits with no limit.

`acs wait` reads the log. It does not write to it. It refuses a root with no log, like the other commands.

With `--poll DURATION`, `acs wait` also makes one run of `acs poll` at that interval, while it waits. The minimum value is 30 seconds. A move that a run makes is an event of the actor `system`. Thus, it ends the wait like a match from a different actor. A run with an error does not end the wait. The same error can come from many runs. `acs wait` prints it to stderr one time only.

While it runs inside a harness session, `acs wait` records itself: a file under `prompts/waits` in the project root, named after the session, with the project, the session, the process ID and the start time. It removes the file when it stops. A record whose process no longer runs counts as absent. This is how a Stop hook (below) tells whether a watching session still has a wait armed. Outside a harness session, `acs wait` records nothing.

Two waits of the same agent type cannot operate at the same time. The two waits read and write the same cursor. Thus `acs wait` refuses the second one, and the refusal names the session of the first one, from its wait record.

`acs wait --cursor` prints the stored cursor of the agent type of the caller and how many events follow it, then stops. With no stored cursor, it prints `no cursor`.

`acs wait --reset-cursor` clears the stored cursor of the agent type of the caller. `acs wait --reset-cursor=N` sets it to N. Only a human can do this.

## acs edit

`acs edit ID [--title T] [--body B | --body-file F] [--blocked-by IDS | --add-blocker ID | --remove-blocker ID] [--priority N]` changes the title, the body, the blockers or the priority of a task. Give one flag as a minimum. `--blocked-by` replaces the blocker list. An empty value clears it. `--add-blocker` and `--remove-blocker` change the list, and you can give each flag more than one time. Do not give `--blocked-by` together with `--add-blocker` or `--remove-blocker`.

`--priority N` sets the priority. N must be 1 or more. `--priority none` clears it.

`acs edit` works only while the status of the task has the `todo` category, and only for the owner of that status, or for a human. An edit by a human records an override. A different actor gets a refusal that names the owner. A different status category gets this refusal: "a started task is not edited; write a scope change: note or create a follow-up."

The priority is different from the other fields. It can change in a status that is not done. It can be important while a task is active too.

`acs edit` examines a new blocker list the same as at task creation. Each blocker must name a task. A task cannot be its own blocker. A chain of blockers cannot return to the task.

`acs edit` records a `task.edited` event with the old and the new value of each field it changed. A change to the title, the body or the blockers is a content event. Thus it makes an earlier approval stale, the same as a note from a different actor. A priority change alone is not a content event, so it does not make an approval stale.

`acs show` prints the current title, body, blockers and priority of the task. Its history line for an edit names only the changed fields. `acs show --history-full` also prints the old and the new value of each one. It also prints the full old body.

Before `acs edit` had a `--priority` flag, an architect wrote the priority as a note, `priority: N`. For a task with no priority field, `acs` reads the latest such note as the priority. When a field or an edit sets the priority, a note like this has no effect after that.

## Assumptions

`acs assume ID TEXT` records a default: an actor took it, and wrote why. It follows the "every question carries a default" rule. Each actor that can record a note on a task can also record an assumption on it. An assumption on the task does not make an approval stale.

`acs ack ID [SEQ...]` records that a human read an assumption. With no SEQ, it acknowledges each open assumption of the task. Only a human can acknowledge.

The board lists each open assumption in its "Needs you" section, in a list named "Assumptions", after the questions: the task, the actor, the text, and the `acs ack` command that clears it. An assumption of a task that is done stays on the list until a human acknowledges it.

## Output formats

`acs show ID -o FORMAT` prints one task. FORMAT is `text` (the default), `yaml` or `json`. `acs list -o FORMAT [--full] [--all]` prints all tasks. FORMAT is `table` (the default), `yaml`, `json`, `csv` or `mermaid`. An unknown FORMAT is an error, and it lists the known formats.

`text` and `table` are the formats of today. Their output does not change, with no terminal and no flags. See "`acs show` for a human", below, for `acs show`'s color and sections.

`--full` adds a task's body and history to `yaml` and `json` in `acs list`. Without `--full`, `acs list` leaves them out.

`yaml` and `json` print the same view of a task, with the same field names in both. Use `-o json` in a script. Do not parse the text output. The fields, in lower_snake_case:

- `id`, `title`, `type`, `workflow`, `status`: the task's own values.
- `category`, `owner`: from the status, in the profile.
- `priority`: the task's priority, a number where 1 is first, or left out if it has none.
- `since`: when the status began, in RFC 3339.
- `workdir`, `branch`: from the `worktree.create` and `branch.create` actions, when the task has them.
- `blocked_by`: the task IDs that this task names as its blockers.
- `blocks`: the task IDs that name this task as a blocker.
- `waits_for`: the blockers that are not done yet, plus the task that an `ask --blocked-by` interrupt names.
- `last_note`: the last note on the task.
- `links`: the outside references of the task, by kind, from `acs link`.
- `sessions`: one entry for each session on the task, folded from its `session.*` events, matched with `acs spawn`'s own record of the session by agent type. Each entry has `agent`, `session_id`, `name`, `backend`, `ref`, `started`, `state` (`spawned`, `started`, `waiting`, `stopped`, `ended` or `closed`), `state_since` and `message`. `session_id`, `started` and `message` are empty until a hook fires; `name`, `backend` and `ref` are empty where the task has no spawn record; `state` is `spawned` for a spawn record with no hook event yet, and `closed` once `agents.close` closes it.
- `transitions`: the transitions open from the task's current status, for the caller. Each entry has `name` (empty for the synthetic ask/answer options, which are not a profile-declared transition), `verb`, `to`, `restrict`, `on`, `blocked` (the reasons that stop the caller now) and `info` (a check or an action that runs at the time of the move).
- `body`: the task's own text.
- `history`: one entry for each event on the task. Each entry has `sequence`, `time`, `actor`, `type` and `summary`, the same line that the text format prints.

`acs list -o csv` prints one row for each task, with a header row: `id`, `priority`, `title`, `type`, `workflow`, `status`, `category`, `owner`, `since`, `blockers`. `priority` is `none` for a task with no priority. `blockers` lists the task's blocked-by IDs, separated by a space, because a comma already separates the columns.

`acs show --history-full` also expands each `history` entry's `summary` field in `yaml` and `json`, the same as it does in text.

`acs list -o mermaid` prints a Mermaid flowchart of what blocks what. Each task is one node, in the shape `ID: TITLE (STATUS)`, with the title cut to 40 characters. The node color shows the status category of the task. An arrow points from a blocker to the task that it blocks. A task in a task-kind interrupt (`ask --blocked-by`) gets a dotted arrow from the task that it waits for.

By default, the diagram does not show a task with the category `done`. It keeps a done task only when that task continues to block a task that is not done. This stops an arrow that points at nothing. `--all` shows each task with the category `done` too.

The command sorts the nodes and the arrows by task ID. The output is thus the same each time you run it. Paste it into a Markdown viewer that renders Mermaid, or into the wiki.

## `acs show` for a human

`acs show`'s text output has seven sections, in this default order: `header`, `sessions`, `links`, `body`, `notes`, `transitions` and `history`. `links` prints the outside references of the task, by kind, from `acs link`.

`--sections LIST` picks which sections `acs show` prints, and in which order. `--sections header,transitions` prints only those two sections, in that order. `--sections -history` removes one section from the default list, and keeps the remaining sections in their default order. Do not mix the two styles in one `--sections` value. An unknown section name is an error that lists the known ones.

`-o yaml|json` also uses `--sections`. It then keeps only the fields of the chosen sections. Without `--sections`, `-o yaml|json` prints the full view, the same as before. `-o yaml|json` does not color its output.

`acs show` colors its text output, and only when that output is a terminal. A pipe or a script sees plain text, the same as always. `--color auto|always|never` picks the mode. The default is `auto`.

`NO_COLOR` turns color off. Each value has the same effect. A `--color` flag selects the mode, not `NO_COLOR`. See https://no-color.org for more on it.

The palette:

- The status of a task: one color for each category (`todo`, `active`, `frozen` or `done`).
- A transition you can do at this time: one color. A transition that stops you at this time: a different color, with the cause in that same color.
- The `transitions` and `history` headings: bold text.
- The ID of a task, and each blocked-by ID: a third color.
- The history: dim text.

The color adds emphasis only. The words do not change.

`~/.config/acs/config.yaml` holds the display defaults of a human. It is not part of a project:

```yaml
show:
  sections: [header, transitions, body]
  color: always
```

`acs show` reads this file only when its own output is a terminal. Thus, this file has no effect on the output that an agent reads. A `--sections` or `--color` flag selects the mode, not the file.

## Filters

`acs list --where KEY=VALUE` keeps only the tasks where KEY has VALUE. `--where KEY!=VALUE` keeps the tasks where it does not. `--where KEY~TEXT` keeps the tasks where KEY contains TEXT. A comma in VALUE gives an OR. `--where status=draft,proposed` keeps a task with status draft or with status proposed. Give `--where` more than one time to AND the filters.

`--status VALUE`, `--owner VALUE` and `--type VALUE` do the same as `--where status=VALUE`, `--where owner=VALUE` and `--where type=VALUE`.

The keys are fields of the output formats above, in lower_snake_case:

- `id`, `title`, `type`, `workflow`, `status`, `category`, `owner`: one value. `=` and `!=` match the full value. `~` matches part of it.
- `priority`: the same as `id` and the others above, on the priority of the task as text: `--where priority=1` keeps priority 1, and `--where priority=none` keeps a task with no priority.
- `blocked_by`, `blocks`, `waits_for`: a list of task IDs. `=` and `~` match when one ID in the list matches. `!=` matches when no ID in the list matches.
- `has_link`: the kinds of the task's links, from `acs link`. `=` and `~` match when one kind in the list matches (`--where has_link=pr` keeps a task with a `pr` link). `!=` matches when no kind matches.
- `open_blockers=true` or `open_blockers=false`: `open_blockers=true` when the task has a blocker, from `blocked_by`, that is not done. Use only `=` and `!=` with it.

An unknown key is an error, and it lists the known keys. The filter operates before the format, so it acts the same with `table`, `yaml`, `json`, `csv` and `mermaid`. An empty result is an empty list in `yaml`, `json` and `csv` (the header row only), `no tasks match` in `table`, and `flowchart LR` alone in `mermaid`. The exit code is 0 for every format.

## Triggers

A transition can fire `on:` an external event, as an alternative to `restrict:`. The event is a **trigger**: a probe script that the profile names. A trigger name is only a label: the engine does not interpret it. The engine only runs the probe of the trigger, and examines the exit code.

A profile names its triggers in a `triggers:` section, at the top level:

```yaml
triggers:
  pr-merged:        {probe: triggers/github-pr-merged.sh}
  review-submitted: {probe: triggers/github-review-submitted.sh}
```

`probe` is a path, relative to the profile file. A transition names a trigger with `on:`. An example is `accept-on-merge: {from: review, to: done, on: pr-merged}`. `on:` must name a declared trigger. The probe file of that trigger must be there too. If not, this is a profile error. A `restrict:` value is not necessary on a transition with `on:`, because `acs move` never uses that transition, whatever `restrict:` says. Only `acs poll` does, when the trigger's probe finds it correct.

`acs poll` makes one run on all tasks. For each task, it finds the transitions from the current status of the task that have `on:`. It examines them in priority order — the lowest `order:` first, then the name (see "Transitions" below) — and runs their probes until one exits 0:

- Exit 0: the trigger fired. The first line of stdout is the evidence. `acs poll` moves the task, as the actor `system`. It records the trigger and the evidence with the move.
- Exit 1: the event did not occur. `acs poll` tries the next transition, if there is one.
- Each other exit code, or a probe that runs longer than its time limit of 30 seconds, is an error. `acs poll` prints it to stderr and moves nothing. The next run tries again.

Validators and limits apply to a move from a trigger like to a move from a different cause. If one validator refuses the move, `acs poll` writes nothing. The next run tries again. If the status of the task changes while a probe runs, `acs poll` also writes nothing for that task in this run.

A probe runs with `sh`, in the project root, with this environment:

| Variable | Value |
|---|---|
| `ACS_TASK` | the task ID |
| `ACS_BOARD` | the project root |
| `ACS_STATUS` | the current status of the task |
| `ACS_STATUS_SINCE` | the time the task entered that status, in RFC 3339 |
| `ACS_LINK_<KIND>` | one for each link of the task, with `<KIND>` in capital letters |

`acs link ID KIND URL` records an external reference of a task, for example its pull request. An example is `acs link ACS-34 pr https://github.com/example/repo/pull/1`. `KIND` is a free lower-case word. It is only a label: the engine does not interpret it. A probe reads it from its own `ACS_LINK_<KIND>` variable. A link that comes after an earlier link of the same kind replaces it. `acs show` and the board show the links of a task. A link does not make an approval stale.

`examples/personal/triggers/github-pr-merged.sh` and `github-review-submitted.sh` are example probes. They use the `gh` CLI and the `pr` link of a task. The first exits 0 when GitHub reports the pull request as merged, with the merge commit as the evidence. The second exits 0 when GitHub reports a new review, or a new top-level comment, after `ACS_STATUS_SINCE`, while the pull request stays open. Its evidence is the URL of the pull request. With no `pr` link, the two probes exit 1. All knowledge of GitHub is in these two scripts. The engine names no forge.

## Profiles

See `examples/personal/profile.yaml` for a small profile. See `internal/profile/testdata/full.yaml` for each field that the schema knows.

Each status has a category: `todo`, `active`, `frozen` or `done`. The board groups tasks by category, so that it can show each profile without knowledge of its status names.

A status can set `needs:`, one line of text that tells the human what to do. A status can also set `excerpt:`, `body` or `note`. The board uses these two fields in its "Needs you" section, for each status that a human owns.

With `excerpt: body`, the board shows the first paragraph of the current body of the task, cut to eight lines. With `excerpt: note`, the board shows the last note. With no `excerpt:` field, the board shows the last note too.

### Transitions

`transitions:` is a map from a name to a transition, for example:

```yaml
transitions:
  accept: {from: review, to: accepted, restrict: human}
```

A name is lower case, digits and hyphens. Two transitions with the same `from`, `to` and `on` (both empty counts as one value) are a profile error. A `from`/`to` pair can have more than one transition between them, as long as their `on:` differs: for example, a human-restricted `accept` next to an `accept-on-merge` that fires `on: pr-merged`.

`acs move ID STATUS` names a target status, not a transition. It picks among the transitions from the current status to `STATUS` that have no `on:`. A triggered transition never does this move, whatever its `restrict:` says. With none of them, `acs move` refuses, and names the transition and the trigger that does move a task there instead. With one, it uses it. With more than one, it uses the first, by name, whose `restrict:` admits the actor. If none does, the refusal is the first one's.

A triggered transition fires only through `acs poll`, when its trigger's probe finds it correct. `acs poll` names the transition whose probe fired, so the engine uses that same one, even when a different transition shares its `from` and `to`.

A transition with `on:` can set `order: N`, a whole number. Among the transitions with `on:` from one status whose probes are correct at the same poll, the lowest `order:` wins, then the name. With no `order:`, a transition's number is 100.

The name shows up in each place the transition matters: on the `task.moved` event, in `acs show`'s list of the moves you can do, in a refusal ("only human can do accept (move to accepted); you are developer"), on the board's "Needs you" commands ("accept: `acs move ACS-7 accepted`"), and on the edges of `acs workflow`'s diagram.

`transitions:` also accepts a list, with no names, as it did before names existed. This deprecated form is still read for one release. Each transition gets a generated name, `<from>-to-<to>` (`<from>-to-<to>-on-<on>` if it has an `on:`), and its position in the list (1 first) as its `order:`. A profile that relied on "the first one listed wins" keeps working the same way.

`acs check` prints one warning for each workflow that still uses the list. The warning names `acs profile migrate FILE`, which rewrites the file in place: the map form, with the same generated names. A comment above the `transitions:` line is kept. A comment attached to one transition inside the list is not kept, and `acs profile migrate` reports each workflow where this happened.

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

A `check` validator names a shell command, for example `check: make check`. `acs move` runs the command through `sh -c`. The command gets the environment of the caller. It also gets the same environment as the probe of a trigger, above: `ACS_TASK`, `ACS_BOARD`, `ACS_STATUS`, `ACS_STATUS_SINCE`, and one `ACS_LINK_<KIND>` for each link of the task.

The first word of the command can name a file. `acs` resolves it against the directory of the profile file, the same procedure as a probe path. If that file is there, `acs` runs it. If not, `acs` runs the command as a shell command, as before, for example `make check`. `acs` finds the directory for the command in this order:

- the workdir of the task, when `worktree.create` makes it.
- the directory of the caller, when it is a git worktree of the same repository as the workdir of the project.
- the workdir of the project, or the project root when the project names no workdir.

The time limit is 10 minutes. If the command does not stop before the limit, `acs` kills the full process group. The exit code of the command is then not 0. `acs move` does not hold the log lock while a check runs. Thus, a long check does not stop other agents.

Each run of a check adds a `check.ran` event to the log, with the exit code of the command. If the exit code is not 0, `acs move` refuses the move, and shows the exit code and the tail of the output: the last 20 lines, 2 KB at most. Checks run in list order. If a check has an exit code that is not 0, subsequent checks in the list do not run. A human with `--force` skips checks, like the other validators.

`acs show` cannot know the result of a check before the move. For a check validator, it shows only that the command runs at the time of the move.

`acs workflow` shows a workflow as a Mermaid state diagram.

### Profile inheritance

A profile can extend one other profile with `extends: NAME`. A project with a profile that is different from its library profile keeps its own small profile. The small profile extends the library profile, and changes only the parts that are different.

`acs` finds NAME in this order:

- the directory of the profile that names it (the project root, for the profile of a project).
- `~/.config/acs/profiles/<NAME>/profile.yaml`.
- each directory in the environment variable `ACS_PROFILE_PATH`, in order.

In each position, NAME can be a directory with `profile.yaml` in it, or a file `NAME.yaml`. A chain of profiles can have many levels. A profile has one parent only. A cycle is a load error.

The merge follows one rule, at each level of the document: a map merges by key. `acs` replaces a scalar or a list in full. A null value removes the entry. The engine applies this rule with no knowledge of a status or a change between statuses. `acs` validates the full merged result.

A transition can continue to point to a status after the removal of that status. This is a validation error.

A path in a profile can resolve against the directory of the profile file that set it last. Examples are the probe of a trigger, the prompt of an agent, the activity of a status, and the script of a check validator. The probe of a parent stays in the directory of the parent. This is correct when a child profile changes a different part of the same transition.

`acs profile show [--merged] [--origin]` prints the merged profile. With `--origin`, each top-level entry, status and transition gets a comment that names the profile file that set it last. Use this command to trace a surprise in the merge back to its source.

`acs check` validates a profile file, a project, or many projects at the same time. `acs check FILE` validates a profile file alone. `acs check` with no argument validates the current project. It examines its profile, and its log against the profile.

`acs check DIR...` examines each project directory in turn, and names each project that is not correct. Run `acs check DIR...` before you apply a change to a shared library profile. Examine each project that uses that profile first.

The binary carries a built-in root profile. A profile that names no `extends:` of its own still gets the root as its parent, the same as a named parent would give it. An extends chain thus always has the root at its top. The root declares the agent type `coordinator`, with scope `project`. The coordinator is mandatory: a merged profile without it is an error, and a profile cannot remove it. `acs profile show --origin` names the root's own entries `builtin`. See "Prompt composition", below, for the prose it holds.

### Work-in-progress limits

An agent type can set `limit:`, the most tasks that can count against it at one time, for example `agents: {developer: {model: sonnet, limit: 2}}`. With no `limit:` field, the agent type has no limit. The limit must be 1 or more.

A task counts against an agent type when its current status has that agent type as owner, in each workflow. A task that waits in an interrupt keeps its count, for the status it will return to.

A move into a status that an agent type owns is refused when the count is at the limit. The message names the tasks that hold the count, for example "developer is at its limit (2 of 2): ACS-4, ACS-17". A move between two statuses of the same owner does not change the count, so the limit does not refuse it. `acs answer`, and the automatic return of a waiting task, do not check the limit.

The limit applies to the actors coordinator, system and the agent types. It never refuses a human's move: a human's move into a full agent type passes, with no `--force` and no override, and the count can go over the limit until a task leaves. `acs show` shows the limit message for the move that it stops, but never for a human, whose move it does not stop.

### Agent scope

An agent type can set `scope:`, `task` or `project`, for example `agents: {coordinator: {model: opus, scope: project}}`. With no `scope:` field, the agent type has scope `task`.

A task-scope agent type works on one task at one time, for example `developer`. A project-scope agent type serves the full project, not one task, for example `coordinator` or `architect`.

`acs spawn` starts a session only when the owner of the status of a task is a task-scope agent type. It refuses for a different owner: a human, the system, a project-scope agent type, or no owner. The message names the task, the status, the owner, and the task-scope agent types, for example: "ACS-50 is in 'new', which the coordinator owns; acs spawn starts only task agents (developer, deployer)".

`agent.spawn` examines the owner of the status that the transition moves the task into. For an owner that is not a task-scope agent type, `agent.spawn` does nothing, the same as it does for a human owner.

### Where a session works

An agent type can set `cwd:`, `task` or `root`, for example `agents: {deployer: {model: opus, cwd: root}}`. With no `cwd:` field, the agent type has `cwd: task`.

`cwd: task` is the default. `acs spawn` and `agent.spawn` start the session in the task's own worktree. If the task has no worktree, they use the project's own workdir. If the project names no workdir, they use the project root.

`cwd: root` always starts the session in the project root. A task's own worktree does not change this. Use `cwd: root` for an agent type that must use the project's board and profile, not a task's code.

`acs spawn ID --cwd DIR` overrides `cwd: task` and `cwd: root` alike. `agent.spawn` has no `--cwd` flag of its own: it always follows the target status owner's `cwd` field.

### Watching

An agent type can set `watch: true`, for example `agents: {coordinator: {model: opus, watch: true}}`. With no `watch:` field, the agent type does not watch. See "Hooks", below, for what this changes about its session's Stop hook.

### Actions

The actions of a transition run in list order, after each validator is correct. They run before `acs` appends the move. `acs move` does not hold the log lock while the actions run, the same as a check. Then `acs move` gets the log lock, and makes sure that the status of the task did not change. If the status changed, `acs move` refuses the move.

`acs move` adds an `action.ran` event to the log for each action it ran. The event has the name of the action, the time it took, and the error text if there is one. If an action has an error, `acs move` refuses the move, and shows the error. The task does not change status. A human with `--force` skips actions, like the other validators.

Each action is idempotent. If the result of an action is there, and is correct, the action has no error. Thus, a move that an action refused before is safe to try again.

Five actions are built:

- `branch.create` fetches `origin` in the project workdir. Then it makes the branch `<prefix in lower case>-<number>-<slug>` from `origin/<default branch>`. The slug comes from the title of the task: lower case, only `a-z`, `0-9` and hyphens, 30 characters at most, cut at a word. If a branch for the task is there (`<prefix>-<number>-*`), `branch.create` uses it again.
- `worktree.create` adds a git worktree for the branch of the task, at `<worktrees>/<TASK-ID>`. A branch for the task must be there before it runs. `branch.create` makes it, earlier in the same list, or the branch is there from a different source. `worktrees` is an optional field of `acs.yaml`. The default value is the workdir, with `-worktrees` added after it, adjacent to the workdir.
- `worktree.remove` removes the worktree of the task, and deletes its branch with `-D`. It refuses, and removes nothing, if the worktree has changes that are not committed, or files that are not tracked. It also refuses if `origin` has no branch of the same name, or if the local branch has commits that `origin`'s branch does not have. With no worktree, it passes. When it removes the worktree and the branch, it clears them from the task too.
- `agents.close` closes each session.spawned session of the task, except the one that runs the move: closing that one would stop the move before it finished. For each session, it appends a `session.closed` event with the result: `closed`, `gone` (the session was not there anymore) or `cannot-close` (the backend cannot close a session by reference). None of the three is an error.
- `agent.spawn` starts, or finds, the session that owns the status the transition moves the task into. It uses that target status, not the current status of the task, because actions run before the move. If the owner of the target status is not a task-scope agent type, `agent.spawn` does nothing. See Agent scope, above. If it is, `agent.spawn` does the same work as `acs spawn`, below, for a task in that status: the same live-session check in the log first, the backend's own search second, `instance: reuse` or `instance: new`, the harness, the backend, the `session.spawned` record. Its directory follows the target status owner's `cwd` field. See "Where a session works", above. `agent.spawn` does not wake a session that it finds. The `action.ran` event names the result, `started` or `found`, with the reference of the session, so a human or the coordinator knows to wake it. `agent.spawn` must be the last action of the list. Profile validation refuses a list where it is not. The `session.spawned` event records the directory of the session it started.

An `action.ran` event can name a workdir or a branch for the task. The task keeps the latest value of each. `acs show` prints the workdir and the branch, when the task has them. Directory rule 1 of the check validator, above, uses the workdir of the task. `acs spawn ID`, without `--cwd`, follows the same `cwd` field. See "Where a session works", above.

The profile schema also knows `pr.create` and `pr.merge`. These actions are not built at this time. A transition that uses one of them stops with the message "not implemented yet", the same as an unbuilt validator.

### Prompt composition

`acs prompt ID` and `acs prompt --role TYPE [--status S]` print a role's **composed prompt**: text built, in order, from four parts. See "Profile inheritance", above, for the built-in root profile that supplies part of it.

1. **What the role is.** For a task-scope agent type or a different project-scope type, this starts with the root's own generic prose for that kind. The coordinator has none of its own here, because it is a kind of one. Then, for each level of the chain, root to leaf, that declares the agent type, its own prose file appends: `agents/NAME.md` by default, or the path that `prompt:` names. A level's own file is optional, except an explicit `prompt:` path, and the last level that declares the type, which must exist. An agent entry with `prompt_mode: replace` drops what came before it at that point, instead of appending to it.
2. **The harness section.** What is true of the coding agent, not of ACS: how to message and list sessions, how to keep a command running, and the fact that a task session has no in-window question tool.
3. **The three ownership rules**, one paragraph, from the root — the coordinator only. When a status passes to a human, tell the human. When it passes to an agent and a spawn found a live session, wake it. When it passes to a status the role owns, that is the role's move.
4. **One generated entry for each status the role's prompt covers**: its owner and the owner's limit, then every transition from it. Each transition's own words give its name, its target, who may do it, its validators and its actions, and whether it starts or finds a session. The coordinator's prompt, and a different project-scope role's, covers every status of every workflow. A task-scope role's prompt covers only the statuses its own type owns, plus each workflow's interrupt statuses. Inside each entry, the **note** for that (status, role) pair appends: the file `notes/STATUS/ROLE.md` at the nearest chain level, leaf to root, that has one. The status's own owner gets a fallback when no chain level has such a file: its own activity prose stands in as the note. That path is `activities/STATUS/SKILL.md` by default, or the path that `activity:` names. The default file is optional, but a named path must exist.

A composed prompt is deterministic. Project facts that the text needs, for example the project name, come from a `{{fact.name}}` placeholder that the generator fills in. A placeholder it does not know is an error.

`acs prompt ID` prints the composed prompt of the owner of a task's current status, for that one status alone: the prompt a session already has when it starts on that task. `acs prompt --role TYPE` prints the full composed prompt of the agent type TYPE, or of the coordinator: every entry its kind covers, the shape a new session gets when spawned. `--status S` limits the entries to status S, across every workflow that has one, as a preview. A status a task-scope role's own type does not own can be looked at this way too.

`acs spawn` starts the session that owns the current status of a task: its model, its composed prompt, and ACS_BOARD, ACS_TASK and ACS_AGENT in its environment. It refuses when the owner is not a task-scope agent type. See Agent scope, above. `--cwd` gives it a directory, and overrides the owner's own `cwd` field. Without `--cwd`, the owner's own `cwd` field gives it. See "Where a session works", above. `acs spawn` does not make the worktree itself. `agent.spawn`, an action of a transition, hands a new session the same composed prompt.

`acs spawn` never starts a second session for the same task and agent type while one is live. Before it starts a session, `acs spawn` folds the log and looks there first.

A session is live when the log has a `session.spawned` event for the task and the agent type. It stays live until a later `session.ended` event (a hook event) or `session.closed` event (from `agents.close`, or from a failed spawn attempt). A fresh `session.spawned` event, with no `session.started` event yet, also stays live, for 10 minutes: a session can take that long to start. Past 10 minutes, with still no hook event, `acs spawn` counts the session as lost. A lost session does not stop a new spawn.

If a live session exists, `acs spawn` reports it as found, with its recorded reference, and starts nothing.

Only when the log shows no live session does `acs spawn` fall back to the backend. If the status has `instance: reuse`, it looks for a session with the same title, for one a human started by hand. If it finds one, `acs spawn` starts no new session, and records no event.

`acs spawn` and the `agent.spawn` action, below, share this same decision, and a lock file, one for each task and agent type, keeps it safe. Two calls to either command, at the same moment, cannot both start a session. The second call waits for the first. It then finds the session that the first call recorded, or started.

`--force-new` starts a session although the log shows one is live. It is for a session that hangs, and only a human can use it. `acs spawn` refuses `--force-new` for an agent type or for the system.

When `acs spawn` starts a new session, it records a `session.spawned` event: the agent type, the name of the session, and the backend and the reference that name it. The task keeps a list of its sessions. `acs show` prints each one, and whether it is open or closed. `agents.close`, above, uses this list.

If the backend fails to start the session, `acs spawn` records a `session.closed` event instead, with the result `failed`. The next spawn is then not stopped by the failed attempt.

`acs spawn` picks its backend by machine: cmux if the machine has cmux on its PATH, a new Terminal.app window if not. `--permission-mode` sets the mode of the new session. The default is `auto`: a spawned session can speak to the coordinator, or to a human. It is not necessary to disable all permission checks.

`ACS_BACKEND` overrides this selection: `cmux`, `terminal` or `none`. A different value is an error.

`none` starts no session, and returns the reference `none:<n>`. `acs spawn` and the `agent.spawn` action then print and record `not started (ACS_BACKEND=none)`. Set `ACS_BACKEND=none` for a trial, so that a move on a throwaway board does not open a window.

In a Go test binary, with `ACS_BACKEND` not set, `acs spawn` and `agent.spawn` use a backend that refuses each call. The message is `a test reached the real spawn backend; set a fake backend or ACS_BACKEND=none`. A test must set a fake backend, or `ACS_BACKEND=none`, before it moves a task into a status with `agent.spawn`.

## Harnesses

A harness is the program that runs an agent session, for example Claude Code. A backend is where its window opens: see `acs spawn` above. Every harness can run in every backend.

`internal/harness` holds the interface between the engine and a harness. It has four parts:

- launch: build the command line for a session. Every session that `acs spawn` starts owns a task, and Launch always removes the tool names the harness names for that: the only way such a session can ask a human anything is `acs ask`, which the board shows. The engine does not know these tool names; each harness gives its own.
- vocabulary: examine a model name and a permission mode, and give the default permission mode.
- detection: find if a shell belongs to one of its sessions, and its session ID.
- hooks: map the hook events of the harness to the four ACS events. Read the JSON of a hook, and give the drop-in script for a hook.

`internal/harness/claudecode` is the harness for Claude Code, the only one today. It removes `AskUserQuestion`, Claude Code's own in-window question tool, with a `--disallowedTools` flag.

A profile can set `harness:` at the top level, or on an agent type. An agent type without its own harness uses the harness of the profile. A profile without one uses `claude-code`. An unknown name is a profile error.

A new harness is a new package. It implements the interface. It registers itself under its own name.

## Hooks

`acs hook EVENT` records one event in the log, from the hook of a harness. EVENT is one of `session-start`, `stop`, `session-end` or `waiting`. `acs hook` finds the harness of the current session from the environment, and reads the JSON of that harness on standard input.

`acs hook` does nothing if `ACS_BOARD` or `ACS_AGENT` is not set: a session with neither is out of scope. `ACS_TASK` is optional. With it set, `acs hook` records an event on the task it names, as before. Without it, the caller is a project session (a project-scope agent type, such as the coordinator, working the project rather than one task): `acs hook` records the same event with the project as its subject, not a task, the same way a `project.created` event has none.

`acs hook` prints nothing, on standard output or on standard error, and it always exits with code 0: a hook must not stop or slow a session. An error goes to `~/.cache/acs/hook.log`, not to standard error. The one exception is a refused `stop`, below: there, `acs hook` writes the harness's own refusal to standard output on purpose, because that is the one thing that makes the harness read it.

`acs hook` records these events:

- `session.started`, for `session-start`.
- `session.stopped`, for `stop`. The data has the last 500 characters of the last assistant message.
- `session.ended`, for `session-end`.
- `session.waiting`, for `waiting`: a session waits for a human in its own window, for example a permission prompt. This is what `acs hook session-start`, `stop` and `session-end` cannot catch: a prompt is a tool call in the middle of a turn, so the turn never ends and no other hook fires. A harness gives its own message for what it waits for, and it also decides which of its own notifications are this and which are not; a harness may give no message at all, and `acs hook` then records nothing, because the notification was not one that needs a human. Claude Code maps its `Notification` hook to `waiting` this way.

`acs show` and `acs log` show these events. A `session.stopped` event shows the message on one line. A `session.waiting` event keeps the task's "waiting since" until a `session.stopped`, a `session.ended`, or any other event from the same agent on the task clears it — proof that the session is not stuck silently anymore — or until the task moves to a different status, whoever moves it. `acs show` prints it, and the board marks a waiting task in its Active table.

### A watching session's stop

An agent type with `watch: true` (see "Watching", above) must keep a live `acs wait` armed while its session runs: nothing else in ACS reacts to an event on its own, so a watching session that stops with no wait armed goes deaf to the board until a human notices. `acs hook stop` enforces this, for a session whose agent type watches:

- With a live wait recorded for the session (see `acs wait`, above), `acs hook stop` records `session.stopped` as usual, and nothing else happens. It also clears any refusal record left from an earlier lapse (below), so a later one starts counting fresh.
- With no live wait, `acs hook stop` reads the session's agent type's stored cursor (see `acs wait`, above) and how many events in the log follow it, and compares that cursor against a refusal record it kept beside the wait record of the same session, from the last time it refused this session's stop, if there is one. No such record, or one whose cursor differs from the one just read, means real progress: either this is the first refusal of a fresh lapse, or the session ran `acs wait` since the last one — even a run that returned at once because events were already pending, and moved the cursor without a wait ever going live. Either way, `acs hook stop` asks the harness to refuse the stop again, and stores the cursor it just read as the new refusal record, with a count one more than before. The reason names events already pending, if any: `N events wait for you. Run: acs wait [--poll 60s]. It returns at once with them. Handle them, then run it again, and end your turn only when it keeps running.`; with none pending, it is the plain `Arm your wait before you end the turn: acs wait [--poll 60s]` (`--poll 60s` is left out when the profile has no triggers, in both cases). Neither reason names a sequence number: the stored cursor already tells the next plain `acs wait` where to continue. A harness that can refuse a stop makes the session continue instead of ending its turn, and writes nothing else: no event is recorded, because the turn does not really end. A harness that cannot refuse a stop is treated the same as the next point.
- A refusal record whose cursor did not move, or a count that would pass 10 refusals in a row for one session, is the real lapse the guard exists to catch: `acs hook stop` clears the record and lets the stop through. It records `session.stopped` as usual, and also a `session.unwatched` event, with the project as its subject.

`acs show` and `acs list` are not affected by `session.unwatched`. The board's "Needs you" gets an "Unwatched" line instead: "The `AGENT` runs with no wait armed since `TIME`: it reacts to nothing. Wake it, or start it again." The line is not stored: each render checks whether a live wait now exists for that agent type, from any of its sessions, and leaves the line out the moment one does.

`internal/harness.Harness` carries the refusal itself as `RefuseStop`: given a Stop hook's own raw input and a reason, it returns the bytes to refuse the stop. It writes those bytes every time it is asked, whether or not the input already marks the stop as a continuation after an earlier refusal — the engine, not the harness, decides from the refusal record above when a session has refused enough. Claude Code implements it with the Stop hook's JSON block decision (`{"decision":"block","reason":"..."}` on standard output). A harness with no way to refuse a stop returns an error that `acs hook stop` reads as "go straight to the next point".

`acs hooks install [--dir DIR]` writes the drop-in scripts of the harness into DIR, the drop-in directory of the hook dispatcher of the harness. DIR is the default directory of the harness if you do not give one. `acs hooks status` shows the state of these scripts. `acs hooks uninstall` removes them.

With a project root (`ACS_BOARD` or `-C`), `acs hooks install` also adds a link in DIR for each script in the `hooks/` directory of the project. Each link sits adjacent to the scripts of the harness. `acs hooks status` shows these links too, and `acs hooks uninstall` removes them.
