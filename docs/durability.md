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
refuses the checkpoint.

By default, `acs` makes a checkpoint, and pushes it, after `acs start`,
`create`, `edit`, `spawn`, `move`, `ask`, `answer` and `up`, and after
`poll` when it moves a task. The dashboard checkpoints the same way after
a move, an answer and a priority change. `note`, `assume`, `ack`,
`reject`, `withdraw`, `link`, `approve` and `adopt` do not checkpoint, and
neither do the dashboard's note, acknowledge and reject. `acs.yaml`'s `checkpoint:` field changes
this: `push` (the default), `local` (checkpoint, but do not push), or
`off`. `acs checkpoint --push=false` does one checkpoint locally, for
example when there is no remote yet:

```
$ acs checkpoint --push=false
refs/acs/boards/demo c25a625d01a9: 8 events, unchanged, not pushed
```

If a push fails, `acs` prints a warning and keeps the change — the local
checkpoint already exists; only the push did not reach the remote. The
push does not run the repository's own git hooks, and stops after 30
seconds.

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

`acs repair` removes the partial line and reports what it removed. The
second run, on a log with no partial line, changes nothing:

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
