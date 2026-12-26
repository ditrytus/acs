# Troubleshooting

Every message here is a refusal: `acs` stopped before changing anything.
The exit code is 1 in every case, printed as `acs COMMAND: message`; see
[Exit codes](command-reference.md#exit-codes) for the other two codes.

## Identity

| Message | Meaning | Do this |
|---|---|---|
| `this command runs in a NAME session, but ACS_AGENT is not set; set it to your agent type (...)` | The shell belongs to a harness's own session (Claude Code sets `CLAUDECODE`, for example), with no `ACS_AGENT`. `acs` refuses to record an agent as a human by accident. | Set `ACS_AGENT` to the session's own agent type. |
| `ACS_AGENT "NAME" is not known (known: ...)` | `ACS_AGENT` names something the profile has no agent type for. | Fix the value, or add the agent type to the profile. |
| `ACS_AGENT cannot be "system", because only the engine acts as the system` | `system` is reserved for moves `acs poll` makes on its own. | Do not set `ACS_AGENT=system`. |

## A session resumed by hand

This section is about a human running the harness's own resume command
directly, outside `acs`. cmux does the same when it restarts. For a
session whose window is gone, run `acs start TYPE` for a project session,
or `acs spawn ID` for a task: with a harness session ID on record, each
resumes the session itself, through the launcher, with the environment
present, in a new window at the same place. See [Starting the
coordinator](agents.md#starting-the-coordinator) and [Spawning a
session](agents.md#spawning-a-session).

A session that cmux or a human resumed counts as alive for acs. Its
hook finds the harness process among its own ancestors, and records it in
`session.started`. acs then closes no window of that session. If the
session is dead later, the next `acs start` or `acs spawn` resumes it.

## After a restart of cmux

A restart of cmux brings back every workspace as a shell, or resumes some
sessions by itself. Open cmux, then run `acs up` in it. It resumes the
project's own sessions and, for each task, the session of the agent type
that owns the task now. Each gets one tab, and acs first closes the
shell tabs that carry the session's place (the workspace title and the tab
name), and the shell workspaces of the old shape that carry its old title. The other sessions stay out
until their task moves to them; `acs up --all` resumes them too. `acs up`
starts the dashboard too. A session that cmux resumed itself is left
alone, and a second `acs up` changes nothing. To bring back one session only, run `acs start TYPE` for
a project agent type, or `acs spawn ID` for a task.

## A session that acs calls alive, over an empty window

A session that a version before acs recorded processes started has no
process on record. A restart of cmux can leave its window as an empty
shell. acs does not take such a session for alive. `acs up` and `acs
spawn` look for a running process of the harness whose arguments carry the
session's name (`--name NAME`). The line they print says what they found:

- `alive (process 1234)`: the recorded process runs.
- `alive (found by name)`: a process carries the name.
- `resumed (no process ran for it)`: none does, so the session is resumed.

The name must match whole: `acs-p-T-1-developer` does not match
`acs-p-T-10-developer`. In three cases acs does not look, and a session
with no recorded process stays alive: the session has no name, its
harness is not known, or acs cannot read the process table. The line
says why. Check with
`ps -x -o pid=,args= | grep -- '--name NAME' | grep -v grep`. Without
`grep -v grep`, the `grep` command itself matches, because its own arguments
carry `--name NAME`, and so does the shell of `sh -c`. A live session shows one
line, the harness process; no line means no process.

A session resumed by hand does not go through `acs start` or a task's
own spawn. It starts with no `ACS_AGENT` and no `ACS_BOARD` in its own
environment. Only the launcher that starts a session sets them. A resume
by hand goes straight to the harness instead.

A human can set `ACS_AGENT` in the session's own shell. Its own `acs`
commands then still work (see [Identity](#identity) above). A hook is
different. It runs from the harness's own dispatcher, not from that
shell. A variable set there by hand does not reach it.

`acs hook` copes with this on its own. At a session's first start, with
the environment present, it writes a small record of itself. The record
goes under `prompts/sessions`, one file per session ID. It names the
session's agent type, its board, its task, and the project's own name.

A later hook of the same session, with `ACS_AGENT` or `ACS_BOARD`
missing, reads that record instead. It then records again, exactly as
before. The hook usually runs in a worktree or a repository outside the
board. It finds the board in the session index, one file per session ID
under `~/.local/state/acs/sessions` (see [Hooks](agents.md#hooks)).

Every command follows one rule. A variable that is set wins. When
`ACS_AGENT` is not set, the agent is the record's. When `ACS_TASK` is not
set, the task is the record's, but only if `ACS_AGENT` is not set or names
the same agent as the record. So a session where a human set only
`ACS_AGENT` still finds its task.

`acs whoami` shows what the record gives. With only `ACS_AGENT` set, it
prints `NAME on task TASK, project PROJECT (task from the session's
record)`. Run it with no `ACS_AGENT` set. It then
names the record's own agent and task. It says so in its own line:
`NAME on task TASK, project PROJECT (agent and task from the session's
record; ACS_AGENT is not set in the environment)`.

Every other command finds the board in the same way, so a restored
session needs no `ACS_*` variable, except for five things:

- `acs prompt --diff` and `--ack` need `ACS_PROMPT_FILE`, which the
  record does not hold. Without it, they refuse: `this session has no
  recorded prompt`.
- The [stale-prompt notice](prompt-composition.md#stale-prompts) needs
  `ACS_PROMPT_HASH`, which the record does not hold. Without it, there is
  no notice.
- The [version notice](running-a-project.md#adoption) needs `ACS_AGENT` and
  `ACS_PROMPT_FILE`.
- A coordinator's spawn places the new session next to the coordinator's
  own only when `ACS_AGENT` is set.
- `acs hooks` links the project's own hooks only with `-C`, with
  `ACS_BOARD`, or when it runs in the board's directory or below it. A task
  worktree can hold a copy of `acs.yaml`, and `acs hooks` then takes the
  worktree as the project. It does not use the session index.

In a restored session, the block after a compaction, a resume or a clear
never shows the prompt diff. The hook does not get the variables of the
session's shell, and the session's record names no prompt file.

A task agent's prompt writes `$ACS_TASK` in commands such as `acs move`.
In a restored shell it expands to nothing: write the task's ID instead.
Only `acs show` works without it.

A session that was resumed before its entry existed can still show as
gone. Only a new start of the session records its new process. A message
to the session does not. Do these steps:

1. Run `acs check`. It adds to the index each record that it keeps and
   that names this board.
2. Run `/compact` in the session's window. The session starts again in
   place, and its hook records the start.
3. If the board still shows it as gone, close it and run `acs spawn ID`,
   or `acs start TYPE` for a project session.

Do not exit the session and resume it by hand: its `session-end` hook
removes the record and the entry. The index is under
`$XDG_STATE_HOME/acs/sessions` when that variable is set.

Nothing here helps a session that never started through `acs` at all.
With no record and no environment, a hook still does nothing, as always.
See [Hooks](agents.md#hooks).

## Moving a task

| Message | Meaning | Do this |
|---|---|---|
| `only X or Y can do NAME (move to STATUS); you are Z` | The transition's `restrict` does not admit the caller. | Ask an actor on the list to do it, or use a human session, which may always do it (recorded as an override). |
| `TASK is in STATUS, and the workflow has no transition to STATUS2 (possible: ...)` | No transition, with no `on:`, connects those two statuses. | Move to one of the statuses the message lists instead. |
| `TASK is in STATUS: NAME (move to TARGET) fires by trigger TRIGGER; only a poll of that trigger makes this move, not acs move` | The only transition between the two statuses fires `on:` a trigger; `acs move` never uses it, whatever its `restrict` says. | Wait for `acs poll` to find the trigger's probe correct, or use a different transition, if one exists. |
| `blocker ID is not done` | A `blockers: done` validator found a blocker that has not reached a `done` status. | Finish, or drop, the blocker first. |
| `the approval from ACTOR (#N) is stale: ACTOR2 ACTION on FIELD after it (#M); approve again` | A note or an edit, from an actor other than the approver, landed after the approval. | Run `acs approve` again. |
| `no ACTOR approval since the task entered STATUS; use acs approve` | An `approval:` validator found no approval recorded since the task's current status began. | Run `acs approve ID`. |
| `ACTOR is at its limit (N of N): ID, ID, ...` | The target status's owner already holds its `limit:` of tasks. | Wait for one of the listed tasks to leave that status, or raise the profile's `limit:`. A human's own move is never refused this way. |
| `validator "KIND": not implemented yet` / `action "NAME": not implemented yet` | The profile names a validator or action the engine parses but does not run — see [Fields the engine parses but does not run](profile-reference.md#fields-the-engine-parses-but-does-not-run). | A human can `acs move --force` past it; otherwise wait for the feature. |
| `TASK moved to STATUS while a check or an action ran; the move is refused, try again` | A different actor moved the task while this move's check or action was still running. | Run the move again. |
| `only a human can force a transition` | `--force` is human-only. | Ask a human to run it, or drop `--force`. |
| `interrupted: the check ... was stopped`, or `action "NAME": interrupted: ...` | A signal stopped the move while a check or the script of an action ran. The task did not move. | Run the move again. |
| `interrupted: the pass was cut short` | A signal stopped a polling pass. Moves that the pass made before the signal stay. | See them with `acs poll --last`. Then run `acs poll`, run `acs up` for the relay, or start the wait again. |
| A check runs with no `acs` command that waits for it | An earlier version of `acs` was interrupted, or `acs` got SIGKILL. | Find it with `make check-queue` in the `acs` repository, or with `ps`, and stop it by its process ID. |
| A `check:` command exits non-zero | The validator's shell command failed. `acs` shows its exit code and the last 20 lines (2 KB) of its output. | Fix what the command reports, then move again. |

## A trigger that fired did not move the task

Run `acs poll --last`, and read the record of the last pass:

| The record shows | Meaning | Do this |
|---|---|---|
| `TASK: waits for room: ...` | The probe fired, and a limit is full. | Wait for the limit to have room. A later pass makes the move. |
| `TASK: held by an item: ...` | The probe fired, and an open item [holds](profile-reference.md#holds) the move. | Close the item. A later pass makes the move. |
| `TASK: not moved: ...` | The probe fired, but the task changed status after the pass started. | Read the task's history. A later pass runs the probes of its new status. |
| `error: TASK: trigger NAME: ...` | The probe failed. It can fail in the tab of the relay, or in the shell of the wait, and pass in your shell. | Fix what the message names. `acs wait` and `acs relay` print each such error one time. `acs relay`, and `acs wait` while a relay runs, print it again when it comes back after a pass without it. |
| `error: TASK: ...` with no trigger | The probe fired, and the move was refused: by a validator, an action or an agent limit. | Fix what the message names. When an action failed, the task is under "Needs you" ("Failed moves") with the action's output until the move is made, and the history gets a new line only when the failure differs from the last one of that move. A poll runs the action again at each pass where the trigger fires and makes the move when it passes. |
| `did not end` | Something ended the process during the pass. | Run `acs up` for the relay, start the wait again, or run `acs poll`. |
| `still runs` | The pass is not complete. A probe has a limit of 30 seconds. | Wait, then run `acs poll --last` again. |
| An old `ended` time, or no record | No relay and no wait polls. | Run `acs up`, or start a wait with `--poll`. |
| None of the above | The probe did not exit 0, or the task entered its status after the pass started. | Run `acs poll`, or run the probe script by hand. |

## Editing a task

| Message | Meaning | Do this |
|---|---|---|
| `TASK is done; a done task is not edited` | A `done` task is fixed in every field. | Nothing to do; create a follow-up task if more work is needed. |
| `give at least one of the title, the body, the blockers, the after list, the base task, the priority or the labels to edit` | `acs edit` was called with no field flag. | Give at least one of `--title`, `--body`/`--body-file`, `--blocked-by`/`--add-blocker`/`--remove-blocker`, `--after`/`--add-after`/`--remove-after`, `--stacked-on`/`--unstack`, `--priority`, or `--label`/`--unlabel`. |
| `label name "NAME" must be a lower-case word matching ...` / `label "NAME" has no value` / `label "NAME": value "VALUE" must not contain whitespace` | A label's name or value did not match the label rules. | Use a lower-case name of letters, digits and hyphens, and a value with no whitespace. |
| `label "NAME" is both set and unlabeled` | The same name was given to both `--label` and `--unlabel`. | Give the name to one flag, not both. |
| `give --blocked-by, or --add-blocker or --remove-blocker, not both` | Two incompatible blocker flags were given together. | Use `--blocked-by` alone, or `--add-blocker`/`--remove-blocker` alone. |
| `give --after, or --add-after or --remove-after, not both` | `--after` replaces the after list, and was given with a flag that changes it. | Use `--after` alone, or `--add-after`/`--remove-after` alone. |
| `give --stacked-on or --unstack, not both` | One flag sets the base task, and the other removes it. | Give one of them. |
| `give --body or --body-file, not both` | The text of the body was given twice. | Give one of them. |
| `a task cannot block on itself` / `blocked by: a cycle: A -> B -> A` | The new blocker list is not correct. | Name a different task, or break the cycle. |
| `the edit changes nothing` | Every field `acs edit` was given already has that value. | Nothing to do. |

## Asking and answering

| Message | Meaning | Do this |
|---|---|---|
| `TASK is in STATUS, which is not active; only an active status can ask` | `acs ask` works only from a status of category `active`. | Move the task to an active status first. |
| `workflow WORKFLOW has no interrupt status of kind "KIND"` | The workflow declares no `decision` (or `task`) interrupt. | Add one to the profile, or use the interrupt kind the workflow does declare. |
| `TASK is not waiting for an answer` | `acs answer` was called on a task that is not in an interrupt. | Nothing to answer; check `acs show TASK`. |
| `blocked by: OTHER-ID is already done; there is nothing to wait for` | `acs ask --blocked-by` named a task that is already `done`. | Nothing to wait for; continue the task directly. |

## Spawning a session

A live `acs wait` keeps a pid record in `prompts/waits/`, with the start
time of the process. A record is stale when the process is gone, or when
a different process holds that pid at this time. Each reader of the
directory removes a stale record the first time it reads it.

A wait that stops without a clean exit does not remove its own record.
This can occur after a crash, a `kill -9`, or a machine that goes to
sleep. But nobody has to move a file by hand: the next `acs wait`, `acs
check`, or Stop hook removes the record on its own. `acs check` also
gives a warning about each stale record it finds, with the file name. On a
board that is not a fixture, a development build's `acs check` leaves the
record in place, but another command that reads the record still removes
it (see [`acs check`](command-reference.md#acs-check)).

| Message | Meaning | Do this |
|---|---|---|
| `TASK is in 'STATUS', which OWNER owns; acs spawn starts only task agents (...)` | The status's owner is not a task-scope agent type. | Nothing to spawn; a human, the coordinator, or `system` does not get a session this way. See [Agent scope](profile-reference.md#agent-scope). |
| `the directory "DIR" does not exist; create the task's worktree first` | The session's working directory is missing. | Run the transition's `worktree.create` action, or create the directory by hand. |
| `a wait for agent type "NAME" already runs, in session S (pid P); only one wait per agent type runs at a time` | A second `acs wait` of the same agent type tried to start, while a live one already runs. | Use the session named in the message; do not run a second wait. |
| `only a human can reset a wait cursor; you are ACTOR` | An agent tried `acs wait --reset-cursor`. | A human's reset clears only the record of the type `human`, so asking a human does not help an agent type. The wait of an agent type reports a stale task again only after the task gets a newer event and goes silent again. |
| `--force-new is for a human only: it starts a session although the log shows one is live` | An agent tried `--force-new`. | Ask a human to run it, for a session that has hung. |
| `for a human only; an agent's own shell must not start a project session` | An agent's own shell tried `acs start`. | Ask a human to run it. See [Starting the coordinator](agents.md#starting-the-coordinator). |
| `NAME already has a live session (REF); pass --force-new to start another` | A second `acs start NAME` found that the harness process of the agent type's last session runs. | The session runs; use its window, or pass `--force-new` for one that has hung. |
| `acs start: note: ... cannot be resumed (...); started a new one` | `acs start NAME` found a dead session with a session ID on record, but the harness itself has no way to resume that ID. | None; a fresh session started. Point it at the board. |
| `a test reached the real spawn backend; set a fake backend or ACS_BACKEND=none` | A Go test called `acs spawn` or `agent.spawn` with no fake backend and no `ACS_BACKEND` set. | Set `ACS_BACKEND=none` for a trial against a throwaway board, so a move never opens a real window; a test in the repository's own suite sets a fake backend instead. |

## Closing sessions

`agents.close` names the session's own reference and its place: the
title of the task's workspace and the name of the session's tab (see
[Closing a session](agents.md#closing-a-session) and [Workspaces and
tabs in cmux](agents.md#workspaces-and-tabs-in-cmux)). The backend closes
a tab only when the listing still shows that tab in a workspace with
that title. It closes the whole workspace when the tab is the last one
in it. This handles two different backend changes on its own, with no
wait for the next `acs spawn` or `agent.spawn` to notice. A restarted
backend renumbers every workspace and tab it runs. cmux also gives a
closed workspace's old reference to an unrelated session, a plain reused
number. The case below is what is left once the place is nowhere in the
backend's own list either.

| Message | Meaning | Do this |
|---|---|---|
| `closing AGENT's session (BACKEND REF): ERROR` | `agents.close` asked the backend to close the session, by its reference and its place together. The answer was a backend error, not a plain "gone" or "not this session" one. | Check the session by hand on that backend — a live listing of workspaces and tabs, for cmux. Close it by hand, or correct what makes the backend fail, then run the move again: a session that is already gone then passes. `--force` does not pass this failure, because the actions of a forced move run too. |

## Jump to a window

The dashboard's button that shows the window of a session (see [Jump to a window](dashboard-api.md#jump-to-a-window)) checks the session's recorded reference against its own place, the workspace title and the tab name, the same way `agents.close` does, and falls back the same way once that reference has gone stale: cmux renumbered every workspace and tab on a restart, or gave a closed workspace's old number to an unrelated session. Clicking the button still reaches the session's actual tab either way. The page shows the messages below for 6 seconds. They are what is left once the lookup of the place in the backend's list cannot settle on one tab to raise. PLACE is the workspace title and the tab name, for example `🕸️ ACS-12 developer`.

| Message | Meaning | Do this |
|---|---|---|
| `this reference no longer names the session's own workspace: no tab "TAB" in a workspace titled "TITLE"` | The recorded reference does not name the session's tab any more, and no workspace of the backend's own list holds a tab of that name under that title either. | The session is gone from the backend, or was never given this place — check it by hand (a live listing of workspaces and tabs, for cmux). There is no tab left to jump to. |
| `this reference no longer names the session's own workspace: "PLACE" titles more than one tab (REF, REF, ...)` | The recorded reference does not name the session's tab, and more than one tab in the backend's own list carries that place; the button refuses rather than guess which one is the session's own. | Rename or close the extra tab, or the extra workspace, on the backend by hand (cmux), so the place is unique again, then click the button again. |

## Notes, links and assumptions

| Message | Meaning | Do this |
|---|---|---|
| `the note is empty` | `acs note` was called with no text. | Give the note some text. |
| `link kind "KIND" must be a lower-case word matching PATTERN` | `acs link`'s `KIND` is not a bare lower-case word (letters, digits and hyphens, starting with a letter). | Use a word like that, for example `pr`. |
| `the link has no URL` | `acs link` was called with no URL. | Give the link a URL. |
| `only a human can acknowledge assumption #N; you are ACTOR` | `acs ack` is human only. | Ask a human to run it. |
| `TASK has no open assumption` | `acs ack ID`, with no `SEQ`, found no open assumption on the task. | Nothing to acknowledge; check `acs show ID`. |
| `only a TYPE session on TASK or for the project, or a human, can withdraw assumption #N; you are ACTOR` | The caller did not record the assumption, or its session is on another task. | Leave it to the agent type that recorded it, or to the human. |
| `only a human can withdraw assumption #N; you are ACTOR` | The human recorded the assumption. | Ask the human. |
| `assumption #N of TASK is not open: it was STATE` | `acs ack`, `reject` or `withdraw` named an assumption that is already closed. | Nothing to close; check `acs show ID`. |
| `TASK has no assumption #N` | `acs ack`, `reject` or `withdraw` named a sequence that is not an assumption of the task. | Check `acs show ID` for the sequence numbers. |
| `the log holds old assumption events, and the profile names no type of items for them` | An earlier version wrote assumptions to the log, and the profile has no [`legacy:`](profile-reference.md#legacy) map for them. | Add `legacy: {assumption: assumption}` to the profile. |
| `the profile has no type of items "TYPE"` | `acs item open` or `acs item help` named a type that the profile does not declare. | Run `acs item help` for the types. |
| `the command "NAME" is not known`, for a command of a profile | The profile of the board does not name it, or there is no board here. | Run `acs --help`, and set `-C` or `ACS_BOARD`. |
| `items.TYPE.PART.command: "NAME" is a command of the engine` | A `command:` in the profile is the name of a command of acs. | Choose another name. |
| `TYPE #N does not close with "WORD": give one of its options (A, B), or the outcome O` | The close named a word that is no option, or the outcome that takes the option. | Give one of the options, or the other outcome, as the `OUTCOME`. |
| `the argument "NAME": the option "O" is a word for the state of an item` | An option of the opener is `open` or the word of an outcome, so a closed item would read as something else. | Give the option another word. |
| `the argument "NAME": the option "O" is the name of an outcome of the type` | An option of the opener has the name of an outcome. | Give the option another name. |
| `items.TYPE.outcomes.O.command: types that share a command must take the same form: ...` | Two types give one closing command to outcomes of different forms. | Give one of the outcomes another command. |
| `TASK has no TYPE or TYPE #N` | A command that two types name, such as `acs withdraw`, named a sequence that is not an item of these types. | Check `acs item list ID`. |
| `TASK has no item #N` | `acs item close` named an item that the task does not have. | Run `acs item list ID`. |
| `only WHO can OUTCOME TYPE #N; you are ACTOR` | The outcome's `restrict` does not name the caller. | Leave it to an actor that it names. |

## Checkpoints and restore

| Message | Meaning | Do this |
|---|---|---|
| `the log does not continue the last checkpoint ...: the log is shorter, it is a different history, or a line that the last checkpoint holds was edited; examine it, or use acs restore` | The local log and the last checkpoint disagree. | Examine the log, or run `acs restore`. |
| `the local ref ... and the remote ref ... have different histories` | The two checkpoint refs cannot be reconciled automatically. | Examine both by hand; this needs a person's judgment. |
| `the checkpoint ... is local, but the push failed: ...` | The commit succeeded; the push to the remote did not. | Fix the remote (for example, add `origin`), then checkpoint again — the same checkpoint pushes cleanly once the remote works. |

## The log itself

| Message | Meaning | Do this |
|---|---|---|
| `no acs.yaml in DIR or its parents; set ACS_BOARD or use -C` | No project root was found. | Run inside a project, or set `-C`/`ACS_BOARD`. |
| `a development build refuses to write to a board that is not a fixture: PATH; add "fixture: true" to it, or set ACS_ALLOW_LIVE_BOARD=1 for this one command` | `acs version`'s second line is `dev`, and the project's `acs.yaml` does not carry `fixture: true`. | Add `fixture: true` to `acs.yaml` for a scratch project, or set `ACS_ALLOW_LIVE_BOARD=1` for one command against a real one; a release build (`make install`) never refuses this. See [Fixtures and a development build](running-a-project.md#fixtures-and-a-development-build). |
| `PATH: the log file is not there; use acs init to start a project, or acs restore to get its log` | Every command but `acs init` and `acs restore` refuses a project root with no `BOARD.log` yet. | Run `acs init`, or `acs restore` from a checkpoint. |
| `the log ends in a partial line` | A write stopped part way through, most often a crash. | Run `acs repair`. |
| `sequence "N", expected "M": the log is not contiguous` | The log has a gap or is out of order — a sign of manual editing or corruption. | Restore from a checkpoint instead of editing the file by hand. |
| `timed out waiting for the log lock` | Another process held the log lock too long. | Run the command again. |
| `task ID uses workflow "WORKFLOW", which profile PROFILE does not have` | The log records the task under a workflow that the profile no longer has, and no workflow lists that name under `was`. | If the workflow was renamed, add `was: [WORKFLOW]` to the renamed workflow, and point `task_types` at the new name. After a second rename, keep every former name: `was: [first, second]`. A task read through `was` is shown under the new name, and the next event on it records the new name; the log is not rewritten. A done task gets no new event, so keep `was` for as long as such a task exists under the old name. Otherwise restore the workflow in the profile. |
| `event N (TYPE): ... (BOARD.log line L)` | Folding the log failed at event N: no `acs` command writes a line its own fold would refuse, so this means a hand edit or a different `acs` version put it there. Every command that needs the current state fails the same way until it is gone. | Run `acs check --event N` to read the whole event, then restore from a checkpoint from before it, or fix the log by hand with a text editor and validate with `acs check`. |

## Profiles

A profile error names the exact field. A few common ones:

| Message | Meaning |
|---|---|
| `agents: "coordinator" is mandatory; the built-in root profile declares it, and a profile cannot remove it` | Every merged profile needs the coordinator; see [Profile inheritance](profile-reference.md#profile-inheritance). |
| `harness "NAME" is not known (known: ...)` | `harness:` names a harness that is not registered. |
| `agents.NAME: limit must be 1 or more` | `limit:` was 0 or negative. |
| `statuses.NAME: the status has no owner` | A status with no `owner:` must be `final` or an interrupt. |
| `statuses.NAME: an interrupt status must have category frozen` | An `interrupt:` status's `category:` was not `frozen`. |
| `transitions.NAME: the transition has no restrict and no on` | Every transition needs at least one of `restrict:` or `on:`. |
| `transitions.NAME: action agent.spawn must be the last action of the list` | `agent.spawn` is only correct as the final entry of `actions:`. |

`acs check FILE` validates a profile file on its own, with no project;
run it after editing a profile, before trying it against a real project.
See [The profile reference](profile-reference.md) for every field and
its constraints.
