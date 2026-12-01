# Changelog

The entries below are the history up to the introduction of
[`changelog/`](changelog/README.md). Do not add an entry here: a new entry is
a file in `docs/changelog/`.

Each entry below has a heading, `## VERSION (DATE) — TASK: title`, and under
it a line naming what a project must change to keep working with it, `Adopt:
...`, or `Adopt: nothing` when it asks a project for nothing at all.

## PLACEHOLDER_VERSION (2026-12-01) — ACS-377: a text that is only a dash or the path of a file is refused

Changed: `acs note`, `assume`, `ask` and the other commands that take a text refuse a text that is only `-`; a note, an assumption and a question refuse a lone path of a file that exists.

Adopt: nothing.

## PLACEHOLDER_VERSION (2026-12-01) — ACS-389: the check leaves the record of a resumed session

Fixed: `acs check` no longer removes the session record of a session that was resumed after it ended.

Adopt: nothing.

## PLACEHOLDER_VERSION (2026-11-30) — ACS-352: an answered question whose return waits is not under Needs you

Fixed: a question that was answered, whose task waits for a free slot to return, is no longer listed under Needs you.

Adopt: nothing.

## PLACEHOLDER_VERSION (2026-12-01) — ACS-384: the handoff request tells the session to start from acs show

Fixed: a handoff note could name a status that the task had left. The request now tells the session to take the status from `acs show`.

Adopt: nothing.

## PLACEHOLDER_VERSION (2026-12-01) — ACS-355: a very old age fits a row of the new dashboard page

Fixed: on the page at `/next/`, an age of 100 days or more was wider than its box. From 100 days it now shows weeks, from 100 weeks years.

Adopt: nothing.

## PLACEHOLDER_VERSION (2026-12-01) — ACS-370: the example profile reads a PR when gh prints a hint

Fixed: the example profile's checks and triggers read a PR when `gh` prints a hint on its error stream.

Adopt: a project that copied these scripts copies `lib/gh-out.sh` first, and then the changed lines of `checks/pr-merged-or-none.sh`, `triggers/github-pr-merged.sh` and `triggers/github-review-submitted.sh`: the lines that load the library and the five `gh_out` calls.

## PLACEHOLDER_VERSION (2026-11-30) — ACS-363: acs otel follows a changed profile

Fixed: `acs otel` ended with a panic when a task was created in a workflow added to the profile after the exporter started.

Adopt: restart `acs otel`.

## PLACEHOLDER_VERSION (2026-11-30) — ACS-368: the pre-push hook runs lint and the unit tests

Changed: the pre-push hook runs lint and the unit tests, not the end-to-end suite.

Adopt: nothing.

## PLACEHOLDER_VERSION (2026-11-30) — ACS-364: the end-to-end suite skips the scenarios of the old dashboard

Changed: the end-to-end suite no longer runs the scenarios of the old dashboard.

Adopt: nothing.

## PLACEHOLDER_VERSION (2026-11-30) — ACS-351: entries of the changelog get their missing Adopt line

Fixed: entries of this changelog lacked their Adopt line, and a check now fails on an entry without one.

Adopt: nothing.

## PLACEHOLDER_VERSION (2026-11-30) — ACS-337: the new dashboard page has a left column of filters

Added: the page at `/next/` has a left column of filters with counts.

Adopt: restart the dashboard.

## PLACEHOLDER_VERSION (2026-11-29) — ACS-324: a development build's check leaves the stale records of a live board

Fixed: a development build's `acs check` no longer removes stale wait and session records from a board that is not a fixture; it names them and leaves them.

Adopt: nothing.

## PLACEHOLDER_VERSION (2026-11-29) — ACS-325: Needs you says that a waiting session's process is gone

Fixed: a session that waited for input when its process died no longer shows under Needs you as waiting in its window; the row says that its process is gone.

Adopt: nothing.

## PLACEHOLDER_VERSION (2026-11-30) — ACS-294: the dashboard watches the files

Changed: the dashboard notices a change of the log or of a session at once, not at its next one-second look.

Adopt: nothing.

## PLACEHOLDER_VERSION (2026-11-30) — ACS-356: the coordinator's root rules except a move that a full limit refuses

Changed: the coordinator's root rules no longer ask it to show the human a move that a full limit refused.

Adopt: nothing. Each running coordinator gets a notice that its prompt changed.

## PLACEHOLDER_VERSION (2026-11-30) — ACS-354: a row of the new dashboard page names the running tool

Changed: a row of the page at `/next/` names the tool that a session runs and for how long.

Adopt: restart the dashboard.

## PLACEHOLDER_VERSION (2026-11-30) — ACS-345: the human acts on a task from its row in the new dashboard

Added: on the page at `/next/`, a row has the moves of its task, a note, and the ways to its window, PR and links.

Adopt: restart the dashboard.

## PLACEHOLDER_VERSION (2026-11-30) — ACS-333: the dashboard's header and `acs limits` show how full each limit is

Added: the dashboard's header and `acs limits` show how full each limit is.

Adopt: nothing.

## PLACEHOLDER_VERSION (2026-11-29) — ACS-353: a forced move runs the actions of its transition

Fixed: a forced move runs the actions of its transition, so a forced send-back wakes the session and a forced start creates the branch and the worktree. It still skips the checks. An action that fails now refuses a forced move too: correct the cause, then run the move again.

Adopt: nothing.

## PLACEHOLDER_VERSION (2026-11-29) — ACS-335: the new dashboard page lists each task as a row of two lines

Changed: the page at `/next/` shows each task as a row of two lines, with its status, owner and session mark, and reads only what changed.

Adopt: restart the dashboard.

## PLACEHOLDER_VERSION (2026-11-29) — ACS-298: the dashboard runs one reload at a time

Fixed: the dashboard runs one reload at a time; a burst of events costs two reloads, not one per event. A reload that gets no answer in 30 seconds is given up.

Adopt: nothing.

## PLACEHOLDER_VERSION (2026-11-29) — ACS-327: a limit over a named set of statuses

Added: a limit over a named set of statuses (`limits:` in the profile). A move into the set is refused when the set is full; a move inside it never is. A human's move is never refused. A refused return from an interrupt is deferred. A triggered move that only limits refuse, a named limit among them, is not an error of `acs poll`; a later run makes it, and `acs show` names the full limit under its transition.

Fixed: when one task finishes, the returns of the tasks that wait on it no longer share one free slot.

Fixed: `acs profile show --origin` puts the origin of an entry written in block style on that entry, not on the next one.

Adopt: nothing; a profile without `limits:` needs no change.

## PLACEHOLDER_VERSION (2026-11-29) — ACS-291: a session's line says which tool runs and for how long

Added: a session's line says which tool runs and for how long, from the moment the tool starts.

Adopt: run `acs hooks install` once on the machine. A dispatcher that the harness calls once for each event also needs these entries under `hooks` in `~/.claude/settings.json`, with the path of your dispatcher: `"PreToolUse": [ { "hooks": [ { "type": "command", "command": "~/.claude/scripts/hooks/dispatch.sh PreToolUse" } ] } ]`, and the same for `PostToolUseFailure`.

## PLACEHOLDER_VERSION (2026-11-29) — ACS-321: the role that recorded an assumption can withdraw it

Added: `acs withdraw ID SEQ NOTE` lets the role that recorded an assumption withdraw it while it is open; it leaves Needs you and stays in the history with its reason.

Added: the root rules tell each role to withdraw a default that no longer holds, so each running session gets a notice that its prompt changed.

Adopt: restart the dashboard, so that it knows the new event. A dashboard that did not restart shows a withdrawn assumption as open; an acknowledgement or a rejection from it changes nothing.

## PLACEHOLDER_VERSION (2026-11-29) — ACS-301: a command reads the log fewer times

Changed: a command that writes reads the log fewer times. `note`, `assume`, `link`, `approve`, `ack` and `reject` read it once, not four or more times. `create`, `edit`, `ask`, `answer` and `move` still read it more than once. `acs note` on a long log takes about a quarter of the time.

Adopt: nothing.

## PLACEHOLDER_VERSION (2026-11-29) — ACS-329: a prose file is a Go template

Added: a prose file is a Go template. It can hold a condition on the type, a label, the repository or a link of the session's task. `acs prompt --role TYPE --task ID` prints the prompt for a task.

Adopt: run acs check; a prose file that holds a literal {{ other than a placeholder (`{{project.NAME}}` or `{{setting.NAME}}`) must escape it.

## PLACEHOLDER_VERSION (2026-11-29) — ACS-314: a note belongs to one move of one task

Fixed: on the dashboard, a note typed for a move of one task no longer shows in the note box of another task's move.

Fixed: on the dashboard, a move under "Needs you" that needs a note opens its note box; it no longer sends at once with no note.

Changed: on the dashboard, the moves of a task under "Needs you" follow the order and the colours of the profile, as in the task tab.

Changed: on the dashboard, an unsent note of a move is dropped when its task changes status, so it cannot come back in a later round.

Adopt: nothing.

## PLACEHOLDER_VERSION (2026-11-29) — ACS-311: the dashboard's server opens a task's file link with the system's default application

Added: the dashboard opens a task's file link with the system's default application.

Adopt: nothing.

## PLACEHOLDER_VERSION (2026-11-29) — ACS-293: the dashboard shows a session whose process is gone within two seconds

Added: the dashboard shows a session whose process is gone within two seconds, not after the task's silence limit. `acs show` says it too.

Adopt: nothing.

## PLACEHOLDER_VERSION (2026-11-29) — ACS-322: acs check reports a script that does not exist

Added: `acs check` reports a check, probe, action or repository check script that the profile names and that does not exist.

Adopt: run acs check once; a project that names a missing script now fails it and must fix the path.

## PLACEHOLDER_VERSION (2026-11-28) — ACS-310: the start of a new dashboard page

Added: the start of a new dashboard page at `/next/`, beside the old one, which is unchanged.

Adopt: nothing.

## PLACEHOLDER_VERSION (2026-11-29) — ACS-308: an answer names the question it answers

Fixed: an answer sent from the dashboard names the question it answers, and is refused when that question was answered elsewhere in the meantime. `acs answer` takes `--question N` for the same.

Adopt: nothing.

## PLACEHOLDER_VERSION (2026-11-28) — ACS-290: a session that waits for a dialog shows within a second, with its kind and its tool

Changed: a session that waits for a permission, a plan approval or an answer to its own question shows within a second, not after 6 to 12 seconds, and the line says which and for which tool. A second report of a wait writes nothing when the session had no other event and used no tool in between. A tool use of the session also ends the task's waiting mark.

Adopt: run acs hooks install once on the machine. The harness must also run its hook dispatcher for `PermissionRequest`: register it in the harness settings, as the other events are, if it is not there (the entry is in [Sessions waiting for input](agents.md#sessions-waiting-for-input)).

## PLACEHOLDER_VERSION (2026-11-29) — ACS-319: acs dashboard --url prints the address of the project's dashboard

Added: `acs dashboard --url` prints the address of the project's dashboard and starts nothing.

Adopt: nothing.

## PLACEHOLDER_VERSION (2026-11-29) — ACS-296: the dashboard's list of tasks can be asked for only what changed since a sequence

Added: the dashboard's list of tasks can be asked for only what changed since a sequence.

Adopt: nothing.

## PLACEHOLDER_VERSION (2026-11-28) — ACS-282: each answer box and note box of the dashboard keeps its own text

Fixed: on the dashboard, text typed into the answer box of one question no longer appears in the answer box of another, and a note typed for one task no longer follows the selection to another task. An answer typed and not sent no longer appears under a later question of the same task: when its question is answered elsewhere, its box stays apart, marked, until you discard it. For this, each of the `questions` of `GET /api/needs-you` gains `sequence`, and `GET /api/tasks` and `GET /api/tasks/{id}` gain `question_sequence`.

Adopt: nothing.

## PLACEHOLDER_VERSION (2026-11-28) — ACS-300: a session's hook runs no notice

Fixed: a session's hook no longer consumes its stale-prompt notice, and no longer reads the whole log to look for one; a tool-use hook is about four times faster on a long log.

Adopt: nothing.

## PLACEHOLDER_VERSION (2026-11-27) — ACS-265: the end-to-end suite passes under machine load

The dashboard page now says how far it has drawn the log: `data-sequence` on `#live-status` holds that sequence, which the read endpoints send in `X-Acs-Sequence`. The page also drops a load that a newer load overtook, and loads again each time its stream connects. Every end-to-end step waits for it, every scenario that drives the fake cmux carries `@slow`, and the grouping and dependency view page objects read positions inside one retrying poll.

Adopt: nothing.

## PLACEHOLDER_VERSION (2026-11-28) — ACS-279: the dashboard's hub ignores the temporary file of a heartbeat write, so one heartbeat sends one refresh frame

Fixed: the dashboard no longer sends a second `refresh` frame when its poll lands in the middle of a heartbeat write; the hub ignores the temporary file of the write. The unit test of the heartbeat frame no longer fails under heavy machine load.

Adopt: nothing.

## PLACEHOLDER_VERSION (2026-11-28) — ACS-275: acs list composes each agent's prompt once per command

Fixed: acs list and the dashboard compose each agent's prompt once per command, not again for each task; on a board with 256 done tasks, acs list --all uses about 15% less user CPU.

Adopt: nothing.

## PLACEHOLDER_VERSION (2026-11-28) — ACS-278: the dashboard's restart watcher takes its timers from a field, so its tests do not race the clock under load

Fixed: the unit tests of the dashboard's restart watcher no longer depend on a fast machine; the watcher takes its timers from a field that the tests drive.

Adopt: nothing.

## PLACEHOLDER_VERSION (2026-11-27) — ACS-277: the dashboard links a task id only when it stands as a word of its own

Fixed: the dashboard no longer turns a task id inside a session name or a path into a task link; a copied name or path is the real one.

Adopt: nothing.

## PLACEHOLDER_VERSION (2026-11-26) — ACS-273: the dashboard's history shows a line's number once and the task id in bold, and a project session's turn says for the project

Fixed: the dashboard's task history and event panel show each line's number once and the task id in bold, not between asterisks; a project session's started session, started turn, queued prompt, finished turn, ended session and waiting lines say "for the project" instead of `on ****`, in `acs log` and on the dashboard.

Adopt: nothing.

## PLACEHOLDER_VERSION (2026-11-27) — ACS-274: a session is compared with the status it was spawned into after its task moves on

Fixed: a session no longer reads stale when its task moves to a status its role does not own, or waits in an interrupt; it is compared with the status it was spawned into, or the latest status of its role that a move woke it in. A session that `acs up` resumes or starts fresh while another role has the task gets that status's prompt, not every status of its role. A session that acknowledged under the old rule gets one more notice, and one `acs prompt --ack` clears it.

Adopt: nothing.

## PLACEHOLDER_VERSION (2026-11-26) — ACS-272: a session spawned into a status that two workflows share is not marked stale at its start

Fixed: a session spawned into a status that two workflows share is no longer marked stale at its start. The stale check, `acs show`, `acs prompt --diff` and `acs prompt --ack` compare against the prompt that a spawn hands the session. A session that acknowledged under the old rule gets one more notice, and one `acs prompt --ack` clears it.

When a task is in a status that the session's role does not own, such as after a move to the next role, the compared prompt now holds every status that the role owns.

Adopt: nothing.

## PLACEHOLDER_VERSION (2026-11-26) — ACS-269: a prompt submitted while a session's turn runs is recorded as a queued prompt

Changed: a prompt submitted while a session's turn runs is recorded as `session.prompt-queued`, not as a started turn; a queued wake pointer still confirms the wake. The history reads "a prompt was queued for AGENT on TASK: TEXT", and the session's state does not change. `acs up` counts a queued prompt as work, as it counts a started turn. A script that reads the log for `session.turn-started` no longer sees such a prompt.

Known limit: Claude Code runs no stop hook on an interrupt, so the first prompt after an interrupt is recorded as queued, although it starts a turn. After an interrupt at a permission prompt, the task also still shows that the session waits for the human, until the next stop or the agent's next event on the task.

Adopt: nothing.

## PLACEHOLDER_VERSION (2026-11-26) — ACS-267: acs prompt --status prints the workflow sections in one order on every run

Fixed: `acs prompt --status` prints the workflow sections in one order on every run, the order of the workflow names. In earlier versions, the order changed from run to run when more than one workflow had the status. The section that had the full text of a note also changed.

The same order applies to the stale-prompt check of a task session: the notice, `acs prompt --diff`, `acs prompt --ack` and the prompt state in `acs show`. This applies only to a status that more than one workflow has. In earlier versions, the notice could show again after `acs prompt --ack` with no change to the prompt. A session that did `acs prompt --ack` on such a status before the upgrade can get one more notice. Do `acs prompt --ack` again, and the order cannot cause the notice again.

Adopt: nothing.

## PLACEHOLDER_VERSION (2026-11-26) — ACS-259: ACS_UPDATE_GOLDEN survives the test environment's clear, so the golden files regenerate as their message says

The tests of the engine keep `ACS_UPDATE_GOLDEN` when they clear the `ACS_*` variables, so `ACS_UPDATE_GOLDEN=1 go test ./internal/board/` writes the composed-prompt golden files again. This changes only the tests of the repository; `acs` behaves as before.

Adopt: nothing.

## PLACEHOLDER_VERSION (2026-11-26) — ACS-256: ACS_STACKED_ON_BRANCH is the current base task's branch, so a restack reports the new base's branch

`ACS_STACKED_ON_BRANCH` is now the branch of the task that `stacked on` names, read when `acs` builds the environment. In earlier versions, it was the branch that the task started from. Because of this, a task that moved to another base with `acs edit --stacked-on` reported the new base's ID and the old base's branch. The variable is empty when the base task has no branch. `branch_from` in `acs show` keeps the recorded start.

One other case changes. If the branch of a base is gone from git, `branch.create` starts the task from an earlier base. The variable names the branch that the base task records, not that start. Because of this, origin possibly does not have the branch that the variable names. `examples/checks/dotfiles.sh` now compares with `origin/main` in that case.

Adopt: ACS_STACKED_ON_BRANCH now follows a restack. If your project has a copy of `checks/dotfiles.sh`, copy `examples/checks/dotfiles.sh` again. In each check that compares the pull request's base with `ACS_STACKED_ON_BRANCH`, skip the comparison when `origin` does not have that branch. In that case, skip also each fetch and ancestor test of the branch.

## PLACEHOLDER_VERSION (2026-11-26) — ACS-268: the profile names the recipients of the merged-base pointer

The coordinator's built-in prose no longer says to send each stacked task one pointer when a base task's work is merged. It says that the coordinator's status note for a finished task says which stacked tasks get a pointer and what the pointer carries.

Adopt: a profile with stacked tasks says in its done note which stacked tasks get the merged-base pointer, and what it carries; the personal library points every one.

## PLACEHOLDER_VERSION (2026-11-26) — ACS-260: the profile owns the words of the merged-base pointer

The coordinator's built-in prose no longer quotes the pointer to send when a base task's work is merged. It says to send each stacked task one pointer, and that the coordinator's status note for a finished task says what the pointer carries.

Adopt: a profile with stacked tasks writes the merged-base pointer in its done note for the coordinator; the personal library has it.

## PLACEHOLDER_VERSION (2026-11-26) — ACS-252: the root prose leaves the wake to the engine

The coordinator's built-in prose no longer asks it to wake a session after an answer, after a task's return from a wait, or after a move whose spawn found a live session: the engine wakes it. One case stays the coordinator's: a wake that failed. `acs move` and `acs answer` now print a `wake failed` line for it, because `acs wait` skips the caller's own events; for the events of others, the `action.ran` says `found` with a wake error.

Adopt: nothing; the coordinator's built-in prose no longer asks it to wake sessions the engine wakes.

## PLACEHOLDER_VERSION (2026-11-26) — ACS-248: a stacked task's session knows its base, and the root prose on a merged base points the owner to rebase

The environment of a stacked task's session now holds `ACS_STACKED_ON`, the ID of the base task, and `ACS_STACKED_ON_BRANCH`, the base branch. The coordinator's built-in prose no longer says that a merged base needs nothing: it sends the owner of the stacked task the pointer "base merged: fetch, rebase onto the default branch, hand over".

Adopt: nothing; a stacked task's session now carries ACS_STACKED_ON and ACS_STACKED_ON_BRANCH, and a profile's developer prose may use them.

## PLACEHOLDER_VERSION (2026-11-25) — ACS-246: the root prose on a newer acs points the architect, who makes the adopt task

When a newer binary is installed than a project adopted, the coordinator's built-in prose now sends the architect one pointer, "adopt acs VERSION", and the architect's built-in prose says to make that ops task and move it to `new`. A profile with no agent type `architect` keeps the old behaviour: the coordinator makes the task and proposes it. The binary now composes its own prose for an agent type named `architect` into the prompt of a profile that declares that name. A level of the profile that sets `prompt_mode: replace` removes it.

Adopt: nothing; a project with an architect sees the adopt task made by the architect from the coordinator's pointer.

## PLACEHOLDER_VERSION (2026-11-25) — ACS-241: a setting value that starts with ~/ is expanded to the home directory, as workdir is

When `acs.yaml` is read, each setting whose value is a string that starts with `~/` is expanded to the home directory of the user that runs `acs`. A check, an action, a probe and a prompt see the expanded path. Only a leading `~/` is expanded; a number, a boolean, `$HOME` and `~user` are left as written.

Adopt: nothing; a path setting may now be written with ~/.

## PLACEHOLDER_VERSION (2026-11-25) — ACS-232: a project setting reaches scripts and prose: a library declares it, acs.yaml supplies it

A profile can declare `settings:`, a map of a name to a one-line description, and `acs.yaml` can carry `settings:`, a map of the same names to a string, a number or a boolean. A check, a declared action and a trigger's probe get `ACS_SETTING_<NAME>` for each value, and a note or an agent file names one as `{{setting.NAME}}`. `acs check` refuses a declared setting that has no value, and warns about a value that has no declaration. A reference to a setting with no value fails the composition of a prompt.

Adopt: nothing; a library that needs a value declares it under settings: and the project supplies it in acs.yaml.

## PLACEHOLDER_VERSION (2026-11-25) — ACS-239: a workflow can be renamed: was: on a workflow reads a task recorded under the old name as that workflow

A workflow has a new key, `was: [old-name, ...]`. When the board loads, a task that the log records under a former name is read as the workflow that lists it, and every command shows the new name. The log is not rewritten: older events keep the old name, and the next event on such a task carries the new name, which wins on replay. A former name that is also a live workflow, or that two workflows claim, is a profile error. A name that is neither live nor former still stops the load.

Adopt: nothing unless a workflow is renamed; then add `was: [old-name]` to it, and point `task_types` at the new name.

## PLACEHOLDER_VERSION (2026-11-24) — ACS-231: acs check reads the moves the prose names and refuses one its role cannot run

`acs check` now reads every `acs move TASK STATUS` command in the prose files that a composed prompt includes: the agent files from the last level that sets `prompt_mode: replace`, the nearest note file for each status and role, and the owner's activity file when no level has a note file. It refuses a command when no transition that the role of the file may run leads to STATUS. A note file of one status counts only the transitions out of that status. The refusal names the file, the line, the role, the status and the statuses that the role may move to.

Adopt: nothing; run `acs check` once after the install, a refusal names the prose to fix.

## PLACEHOLDER_VERSION (2026-11-23) — ACS-230: a tab that cmux refuses to close as the last one closes the workspace

`agents.close` no longer fails when cmux answers `Cannot close the last surface` to the close of a tab. The listing that `agents.close` reads can still show a tab that the previous close just closed, so a task with two sessions in one workspace could fail on the second one. `agents.close` now closes the workspace instead and records `closed`. Any other cmux failure still fails the action.

Adopt: nothing.

## PLACEHOLDER_VERSION (2026-11-23) — ACS-229: a typed message is entered as its own keystroke, and the handoff request is confirmed by its turn

In cmux, a wake pointer or a handoff request is typed with `cmux send` and submitted a short pause later with `cmux send-key enter`, so the harness no longer takes the text and the Enter as one paste and leaves the text in the input box. The handoff request is now confirmed like a wake pointer: by the `session.turn-started` that it starts, with one Enter nudge. A request that starts no turn ends the wait after about 20 seconds, not after `--handoff-timeout`, and the replacement's first message says that the session did not take the request. A confirmed request still waits for the end of the turn.

Adopt: nothing.

## PLACEHOLDER_VERSION (2026-11-17) — ACS-228: a move into a status with instance: new closes the owner's live session and starts a fresh one

A move into a status whose `instance` is `new`, and `acs spawn` on a task in such a status, now close the live session of the status's owner on that task and start a fresh one. The engine first asks the live session for a handoff note, as it does for `--force-new`. A dead session of that owner is not resumed. A session of another role is not changed. `instance: reuse` and an unset `instance` behave as before.

Adopt: a profile that closed the previous session by hand with `agents.close` before `agent.spawn` into an `instance: new` status may drop the `agents.close`.

## PLACEHOLDER_VERSION (2026-11-17) — ACS-227: acs log reads a time window

`acs log` takes `--since TIME` and `--until TIME`. A time is a date, `2026-11-16` (midnight UTC), or an RFC 3339 time. `--until` is exclusive. With a time flag and no `-n`, the whole window prints; with no time flag, the 20 most recent events print as before.

Adopt: nothing.

## PLACEHOLDER_VERSION (2026-11-16) — ACS-226: the base text's found-work sentence defers to the profile's rule

The base text of every task role now says: report found work the way your profile says; when the profile says nothing about it, create a task. A profile whose prose routes found work through one role no longer contradicts the base.

Adopt: a profile whose prose routes found work through one role no longer contradicts the base; nothing to change in a profile.

## PLACEHOLDER_VERSION (2026-11-16) — ACS-225: the composed prompt says each generated entry once

A status entry that two workflows generate with the same text now appears once, under a heading that names both: `### awaiting-decision (delivery, operations)`. Entries that differ keep one block for each workflow. The decision interrupt's entry now says: when your question asks the human to move the task, they answer first, which returns the task, and then move it. `acs prompt --diff` shows a merged heading as one removed part and one added part.

Adopt: a project that copied the answer-first sentence into its own prose retires it.

## PLACEHOLDER_VERSION (2026-11-16) — ACS-222: the engine asks a live session for a handoff note before it replaces or closes it

In cmux, `acs spawn --force-new`, the `agents.close` action and the close of a dead session whose harness still runs first type one message into the live session: write a `handoff:` note on the task, then end the turn. Every entry point that loads the project asks, and `agents.close` asks all live sessions at once. The engine waits for a `session.stopped` or `session.waiting` (blocked on a prompt) of that session, up to `--handoff-timeout` (default `2m`; `0` sends nothing), and the replacement's first message names the note's sequence or says that none came. `acs start` accepts the flag and sends no request.

Adopt: nothing.

## PLACEHOLDER_VERSION (2026-11-04) — ACS-220: branch.create keeps the remote-tracking branch of a task that is not done

`branch.create` fetches `origin` and prunes the remote-tracking branches that `origin` deleted, except the branch of a task that is not in a final status. Its `action.ran` note names each ref it kept. `worktree.remove` says "(on origin/main; origin/X is gone)" for a branch whose own ref is gone and whose commits are on `origin`'s default branch.

Adopt: nothing.

## PLACEHOLDER_VERSION (2026-11-04) — ACS-219: worktree.remove accepts a pushed tip that the remote has since rewritten or merged

`worktree.remove` no longer refuses a branch whose tip `origin` once held (the reflog of `origin/<branch>`) or whose tip is on `origin`'s default branch. It still refuses a tip that `origin` never saw.

Adopt: nothing.

## PLACEHOLDER_VERSION (2026-11-02) — ACS-215: ACS_STACKED_ON_BRANCH is the branch a stacked task started from

`branch.create` records the branch a stacked task started from (`branch_from` in `acs show -o json`; `acs show` prints `branch NAME (from FROM)`). `ACS_STACKED_ON_BRANCH` is that branch while the base is open, so it is the branch the task's PR targets; a task with no recorded start gets the base's own branch, as before.

Adopt: nothing, unless a check of the project reads `ACS_STACKED_ON_BRANCH` as the base's own branch and not as the PR target.

## PLACEHOLDER_VERSION (2026-11-02) — ACS-214: a stacked PR follows its base into main

`branch.create` starts a stacked task from the nearest base up the stack whose branch still exists on `origin` or locally, else from the default branch, and the `action.ran` note says which and why. It fetches with `--prune`. The `stacked_on: branched` validator passes for a base in a done status. The `github-pr-merged.sh` probe exits 2, with one line on stderr, for a PR that merged onto a branch that the default branch does not contain.

Adopt: turn on "automatically delete head branches" in each repository the project maps (`gh api -X PATCH repos/OWNER/REPO -F delete_branch_on_merge=true`), and replace the project's copy of `triggers/github-pr-merged.sh` with `examples/personal/triggers/github-pr-merged.sh`.

## PLACEHOLDER_VERSION (2026-11-02) — ACS-216: the replay line says that it sends, not "reset it first"

The line that `acs otel --replay` prints on stderr is now `replay: sending the whole history now; a store that already holds it will count every span twice in its metrics`. The old line ended with "reset it first", which read as a refusal. The command never checked the store. The exit code and the flow are as before.

Adopt: nothing.

## PLACEHOLDER_VERSION (2026-10-30) — ACS-213: worktree.create checks out an existing remote branch named by a branch link

A task with a link `branch` and no branch of its own gets a worktree on that existing branch of `origin`: `worktree.create` fetches it, checks it out at `<worktrees>/<TASK-ID>` on a local branch of the same name that tracks `origin/<name>`, and records `workdir` and `branch`. `worktree.remove` is as before. A task that has a branch of its own uses it.

Adopt: nothing. A profile that wants a worktree on an existing branch sets the link before `worktree.create`: `acs link ID branch <name>`.

## PLACEHOLDER_VERSION (2026-10-28) — ACS-212: a replay says what it does to a store that has the history

`acs otel --replay` prints one line on stderr before it sends: a store that already holds these spans counts each copy in the metrics it derives. A backend shows one copy of a re-sent span in the trace view, and a metrics generator counts each copy. The exit code and the rest are as before.

Adopt: before `acs otel --replay`, reset the trace store, or its metrics count every copy.

## PLACEHOLDER_VERSION (2026-10-28) — ACS-211: agent.spawn does not find the session that agents.close closed in the same move

A transition whose actions are `[agents.close, agent.spawn]` closed the idle session of the target owner and then found the same session alive, woke it, and failed: the task sat in its new status with no agent. Now an action sees the sessions that the actions before it in the same move closed, so `agent.spawn` starts a new session. The caller's own session is still found.

Adopt: nothing.

## PLACEHOLDER_VERSION (2026-10-28) — ACS-210: closed and ended sessions are one line with a count

The chip and the task tab of the dashboard show a session that is `closed` or `ended` in a group: one line for each agent type and state, with a count, for example `writer · closed ×10`. These lines come after the lines of the sessions that may still run. A group of one session keeps its own wording, with no count. The task tab opens a group to its sessions with their messages. A `stopped` session keeps a line of its own.

Adopt: nothing

## PLACEHOLDER_VERSION (2026-10-27) — ACS-208: the move into a final status is a stay of its own

The exporter now sends a span named by the final status (`done` or `dropped`) for the move into it: a child of the root, it starts and ends at the time of the move, and carries `acs.status`, `acs.status.category`, `acs.status.owner`, `acs.actor`, the event sequences and `acs.task.lead_time_ms`, the length of the root in milliseconds. It has no `acs.transition`. TraceQL metrics put a span in the time step where it starts, so a count of these spans is the tasks finished by day, and a quantile of the attribute is the lead time on the day of the finish. The root starts at the creation of the task, which is why it cannot count finishes.

Adopt: run `acs otel --once --replay` once, so that the history gains its final stays; a dashboard that counts finished tasks counts `{span.acs.status.category="done"}`.

## PLACEHOLDER_VERSION (2026-10-26) — ACS-203: a cmux workspace that closed after the listing is replaced

`acs` lists the cmux workspaces once before it opens a session. When the workspace of the task closed after that listing, cmux answers that it is not found to the rename, the description or the new tab. Before, the move that started the session failed. Now the session starts in a new workspace in the same call. Any other cmux error still fails the move.

Adopt: nothing.

## PLACEHOLDER_VERSION (2026-10-26) — ACS-201: Claude Code joins the task trace by attribute, not by `TRACEPARENT`, in an interactive session

The entry of ACS-182 says that Claude Code nests its spans under `TRACEPARENT`. That holds for `claude -p` and SDK sessions only, which is what the hand check ran. An interactive session ignores an inbound `TRACEPARENT` by design, and every agent session is interactive, so its spans are in traces of their own, one for each prompt. They join the task by attribute: `acs.task.id` and `acs.agent` are on every Claude Code span, metric and event, and `session.id` equals the `acs.session.id` of the session span. The launcher still sets `TRACEPARENT`. Only the docs change.

Adopt: nothing.

## PLACEHOLDER_VERSION (2026-10-26) — ACS-198: every span of a task trace names its task

Every span of a task trace now carries `acs.task.id`, `acs.task.type` and `acs.task.workflow`: the stays, the interrupts, the sessions and the turns, and not only the root. A search by task finds the spans of a task that is still running, before its root exists. The title, the priority and the labels stay on the root.

Adopt: run `acs otel --once --replay` once, if the project wants the attributes on the spans that it sent before.

## PLACEHOLDER_VERSION (2026-10-24) — ACS-191: two dashboard scenarios no longer flake

The scenarios "a refused move shows the engine's words under the button" and "grouping by status boxes the tasks by their status" read the page before it had caught up with the CLI, which moved or created the task after the page opened. The first compared the task's chip with a stale status; the second read the position of a chip that the page had not drawn yet. The steps now wait for the chip. Only the end-to-end suite changes.

Adopt: nothing.

## PLACEHOLDER_VERSION (2026-10-24) — ACS-192: worktree.remove works on a bare repository

`worktree.remove` finds the repository of a worktree from its git common directory. The parent of that directory is the repository only when it is a working tree of the same repository. Otherwise the git directory itself is the repository: a bare repository, a mirror clone, or a yadm repository. Before, `acs` always used the parent, and the action failed with "not a git repository". When git finds no repository from the worktree, the action still falls back to the repository of the task.

Adopt: nothing.

## PLACEHOLDER_VERSION (2026-10-24) — ACS-188: a move on a task in an interrupt says to answer first

`acs move` on a task that waits on a decision (`awaiting-decision`) is refused with: answer it first with `acs answer ID "<text>"`, which returns the task to the status it was in; then move it. On a task that waits on another task, the refusal says that it returns on its own. The list of possible transitions goes from these two refusals. `acs show` prints the same line under `transitions for <actor>` in place of the list.

Adopt: nothing.

## PLACEHOLDER_VERSION (2026-10-24) — ACS-181: acs otel --logs sends every event of a task as an OTel log record

`acs otel --logs`, or `otel: {logs: true}` in `acs.yaml`, also sends every event whose subject is a task as an OTLP log record, with the trace ID of the task and the ID of the span the event falls in (the open stay, interrupt, session or turn). A backend's logs view then shows a task live, event by event, while its spans are still open. The records go to `/v1/logs` of the same endpoint, share the cursor of the spans, and are sent once; `--replay` sends them again. Logs are off unless one of the two is set, because a backend may bill them apart from traces. With only `OTEL_EXPORTER_OTLP_TRACES_ENDPOINT` set, `--logs` exits 2.

Adopt: to get the live timeline, add `logs: true` under `otel:` in `acs.yaml` and restart `acs otel`. Records and spans share one cursor, so turning logs on sends records only for events after the cursor; `acs otel --replay` sends the older ones, and all the spans again too. Otherwise nothing.

## PLACEHOLDER_VERSION (2026-10-24) — ACS-182: the harness joins the task trace

The launcher of every session now exports `OTEL_RESOURCE_ATTRIBUTES` (`acs.project`, `acs.task.id`, `acs.agent`; a project session has no task id) and, for a task session, `TRACEPARENT` with the trace of the task and the span of the stay in which the session starts. Claude Code puts the attributes on its metrics, log events and spans, and nests its spans under `TRACEPARENT`, so they filter by task and join the task's trace. The span ID of a stay is now a hash of the trace and the ordinal of the stay, not of the sequence of the opening event, because the launcher is written before the move into the stay is logged. A trace that an earlier `acs otel` sent has other stay IDs: send it again with `acs otel --replay` if the backend must show one trace.

Adopt: nothing. Sessions that start after the install carry the variables; running ones, at their next resume.

## PLACEHOLDER_VERSION (2026-10-24) — ACS-186: a harness run that a session starts itself is not a session

A hook whose nearest harness ancestor is not the process `ACS_HARNESS_PID` names, when that process is a further ancestor, records nothing. So a `claude -p` that a session runs adds no session, turn or stop to its task, and the real session keeps its window on the chip. Rows that earlier versions recorded stay in the log.

Adopt: nothing.

## PLACEHOLDER_VERSION (2026-10-24) — ACS-185: repo-check runs the repository's own check at the hand-over

The new validator `repo-check: true` runs the check that the task's repository declares: `check:` in its entry under `repos:` in `acs.yaml`, else the top-level `check:` of `acs.yaml` for a task on the project's own repository, else `make check`. It runs in the same directory, with the same environment and time limit, as a `check:` validator. `acs show` prints `repo-check: COMMAND runs at the time of the move`. `acs check` refuses a `repo-check` value other than `true`.

Adopt: nothing. A project that wants a hand-over to run a check other than `make check` replaces `{check: make check}` with `{repo-check: true}` in its hand-over, and adds `check:` to the entry of each repository under `repos:` in `acs.yaml`, or a top-level `check:` for the project's own. A repository with no `make check` needs the `check:`.

## PLACEHOLDER_VERSION (2026-10-24) — ACS-180: acs otel exports every task as an OpenTelemetry trace

`acs otel [--once] [--replay]` derives OpenTelemetry spans from the event log and sends them live to any OTLP/HTTP endpoint. One task is one trace: the root span runs from the task's creation to its final status, and a span for each stay in a status, each interrupt, each session and each turn nests inside. Notes and assumptions are span events, and blockers are span links. The command reads the log and never writes to it. The IDs come from the log, so `--replay` re-sends the same spans. The endpoint is the standard `OTEL_EXPORTER_OTLP_*` variables, or `otel: {endpoint: URL}` in `acs.yaml`; only `http/protobuf` is supported. `acs up` gains a line for `otel` after the dashboard's, and a flag `--no-otel`: it is `skipped: not configured`, `alive` or `started`.

Adopt: set `OTEL_EXPORTER_OTLP_ENDPOINT` (and `OTEL_EXPORTER_OTLP_HEADERS` if the backend needs them) in the shell that runs `acs up`, or add `otel: {endpoint: URL}` to `acs.yaml`; `acs up` then runs the exporter. The header never goes into `acs.yaml`. A project that sets nothing is unchanged.

## PLACEHOLDER_VERSION (2026-10-24) — ACS-179: cmux shows a task as one workspace and each session as a tab

In cmux, all the sessions of a task now open as tabs of one workspace. The workspace is titled with the task's emoji and id, for example `🕸️ ACS-12`, and its description is the task's title. Each tab is named by the agent type of its session. The project's own sessions, and the dashboard, share one project workspace, titled with the project's emoji and name, as the tabs `coordinator`, `dashboard` and so on. A new session finds its place by the workspace title and the tab name; two tabs with the same name, or two workspaces with the same title, make acs refuse and name them. A workspace in the old shape (`ACS-12 developer`) is left alone while its session runs, and converts when the session is dead: acs closes it and opens the session again as a tab. The Terminal.app backend does not change.

Adopt: a project that runs sessions in cmux sees its next sessions open as tabs; existing workspaces convert as their sessions end.

## PLACEHOLDER_VERSION (2026-10-23) — ACS-178: the dashboard groups the dependency view by any property of a task

The row `group by` of the dependency view now offers the same properties as the filter, except `id`: `status`, `category`, `type`, `workflow`, `needs-you` and `priority`, and every label. They mix in any order, so a status box nests inside each initiative box. A box is titled by the value, except `needs you` and `does not need you`, `P3` and `no priority`, and `finished` for the done category. A task moves between boxes without a reload. The address spells the properties, for example `group=label:initiative,status`. A bare name from an older link or from the stored choice is read as a label. Restart `acs dashboard` and reload the page.

Adopt: nothing.

## PLACEHOLDER_VERSION (2026-10-23) — ACS-177: the dashboard filters by any property of a task

The filter bar now holds the properties `id`, `status`, `category`, `type`, `workflow`, `needs-you` and `priority`, beside the labels. A property is a chip with the same dropdown as a label. Values of one property combine as an OR, and properties combine as an AND. The filter narrows the chips of both views, the Needs you panel and the event panel. The category `done` reads `finished` in the filter and in the address. The search box of the `id` dropdown accepts a list of ids, pasted or typed and confirmed with Enter. The address gains one parameter for each fixed property, for example `status=new,parked`; `label=` stays as before.

The dashboard also no longer loses an event that a page request reads just before the poll loop does. Restart `acs dashboard` and reload the page.

Adopt: nothing.

## PLACEHOLDER_VERSION (2026-10-23) — ACS-176: an only-this button on a filter dropdown row

Each row of a filter dropdown has an `only this` button, shown on hover or keyboard focus. A click selects that value alone and deselects every other value of the property. Restart `acs dashboard` and reload the page.

Adopt: nothing.

## PLACEHOLDER_VERSION (2026-10-21) — ACS-175: a grouping box pads its content equally

In the dependency view, a box now has the same gap on its left, its right and its bottom. Its title no longer widens the left gap; it sits in the top padding, and a box is at least as wide as its title. Restart `acs dashboard` and reload the page.

Adopt: nothing.

## PLACEHOLDER_VERSION (2026-10-21) — ACS-174: finished tasks within N hops in the dependency view

In the dependency view, the `show finished` toggle becomes `finished within [N] hops`, with the buttons `none` and `all`. A finished task shows, muted, when it lies within N hops of open work, through finished tasks; a dropped task never shows. The default is 1, which is the earlier picture. The choice is kept in the browser and in the `finished=` parameter of the address. Restart `acs dashboard` and reload the page.

Adopt: nothing.

## PLACEHOLDER_VERSION (2026-10-21) — ACS-173: boxes by labels in the dependency view

In the dependency view, a row `group by` lets the human pick label names in an order. The graph then nests the chips in titled boxes, one box for each value, box inside box in that order. The order is kept in the browser and in the `group=` parameter of the address, and it works with the label filter. Restart `acs dashboard` and reload the page.

Adopt: nothing.

## PLACEHOLDER_VERSION (2026-10-21) — ACS-172: the dashboard opens on a dependency view

The dashboard has a second view: every shown task as a chip in one graph of what blocks what, left to right as a timeline, laid out by ELK in a web worker. It is the view a fresh browser opens on. A header control switches to the workflow view and back; the choice is kept in the browser and in the `view=` parameter of the address. Done tasks show only where they touch open work, and `show finished` shows them all. The binary embeds `elkjs` 0.9.3 under `static/vendor/`. Restart `acs dashboard` and reload the page.

Adopt: nothing.

## PLACEHOLDER_VERSION (2026-10-20) — ACS-170: end-to-end scenarios for the task tab of the dashboard

`e2e/features/dashboard/task-tab.feature` specifies the task tab: the body,
the moves, the notes, force, answers, assumptions, the priority, refusals
and the caret across redraws. Each write is checked on the page and with
`acs show`.

Adopt: nothing.

## PLACEHOLDER_VERSION (2026-10-20) — ACS-171: the dashboard's graph and right column are two panes

The page no longer scrolls. The graph and the right column fill the space between the header and the event bar, and each scrolls on its own. The resize handle of the right column runs the whole height of the column. The header is no longer sticky. At phone width the page scrolls as one, as before. Restart `acs dashboard` and reload the page.

Adopt: nothing.

## PLACEHOLDER_VERSION (2026-10-20) — ACS-169: end-to-end scenarios for the picture of the dashboard

`e2e/features/dashboard/picture.feature` specifies the layered graphs, the
chips, the shelf, interrupts, emojis, the done list, selection, the two tabs
and the deep links. The fixture profile of the suite has two workflows, a
trigger that never fires, a passing check and a failing check.

Adopt: nothing.

## PLACEHOLDER_VERSION (2026-10-20) — ACS-167: end-to-end tests with Playwright and Gherkin

Behavior is specified as Gherkin scenarios in `e2e/features/` and run by
Playwright. `make test-unit` is the old `make test`, `make test-e2e` runs the
scenarios, and `make test` runs both, so `make check` and the pre-push hook
run them too.

Adopt: nothing; the first `make test-e2e` in a clone sets itself up (Node and npm must be installed).

## PLACEHOLDER_VERSION (2026-10-20) — ACS-165: the repository checks itself

`make lint` runs golangci-lint with `.golangci.yml`; `make check` runs it.
`make hooks` sets `core.hooksPath` to `.githooks`, whose `pre-push` runs
`make lint test`. A development build that serves a project with `fixture:
true` now runs `acs dashboard` from an agent's shell; every other case
refuses as before.

Adopt: run `make hooks` once in each clone of the repository; nothing in a profile.

## PLACEHOLDER_VERSION (2026-10-06) — ACS-164: a session with no recorded process is looked up by its name

`acs up` and `acs spawn` no longer call a session alive because the log
recorded no process for it. They look for a running process of the harness
whose arguments carry the session's name (`--name NAME` for Claude Code).
None found means dead, and the session is resumed. The same lookup is a
second net when a recorded process is gone. The lines say why: `alive
(process 1234)`, `alive (found by name)`, `resumed (no process ran for
it)`. Harnesses gain one method, `IsSessionProcess`.

Adopt: nothing; sessions started before the pid was recorded are now resumed.

## PLACEHOLDER_VERSION (2026-10-05) — ACS-162: acs up brings back every session of the project, and the dashboard

`acs up [--dry-run] [--no-dashboard]` is for a human, inside cmux, after a
restart. It resumes every session that acs did not close: the coordinator
(started fresh if the project never had one), the other project agents, and
every agent type with a session on a task that is not done. It resumes with
the decision of `acs start` and `acs spawn`, under the same lock. A session
that has work now gets the restored pointer; an idle one gets no message. A
session that runs with work and no turn since it came up is woken. One
failure does not stop the rest, and the exit status is not zero when any
line failed. The dashboard runs in its own window in the project's group,
unless it already answers on its port.

Adopt: nothing in the profile; tell the human that acs up replaces acs start and acs dashboard after a restart.

## PLACEHOLDER_VERSION (2026-10-05) — ACS-163: arrowheads show again

The dashboard redraw no longer deletes the arrowhead triangles, and the style for the arrows no longer turns the triangles into hollow outlines.

Adopt: nothing; arrowheads show again.

## PLACEHOLDER_VERSION (2026-10-05) — ACS-160: dependencies draw as a network diagram

The dashboard draws each dependency as an arrow from the right edge of the task that goes first. A `blocked_by` arrow lands on the left edge of the dependent task ("cannot start before it ends"). An `after` arrow, and a stack, loop out to the right and land on its right edge ("cannot end before it ends"). The dash for a stack is gone. The legend shows both kinds.

Adopt: nothing.

## PLACEHOLDER_VERSION (2026-10-05) — ACS-161: a session whose process died is resumed, in a new window at the same place

`acs start` and `acs spawn` (and the `agent.spawn` action) share one
decision, made from the harness process, not from the window. A session that
is not closed by acs, and whose process is gone or whose hook session
ended with any reason, is resumed with the harness's own resume, in a new
window at the old place; the workspaces with its title close first. A
resume that sends no `session.started` within 30 seconds falls back to a
fresh session, with a note. A session that cmux or a human resumed is
recognized: its start hook finds the harness among its ancestors and
records the process. `session.spawned` carries `resumed` and the session
ID for a task too, and `acs show` prints "resumed". The `agent.spawn`
result can read `found dead, resumed`. The "found (was REF)" result of an
`instance: reuse` status is gone: an ended session is resumed. The built-in
prose of the coordinator, the task agent and the project agent changes.

Adopt: nothing; a session whose process died is resumed by acs start and acs spawn.

## PLACEHOLDER_VERSION (2026-10-05) — ACS-159: a task finishes after other tasks finish, across workflows and repositories

A task carries an after list: `acs create --after IDS`, `acs edit --after
IDS`, `--add-after ID` and `--remove-after ID`. The tasks may be in any
workflow and any repository; no branch is involved. One validator,
`after: done`, passes when every task in the list, and the stacking base,
is in a done status (a dropped task counts). `stacked_on: done` is an alias
of it. No chain of `blocked_by`, `after` and `stacked_on` edges can cycle.
When an awaited task reaches a done status, each task that lists it gets a
note by `system`. Checks, probes and declared actions get `ACS_AFTER` and
`ACS_AFTER_REMAINING`. `acs show` prints "after" and "awaited by", and
`acs list --where after=ID` filters. The dashboard task view carries
`after` and `awaited_by`. The coordinator prose gains a paragraph on an
awaited task that ends.

Adopt: optional; put `after: done` on the moves into `done` and accepted (it
covers `stacked_on: done` too); the flags and environment exist regardless.

## PLACEHOLDER_VERSION (2026-10-02) — ACS-158: a task can stack on another

A task can be stacked on one other task, as a stacked pull request is:
`acs create --stacked-on ID`, `acs edit --stacked-on ID` or `--unstack`.
Two validators hold a stack: `stacked_on: branched` passes when the base has
a branch, and `stacked_on: done` passes when the base is done. `branch.create`
makes a stacked task's branch from the base's branch. Checks, probes and
declared actions get `ACS_STACKED_ON`, `ACS_STACKED_ON_BRANCH`,
`ACS_STACKED_ON_STATUS` and `ACS_STACKED_BY`. When a base reaches a done
status, each task stacked on it gets a note by `system`. The dashboard draws
a stack as a dashed line, and the task tab lists "stacked on" and "stacked
by". The base prose of the task agent and the coordinator gains a paragraph
on stacks.

Adopt: optional; to hold a stack, add `stacked_on: branched` to the start move
and `stacked_on: done` to the moves into `done` and accepted; the flags and
the environment exist regardless.

## PLACEHOLDER_VERSION (2026-10-02) — ACS-157: notes, questions, assumptions and messages render as markdown, code blocks have a copy button

Every text an agent writes on the board renders as markdown on the
dashboard: a note, a question, an answer, an assumption, a waiting
message, a stop tail, the needs line and the excerpt. A single newline is
a line break. Every code block has a "copy" button. `acs note`, `ask`,
`answer`, `assume` and `reject` take `--file F` (`-` for standard input)
in place of `TEXT`. The base prose of the task agent and the project agent
gains a paragraph that tells the agent to write that way.

Adopt: nothing; the base prose changed with the binary, so each session
sees the prompt-changed notice at its next command.

## PLACEHOLDER_VERSION (2026-10-01) — ACS-156: the done list runs newest first and each task number opens the task in the side tab

The list under a done status in the dashboard shows the newest task first.
Each task id in it is a button that selects the task and shows its tab,
as a chip click does.

Adopt: nothing.

## PLACEHOLDER_VERSION (2026-10-01) — ACS-155: a human rejects an assumption with a note

`acs reject ID SEQ NOTE` (and the dashboard's "reject" button beside each
"acknowledge", `POST /api/tasks/{id}/reject`) closes an open assumption
with a required note. The event `task.assumption-rejected` is a waking
event for the coordinator. It moves nothing and starts nothing.

Adopt: the coordinator's brief gains the rejection rule; nothing else.
Add this paragraph after the item on "scope change:" notes: "On
`task.assumption-rejected`, read the note and the task's status, then
choose. (1) The consequence fits inside the task's scope and the task is
not done: edit the task (`acs edit`) or write a `scope change:` note, and
relay it to the task's owner at the next natural point. (2) The
consequence needs a design (a follow-up task, a change of scope, or the
task is done): if the profile names an architect agent type, send it the
pointer `ACS-N: assumption #S rejected: <note>` and leave the rest to it;
if not, create the follow-up task yourself in `draft`, with the note as its
reason, and propose it to the human." The architect's brief gains one
sentence under "Two channels": on that pointer, shape a task that aligns
what is delivered with the rejection; a done task is not reopened, its
follow-up carries the change.

## PLACEHOLDER_VERSION (2026-10-01) — ACS-154: session state is live and accurate

A new turn (`session.turn-started`) sets a session's state to `started`
until a stop, a wait or an end. A new hook event, `tool-use`, runs after
each tool call. It writes no event: it writes the time and the tool name
into the session's file under `prompts/sessions`. A tool use that is newer
than the session's last hook event makes the session "running", and the
task is not stale. The dashboard shows "running · 12s ago", marks a stale
task "silent 25m" on its chip and in its task tab, and lists it under
"Silent" in the Needs-you column. `acs show` prints the last activity.

Adopt: run `acs hooks install` (it adds a PostToolUse drop-in); nothing else.

## PLACEHOLDER_VERSION (2026-10-01) — ACS-151: the dashboard reloads the project when its profile changes

The dashboard stats `acs.yaml`, the profile and every profile it extends,
beside the log. When one changed, it loads the project again and sends the
stream frame `event: project`; the page redraws limits, roles and
transitions. A load that fails keeps the last good project and logs one
warning for each distinct error.

Adopt: nothing; a running dashboard follows profile changes.

## PLACEHOLDER_VERSION (2026-10-01) — ACS-153: any actor edits a task in any status

`acs edit` no longer refuses by status category or by actor. Any actor
edits the title, the body, the blockers, the priority or the labels of a
task in any status except a `done` one, which is refused in every field.
An edit by an actor that does not own the status records an override. An
edit of the title, the body or the blockers of a task that is not in a
`todo` status wakes the coordinator (`acs wait`); a priority or label edit
stays quiet.

Adopt: the prose that tells an agent it cannot edit a started task is
stale; the `scope change:` note still works and is still relayed.

## PLACEHOLDER_VERSION (2026-09-30) — ACS-149: acs wait reports a stale task

`acs wait` ends, and prints a `stale:` line, when a task in a status that
a task-scope agent type owns has had no event for longer than that type's
`stale_after` and its session is idle, ended, gone or absent. A session
that is mid-turn is never stale. Each silence is reported once. `acs list
--stale` lists the same tasks. The agent field `stale_after` is a
duration; the default is `20m`.

Adopt: optional; add `stale_after` per agent type to tune the 20m default.

## PLACEHOLDER_VERSION (2026-09-30) — ACS-150: a typed wake is confirmed delivered

`acs hook` accepts a new event, `turn-start`, and records
`session.turn-started` (the first line of the prompt, at most 120
characters); `acs wait` does not count it as waking. After `agent.spawn`
types the wake into a found session, it waits up to 10 seconds for a
`session.turn-started` from that session with the wake text. On cmux, if
none comes and the text sits unsent in the input box, it sends one
Enter and waits again. It reports "found and woken" only after the turn
started; otherwise "found" with `wake_error` "wake not confirmed within
10s", which the coordinator already treats as a wake error.

Adopt: the hook drop-in gains a UserPromptSubmit line; run acs hooks install.

## PLACEHOLDER_VERSION (2026-09-30) — ACS-148: a found session is verified alive before agent.spawn reports it found

The launcher script exports `ACS_HARNESS_PID`, and the `session.started`
hook event records that pid and its start time. Before `acs spawn` or
`agent.spawn` reports a session as found, it checks the pid. If the
harness has exited, it records `session.ended` (reason `gone`), closes the
workspace, and starts a new session; `agent.spawn` reports `found dead,
restarted`.

Adopt: nothing; sessions started before this version have no pid and are treated as before.
## PLACEHOLDER_VERSION (2026-09-30) — ACS-147: a task waiting in an interrupt holds no slot

A task that waits in an interrupt no longer counts against the limit of
its agent type, so a chain of tasks that wait on each other cannot fill
the limit and stop all work. The return of such a task is an entry into
the status it asked from, and the limit checks it, except for a human's
`acs answer`. When the limit refuses the return, the engine records a
`task.return-deferred` event, the task stays in its interrupt, and
`acs show` and the dashboard say "returns to STATUS when a AGENT slot
frees". The engine runs the deferred returns, in order, after a command
that leaves an owner's status and in each `acs poll` run.

Adopt: nothing; a waiting task no longer holds a slot, and a deferred
return records `task.return-deferred`.

## PLACEHOLDER_VERSION (2026-09-30) — ACS-146: task details are a tab beside Needs you, not a drawer over the page

In the dashboard, the details of a selected task are a tab in the right
column, beside "Needs you", and no longer a drawer over the page. Nothing
covers the graph, so the workflows scroll while a task is open. A click on
a chip selects it and shows its tab; a second click on it deselects it and
returns the column to Needs you. The column has one width, and its drag
handle resizes both tabs. The `drawer=0` query parameter is gone.

Adopt: nothing; the stored drawer width is ignored.

## PLACEHOLDER_VERSION (2026-09-29) — ACS-144: move buttons are grouped by the status they lead to

In the dashboard, the move buttons of a task (in the task details and in a
Needs-you item) are grouped under a heading that names the status they
lead to, in the workflow's status order. A button keeps the name of its
transition.

Adopt: nothing.

## PLACEHOLDER_VERSION (2026-09-29) — ACS-143: the label filter applies to the Needs-you panel

The dashboard's label filter now also narrows the "Needs you" panel: a
waiting item, a question or an owned task whose task does not match the
filter is left out, and a line at the top of the panel says how many
items the filter hides, with a "clear" link. Unwatched items always show.
The tab title's count and the header's counts do not follow the filter.

Adopt: nothing.

## PLACEHOLDER_VERSION (2026-09-29) — ACS-145: a note or answer box keeps keyboard focus and caret across redraws

Fixed: in the dashboard, a note box, an answer box, the priority box and
the label filter's query field keep keyboard focus and the caret when the
page redraws. Before, a board event rebuilt the box and the human had to
click into it again. When the box is gone after a redraw, nothing takes
focus.

Adopt: nothing.

## PLACEHOLDER_VERSION (2026-09-29) — ACS-142: worktree.remove measures unpushed work, not the upstream

Fixed: `worktree.remove` no longer refuses a branch that has no `origin`
branch and no commits of its own; it removes the worktree and the branch.
It refuses only when the branch has commits that are not on `origin`, and
its error names the count and the ref it compared against. Also fixed: a
check or action whose task workdir no longer exists on disk runs in the
repository workdir instead of failing.

Adopt: nothing.

## PLACEHOLDER_VERSION (2026-09-28) — ACS-140: agent.spawn wakes a session it only found, and a return from a wait runs the target status's spawn action

`agent.spawn`, finding a session already running instead of starting one,
now delivers it a wake — a fixed pointer naming the task and its new
status — on a backend that can type into it (cmux). Its own `action.ran`
says "found and woken" once delivery succeeds, or plain "found", with the
failure on `wake_error`, once it does not; either way the move still
succeeds. A task's automatic return from `awaiting-task` or
`awaiting-decision`, and an explicit `acs answer`, now run the target
status's own `agent.spawn` first, exactly as a transition into it would.

Adopt: nothing; a coordinator rule that wakes found sessions by hand can
be removed.

## PLACEHOLDER_VERSION (2026-09-29) — ACS-141: a "Waiting for input" item carries a jump-to-window button

Each item under "Waiting for input" in the Needs-you panel now has a
"jump to window" button beside its task link. It raises that agent's own
window without opening the drawer, and a refused jump shows its text under
the item. A "no wait armed" item has the same button.

Adopt: nothing; the page redraws on the next load.

## PLACEHOLDER_VERSION (2026-09-28) — ACS-138: the dashboard renders every workflow the way it renders the first: no compact mode

Every workflow's graph now renders the same way: the same heading size,
and every chip with its own title, whether it is the first workflow on
the page or not. The compact mode a second workflow used to draw in —
a smaller heading, chips with no title, narrower columns and tighter
lanes — is gone.

Adopt: nothing; the page redraws on the next load.

## PLACEHOLDER_VERSION (2026-09-27) — ACS-134: a hook without the environment finds its session by id

A `session-start` hook, with `ACS_BOARD` and `ACS_AGENT` present, now
writes a small record of itself under `prompts/sessions`: its agent
type, its board, its task, and the project's own name, one file per
session ID. A later hook of the same session, resumed by hand with
either variable missing, reads that record instead. It then records the
event as before. `session-end` removes the record again, and `acs
check` sweeps one that a session left behind, one that ended but did not
remove its own.

The drop-in scripts `acs hooks install` writes no longer guard on the
environment themselves. They always run `acs hook EVENT`, and let it
decide. `acs hooks status` reports an old-shape drop-in as `outdated`,
and `install` rewrites it the same way it writes a missing one. `acs
whoami`, with `ACS_AGENT` unset in a harness session that has a record,
acts as that record's own agent, and says so in its own line.

Adopt: run acs hooks install again.

## 9f5e5e0 (2026-09-27) — ACS-113: the binary carries a version, and a project adopts it

The binary now carries a version, set at build time from `git describe
--tags --always --dirty`. `acs init` records it as the version a project
adopted; `acs adopt [VERSION]` records a later one, by any actor, default
the running binary's own. The first `acs` command of an agent's session
prints one line to standard error, once, when the running binary's
version differs from the version this project adopted; `acs check` warns
the same way every time. This file is new, and holds this entry and
every later one.

Adopt: nothing

## PLACEHOLDER_VERSION (2026-09-27) — ACS-112: a heading bar per workflow, with live counts and a collapse

Each workflow's own graph on `acs dashboard` now sits under a heading
bar: its name, its own live counts (`N active · M need you`), and a
click anywhere on the bar folds it down to its bar alone. `GET
/api/workflows` gains a `counts: {active, needs_you}` field per
workflow; a client that does not read it is unaffected.

Adopt: nothing

## PLACEHOLDER_VERSION (2026-09-27) — ACS-124: a header button jumps to the coordinator's session

`acs dashboard`'s header now carries a "coordinator ↗" button, and one
more for each other project-scope agent type the profile declares with a
live session, in that order. The fold keeps a project-scope session the
same way it keeps a task's; `GET /api/project` gains a `sessions` field
(`agent`, `name`, `backend`, `ref`, `state`, `can_focus`), and `POST
/api/sessions/focus` accepts `{"agent"}` with no `task` to focus one. A
client that does not read either is unaffected.

Adopt: nothing

## PLACEHOLDER_VERSION (2026-09-27) — ACS-123: only the profile's own list adopts a version

`acs adopt` refuses an actor that the profile does not name. A profile's
own `project.adopt.restrict` list gives who can run it: one agent type or
a list, plus `human`. The default is `human` alone. An actor not on the
list gets a refusal, and the event is not written.

A human not on the list can also run it, and the event records that as
an override. The version notice ends with who adopts, from that same
list, instead of the same `acs adopt` words each time.

Adopt: add the list to your profile if an agent other than the human adopts.

## PLACEHOLDER_VERSION (2026-09-27) — ACS-121: a development build of acs refuses to write to a board that is not a fixture

`acs` now also carries a build kind, `dev` for `make build`, `go build`
or `go run`, `release` for `make install`; `acs version` prints it on a
second line, after the version itself. A development build refuses
every command that would write to the log of a project whose `acs.yaml`
does not carry `fixture: true`, unless `ACS_ALLOW_LIVE_BOARD=1` is set
for that one command; reading is unaffected, and a release build ignores
all of it. `acs init` from a development build writes `fixture: true`
into a fresh `acs.yaml` by default; `--live` skips this. `acs check`
warns when `fixture: true` lingers on a project whose checkpoint ref
already exists on the remote.

Adopt: nothing for a release binary. A script that parses `acs version`
and expects its output to be the version alone must read only its first
line: a second line, the build kind, now follows it.

## PLACEHOLDER_VERSION (2026-09-27) — ACS-119: the Needs you column is resizable by dragging its edge

The "Needs you" column on `acs dashboard` now resizes the same way the
task drawer already does: dragging its own inner edge, the one facing the
graph, sets its width live, from 240px up to 60% of the window's own
width, with a double-click resetting it to the default, 320px. The
choice is kept in the browser, under its own key. `drawer_resize.js`
(`internal/dashboard/static/`) is now a shared helper behind both panels.

Adopt: nothing

## PLACEHOLDER_VERSION (2026-09-27) — ACS-125: chips are wider and show more of the title

A chip on `acs dashboard` is now about 1.6 times as wide, its title wraps
up to two lines before it is cut, and each of its sessions gets its own
line, `<agent> · <state>`, with the jump-to-a-window control at the end
of a live, focusable one — in place of the old single "stopped"/"running"
badge per session. The status boxes and the layers grow to fit. The
drawer's own "Sessions" section reads the same wording.

Adopt: nothing

## PLACEHOLDER_VERSION (2026-09-27) — ACS-126: an emoji per task and per project, in the chips, the header, the tab title and the favicon

A task now carries an `emoji`: the value of its own `emoji` label, when it
is exactly one emoji, else a stable pick from a fixed list of about 80 by
a hash of its own ID. The same task always shows the same one. `acs
dashboard` shows it before the title on a chip, in the drawer's header,
in the "Needs you" column's own items, and before a task ID the event
panel turns into a link.

A project's own `acs.yaml` gains an optional `emoji:` field, with the
same rule. `acs check` refuses one that is not exactly one emoji. `GET
/api/project` and `GET /api/tasks` carry the new field. With a project
emoji, the dashboard's header, tab title and favicon show it too. The
favicon draws it on a 64-pixel canvas, with the existing count mark over
its own corner once "Needs you" is not zero. With no project emoji, the
header, the tab title and the favicon stay unchanged.

Adopt: set emoji: in acs.yaml if you want one; label tasks emoji=… if you
want to pick them.

## PLACEHOLDER_VERSION (2026-09-27) — ACS-128: TestWaitRemovesItsRecordOnSIGTERM is flaky under load and can fail make check

`TestWaitRemovesItsRecordOnSIGTERM` used one fixed 2-second deadline for
each condition it polled. One of those conditions was a real `acs wait`
process's start and exit, and a busy machine can need more than 2
seconds to start a new process. The test now uses two named deadlines:
30 seconds for a real process's start or exit, and 2 seconds for a
condition inside the test's own process. This is a test change only.
`acs wait` itself does not change.

Adopt: nothing

## PLACEHOLDER_VERSION (2026-09-27) — ACS-130: the dashboard no longer throws on its first render

`acs dashboard`'s app.js called `sessionIsLive` with no import for it. The
first render of a project with a recorded session hit that call and
threw. It stopped before it drew the workflow charts or set the tab
title, so the page stayed empty, with the static "acs dashboard" title
still there. `app.js` now imports `sessionIsLive` from
`chip_sessions.js`. A new test in `internal/dashboard` reads each module
under `static/`. It fails on a name that a module calls but does not
import or declare, so this defect cannot ship again.

Adopt: nothing

## PLACEHOLDER_VERSION (2026-09-27) — ACS-132: acs wait: a SIGTERM between RecordWait and arming the signal handler skips the record cleanup

In `acs wait`, RecordWait wrote the wait record. Only then did the
process arm SIGINT and SIGTERM. A signal in that space could stop the
process by the OS default, with no cleanup. The record could then stay
on disk.

`acs wait` arms SIGINT and SIGTERM first. It writes the record and
keeps the remove function for it, in the same lock that a signal must
get before it removes anything. That space is no longer there.

Adopt: nothing

## PLACEHOLDER_VERSION (2026-09-27) — ACS-136: a hook session pairs with the latest earlier spawn of its agent, not the nth

The fold behind `GET /api/project` and `GET /api/tasks/{id}` matched a
`session.spawned` record and a hook session of one agent type by
position: the nth spawn with the nth hook session, on the reasoning that
the workflow runs one session of an agent type at a time. True for a
task, false for a project-scope agent across a week of restarts and hand
resumes, where the hook sessions can outnumber the spawn records. A
restarted coordinator could then show with no backend and no reference,
and its header button had nothing to focus.

The fold now matches by time: a hook session takes the latest spawn
record of its own agent from before it, not one a later hook session has
already claimed. `docs/dashboard-api.md` says so next to `sessions`'s own
field descriptions.

Adopt: nothing

## PLACEHOLDER_VERSION (2026-09-27) — ACS-131: the label filter: add a name with (+), pick its values in a dropdown, remove a name with ×

`acs dashboard`'s label filter bar showed one pill per `name=value`
label, so a project with many names or many values per name grew a wall
of pills. It now shows one chip per label name: a (+) button adds a name
from what the board carries, and the chip's own dropdown picks one or
more of that name's values with checkboxes (a search box narrows the
list past ten values; "select all"/"deselect all" act on what it lists).
A task matches once it carries, for every name in the filter, one of
that name's own selected values — an OR within the name, an AND across
names, the same as repeating `acs list --label`. The filter now lives in
the URL's own `label=NAME:V1,V2` query parameters, one per name, instead
of nowhere; a reload or a shared link keeps it.

Adopt: nothing

## PLACEHOLDER_VERSION (2026-09-27) — ACS-137: the jump button now falls back to the window title when its reference has gone stale

`CmuxBackend.Focus`, the dashboard's "jump to a window" button, refused
with "this reference no longer names the session's own workspace" once
cmux renumbered or reused the session's recorded workspace reference,
even though the session's own title still named a real window. Only
`CmuxBackend.Close` had the fallback that looks the title up in cmux's
own workspace list; Focus just refused.

Focus now follows the same fallback: the recorded reference's own row
still carries the title, Focus raises that window directly; otherwise it
looks the title up in the listing, raising the one row that carries it.
It still refuses, naming the title, once the lookup finds no row at all,
or, naming every reference it found, once it finds more than one — never
guessing which window is the session's own. `docs/agents.md`,
`docs/dashboard-api.md` and `docs/troubleshooting.md` describe the
fallback and its two remaining refusals.

Adopt: nothing

## PLACEHOLDER_VERSION (2026-09-27) — ACS-133: the tab title drops the project emoji; a task's emoji moves beside its number

An emoji showed twice for the same thing: `acs dashboard`'s tab title
carried the project's own `emoji` in front of its name, and the favicon
drew the same emoji beside it. The tab title is back to ACS-110's own
rule, the name alone or with the "Needs you" count — `acs` or `acs 3`,
never `🦊 acs`. The favicon still carries the emoji; the page's own
header, above the graph, still shows it before the project's name.

A task's own emoji moved too: from the chip's title line to its first
line, before the ID, in the ID's own size, with the title on its own
line below with none. The drawer's header reads the same way, its own
emoji-then-ID line above the title. The "Needs you" column's own items
and a task ID an event turns into a link keep the emoji where ACS-126
put it, before the task reference.

`internal/dashboard/static/emoji_prefix.js` carries the one rule
(emoji, then a space, or nothing at all) that a chip, a drawer header,
a "Needs you" item and an event reference all now share.

Adopt: nothing

Adopt: nothing

## PLACEHOLDER_VERSION (2026-09-28) — ACS-135: acs start resumes a project session whose window is gone, with its environment and its record

`acs start TYPE` refused outright over a live session on record, whether
or not its window was still open — a cmux restart, or a closed terminal,
left the log calling a project session live with no window left to
refuse over, so a human had to resume it by hand with `claude --resume`,
outside `acs`, with no environment and no record on the board.

`acs start` now checks the backend for that session's own workspace by
title (ACS-107) before it refuses. Still finding it, it refuses exactly
as before. Finding none, it resumes the session instead: with a harness
session ID already on record for it, from an earlier `session.started`
hook event, it asks the harness to continue that session (the harness
interface gains `Resume` beside `Launch`; Claude Code's own is `--resume
ID`), in the same environment and cwd a fresh start would use. The new
`session.spawned` event records this, `resumed: true` and the ID, so
`acs show` and the dashboard say resumed, not spawned. With no ID on
record, `acs start` starts a wholly new session in the gone one's place
instead, and says why on stderr. A harness that cannot resume the
recorded ID is a refusal instead, naming `--force-new` as the way past
it. `--force-new` still skips all of this and starts a session
regardless, exactly as before.

`docs/start-a-project.md`, `docs/command-reference.md`,
`docs/agents.md` and `docs/troubleshooting.md` describe the new checks
and the messages they can now give.

Adopt: nothing; after a restart use acs start
