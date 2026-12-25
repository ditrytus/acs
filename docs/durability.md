# Durability

`BOARD.log` is the only source of truth for a project. This chapter
covers its format, how it survives a crash, and how it moves between
machines.

## The log format

Each line of `BOARD.log` is one event, in the CloudEvents 1.0 JSON
format. A write locks the file, reads every earlier event, checks the
new event's rule against the state that folding them gives, and appends
— one step, so two writers can never both pass a check and then both
write. Before it appends, `acs` also applies the event to that same
folded state, exactly as reading the log back would, and refuses to
write it if that application itself fails: no `acs` command can put a
line into the log that the same binary's fold would then refuse to
read. The one way a line like that can still exist is a hand edit, or a
different version of `acs`; the fold stays strict about it rather than
skip it, because a skipped event is a board that is silently wrong.

```json
{"specversion":"1.0","id":"d9de62fe5aa83b65045f5e16ddbe4c7f","source":"/acs/demo","type":"io.github.ditrytus.acs.project.created","time":"2026-09-20T17:07:09.549485Z","datacontenttype":"application/json","sequence":"0000000001","actor":"human","actorsession":"77982911-3758-4cf2-a230-8667f4e3ac3b","data":{"name":"demo","profile":"personal"}}
```

```json
{"specversion":"1.0","id":"af34579ef30ff106b495eb5233d0223b","source":"/acs/demo","type":"io.github.ditrytus.acs.task.moved","subject":"DEMO-1","time":"2026-09-20T17:07:29.447535Z","datacontenttype":"application/json","sequence":"0000000003","actor":"human","actorsession":"77982911-3758-4cf2-a230-8667f4e3ac3b","data":{"from":"new","to":"in-progress","transition":"start"}}
```

- `type` is `io.github.ditrytus.acs.` plus a short name, for example
  `task.created`, `task.moved`, `task.noted`, `session.spawned`,
  `check.ran`, `action.ran`. `acs log` and `acs show`'s history print a
  one-line summary of each type. `acs show -o yaml|json` gives each
  history entry as `sequence`, `time`, `actor`, `type` and that summary,
  and no `data` object (a `check.ran` entry also has its `output`);
  `--history-full` makes the summary the long
  description of the event. To read one
  event's whole `data`, run `acs check --event SEQ` (see below).
- `subject` is the task ID, when the event is about one task.
- `sequence` is a zero-padded whole number that increases by exactly one
  each time, with no gaps. A gap, or a torn last line, is an error on
  read: every read refuses the log until you fix it (a torn last line:
  see [Repair](#repair)).
- `actor` and `actorsession` are CloudEvents extension attributes: the
  actor that made the change (see [Actors](concepts.md#actors)), and the
  harness session ID, when the actor is a human working inside one.

## The saved state

`acs` can keep a cache of the folded log, which is the state that the events
make, beside it in the file `BOARD.state`. The log stays the only source of
truth. A command that needs the current state of the board takes it from the
saved state and the events after it, so a note or a list does not slow as the
log grows.

Some commands also need old events of one task or of the project. They parse
only the lines of those events, so they too do not slow much as the log grows:

- `acs show`, for the history of the task.
- `acs answer`, `acs spawn`, `acs start`, `acs up`, and a move that starts or
  wakes a session. They look for the sessions of the task or of the project,
  and for the prompts and wakes that those sessions got.

Such a read skips a line when the part before the data shows, as `acs` writes
it, that the line is for something else, and parses every other line. It does not
check the lines that it skips: damage in one of them, or a subject that a hand
put after the data, shows only in a read of the whole log, as `acs check` does.

These read the whole log:

- `acs log` and `acs otel`, which print or export the events.
- `acs wait` and the dashboard, when they start. They build a state of their
  own from the first event, to compare the file with it.
- `acs relay`, when it starts. It applies each new event after that.
- `acs check`, which compares the file with the whole log and so finds a wrong
  file.

"Of another version" means a file that another version of the `acs` binary
wrote.

- A command writes the file after it releases the lock of the log. It writes to
  a temporary file, `BOARD.state.tmp-*`, and renames it. It writes only when
  the file is missing, is of another version of `acs`, does not fit the log, or
  is more than 256 events behind.
- Git ignores `BOARD.state`, `BOARD.state.bad` and the temporary files.
  `acs` adds the lines to `.gitignore` when it writes the file.
- A development build and a build of a changed working tree write no saved
  state.
- `acs check` compares the file with a full read of the log. For a
  difference, it renames the file to `BOARD.state.bad` and records the event
  `project.state-differed`, which names the version, the event, the task and
  the field. While `BOARD.state.bad` of this version exists, `acs check`
  fails and no command writes a saved state.
- `BOARD.state.bad` is the switch-off file. A binary of another version
  removes it. You can remove it by hand.
- `acs check` removes a saved state that is damaged or does not fit the log,
  and says so.
- `acs wait` and the dashboard compare the file too: at their start, then
  about once a minute (`acs wait --every-event` does not compare). Both read
  the whole log when they start and apply each new event after that, so their
  own state does not come from the file. Each one applies the events that
  follow the file's last event to the file's state, and compares the result
  with its own state. It decodes no event of the log. It reads one line of the
  log, the last line that the file covers, to see that the log still has it.
  On a difference it does what `acs check` does. It does nothing, and the next
  compare tries again, in these cases:
  - The file holds more events than the process has read.
  - The log no longer has the last line that the file covers. `acs check`
    removes such a file.
  - There is no file, it is of another version of `acs`, or it is damaged.
  - A switch-off file exists. `BOARD.state.bad` of another version is
    removed.

  A project with no `acs wait` and no dashboard running has only `acs check`
  to compare.
- A command reads the saved state and only the events after it, under the
  lock of the log, when all of this holds: the checksum of the file is right,
  the file is of this version of `acs`, no switch-off file of this version
  exists, the log still has the last line that the file covers and that line
  has the sequence number of the file's event count, and the events after it
  continue that count. When one fails, the command reads the whole log, and it
  writes the file again, also when the old file is less than 256 events behind.
  The profile step of the file's tasks runs before the lock. The event that a
  command appends, and the `BOARD.md` that it renders, are the same with the
  file present, absent and behind.
- The file holds no events, so a command that needs old events reads the whole
  log for them one time.
- While `BOARD.state.bad` exists and the running version of `acs` made it,
  "Needs you" has a line, in `BOARD.md` and on the dashboard: "The saved state
  is switched off: it differed from the log, so every command reads the whole
  log and is slow. Find the cause in the event project.state-differed, then
  remove BOARD.state.bad in the project root." A file of another version is
  removed, because a new version may have fixed the cause. The wait and the
  dashboard render `BOARD.md` when they switch the file off. The dashboard
  renders it again when it sees the file go; a command renders it at its next
  write.

The event `project.state-differed` has no task, so it wakes a wait. It is in
`BOARD.md` with the recent events.

## `acs check`, and the log against the profile

`acs check`, with no argument, validates the current project's profile
and folds its log against it, reporting every task whose recorded
workflow or status the profile no longer has. `acs check FILE` validates
a profile file alone, with no project. `acs check DIR...` runs the same
check across several project directories, and names each one that
fails — the check to run across every project that shares a library
profile before a change to that profile lands.

If the log holds one event the fold refuses, folding stops there, and
every command that needs the current state — `acs check` among them —
fails, naming the event's sequence, its type, and the line of
`BOARD.log` it sits on. `acs check --event SEQ` still prints that one
event whole, straight from the log, so a human can read it without a
successful fold:

```
$ acs check
acs check: event 42 (task.moved): task DEMO-7 does not exist (BOARD.log line 42)
$ acs check --event 42
BOARD.log line 42:
#42 2026-09-20 22:02Z human moved **DEMO-7** new → done
{...}
```

## Checkpoints

`acs checkpoint` commits the log to `refs/acs/boards/<project-name>`, a
git ref in the project root's own repository, and pushes it to `origin`
(or the remote `acs.yaml`'s `remote` field names). It never touches the
git index, the working tree, or a branch — the branch never sees a board
commit. Each checkpoint carries the previous checkpoint as its parent, so
the ref only grows; a log that is shorter, or a different history,
refuses the checkpoint. A checkpoint proves that the log still starts with
the log of the previous checkpoint, by its git blob id, and validates only the
lines after it. The first checkpoint after a different version of `acs` made
the previous one validates the whole log.

The tree of a checkpoint holds the log as parts of 4,096 lines, named by their
number (`000000`, `000001`, and so on). The last part has the rest of the
lines. The log is the parts one after the other, so
`git cat-file blob <ref>:000000` reads the first part. A checkpoint proves each part that the
previous checkpoint holds by its git blob id, and writes only the parts that
are new: the last part, and a new one when the log passes a multiple of 4,096
lines. Checkpoints that an earlier version of `acs` made hold the whole log as
one file, `BOARD.log`. `acs restore` reads both forms. A version of `acs` from
before the parts cannot checkpoint or restore a tree of parts: replace every
`acs` binary and restart every dashboard, `acs wait` and `acs relay` of the
project.

By default, `acs` makes a checkpoint, and starts its push, after `acs start`,
`create`, `edit`, `spawn`, `move`, `ask`, `answer` and `up`, and after
`poll` when it moves a task. `acs relay` does so after each pass that wrote to
the log. The dashboard checkpoints the same way after
a move, an answer and a priority change. `note`, `assume`, `ack`, `item open`, `item close`,
`reject`, `withdraw`, `link`, `approve` and `adopt` do not checkpoint, and
neither do the dashboard's note and close of an item. `acs.yaml`'s `checkpoint:` field changes
this: `push` (the default), `local` (checkpoint, but do not push), or
`off`. `acs checkpoint --push=false` does one checkpoint locally, for
example when there is no remote yet:

```
$ acs checkpoint --push=false
refs/acs/boards/demo 0264a8a23c01b16ed936d46c7e7eb8b8538c6d24: 8 events, unchanged, not pushed
```

The command `acs checkpoint` ignores `checkpoint:`: it pushes unless
`--push=false` is given, and exits 1 when the push fails.

The command does not wait for the push. The push runs as a process of its
own after the command returns (`acs checkpoint --push-only`), so the remote
has the checkpoint some seconds later. The pushes of a project run one at a
time, and each sends the newest checkpoint, so the remote ends at the newest
one. The push does not run the repository's own git hooks. It stops after 30
seconds, and it waits at most 30 seconds for the push before it. It writes
its result to `BOARD.push`, a file that git ignores.

A push that fails is not seen at the command: the local checkpoint already
exists; only the push did not reach the remote. `acs check` reports a failed
last push, and a remote ref that is behind the local one; `acs checkpoint`
pushes again and shows the result. A later successful push replaces a failed
record, so the line of `acs check` ends. The first push adds `/BOARD.push`,
`/BOARD.push.lock` and `/BOARD.push.tmp-*` to the `.gitignore` of the project
root. If git still does not ignore them, for example because the `.gitignore`
cannot be written, `acs check` prints a warning that names the entries.

## Restore

`acs restore` compares the local checkpoint ref against the remote ref,
and takes the newer one — newer meaning it has checkpoints the other
side does not. It writes the log only when there is no local log yet, or
the local log is a prefix of the checkpoint it is restoring. If the local
log already has more events than the checkpoint, `acs restore` changes
nothing; if the two are different histories, it refuses.

```
$ acs restore
restored 8 events from refs/acs/boards/demo
```

Only one machine can write to a project at a time. To move a project to
a different machine: checkpoint on the first machine, then `acs restore`
on the second.

## Repair

If a write stops part way through — a crash, most often — the log ends
in a partial line. No read removes it. Every read and every write, in
every command, refuses the log until `acs repair` runs:

```
$ acs list
acs list: line 8: the log ends in a partial line
```

`acs repair` removes the partial line and reports what it removed. It also
removes the [saved state](#the-saved-state), on every run. The second run, on
a log with no partial line, removes no line:

```
$ acs repair
removed a partial last line of 28 bytes: "{\"specversion\":\"1.0\",\"id\":\"x"
$ acs repair
the log has no partial line
```

## Only `init` and `restore` make a log

Every other command refuses a project root with no `BOARD.log` yet.
Without this rule, a command run from the wrong directory — a git
worktree of the project, say, which has its own copy of `acs.yaml` —
could silently start a second history there. A later checkpoint from
that worktree would then overwrite the real board.
