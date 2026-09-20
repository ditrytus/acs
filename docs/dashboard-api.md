# The dashboard API

`acs dashboard [--port N] [--open]` starts a small HTTP server for one project. It is for the human only. This page lists the API in full. See [the command reference](command-reference.md#acs-dashboard) for the command itself.

`GET /` serves the page: the workflow drawn as a layered graph, each task a chip inside its status, live over one event stream. Selecting a chip shows the moves open from its status as buttons beside it; the drawer opens the full detail of a task, with every action on it; a column on the right, "Needs you", lists what wants the human across the whole project. See [img/dashboard-picture-light-1600.png](img/dashboard-picture-light-1600.png) for the picture alone, and [img/dashboard-acting-light-1600.png](img/dashboard-acting-light-1600.png) for a task selected with its buttons open.

![The dashboard's picture: two workflows, each a layered graph of status boxes with task chips inside them, a shelf of frozen statuses below the path, and collapsed done/dropped counts.](img/dashboard-picture-light-1600.png)

![The dashboard acting on a task: a selected chip with its move buttons open, one of them showing a note box with a refusal from a failed check underneath it.](img/dashboard-acting-light-1600.png)

## Bind and start

- The server listens on `127.0.0.1` only, on one port.
- The default port comes from a hash of the project name, into the range 7300-7999 (FNV-1a of the name, then mod 700, then plus 7300). The same name always gives the same port.
- If the port is in use, the command names `--port N` as the fix.
- The command refuses to start when `ACS_AGENT` is set. It also refuses when the shell belongs to a harness session. It cannot tell a human at an agent shell from an agent itself, so it refuses there too.
- `Ctrl-C` (SIGINT) stops the server.

## The guard

A request with a method that is not GET or HEAD must carry the header `Content-Type: application/json`. If the request also carries an `Origin` header, that value must match the origin of the server (`http://127.0.0.1:PORT`). A GET or a HEAD request always passes, from one origin or another, with one header or none.

There is no token and no login. The loopback address is the one boundary: a program on a different machine cannot reach the server at all.

## Read endpoints

Every read endpoint returns JSON. The server keeps one cached, folded copy of the log. It checks the size and the change time of the log file at most one time each second. A read does not parse the log again unless the file changed.

### `GET /api/project`

The facts of the project: `name`, `prefix`, `root`, `profile_chain`, `agents`, and `task_types`. `profile_chain` is the profile's own extends chain, root first: it always starts with `builtin`, the engine's own built-in root profile that every profile extends, whether or not it names its own `extends:`. Each entry of `agents` has `name`, `scope` (`task` or `project`), `limit` (missing when the type has none), and `count`: how many tasks count against it at this time. Each entry of `task_types` has `type` and `workflow`: the profile's own `task_types` map, one entry per type. The picture uses it to pick which workflow draws as the main graph: the one the most task types create into.

### `GET /api/workflows`

One entry for each workflow of the merged profile: `name`, `initial` (the name of the initial status), `statuses`, `transitions`, `layers`, and `shelf`.

Each status has `name`, `category`, `owner`, `owner_kind` (`human`, `agent`, `project-role`, or `none`), `interrupt` (given only for an interrupt status), `initial` (correct for the initial status of the workflow), `final`, and `needs`.

Each transition has `name`, `from`, `to`, `restrict`, `trigger` (the name of an `on:` trigger, when it has one), `order` (the declared value, or 100 for a triggered transition with none), `validators` (one short entry for each validator, for example `"blockers: done"`, `"approval: human"`, `"check: make check"`), `actions`, and `note_mandatory`: true for a transition the page does not send until the human types a note — a send-back (a move backward in the profile's own declared status order), a move that freezes the task (its target status is frozen), or a drop (its target is a status more than one other status also flows into, the workflow's own shared "abandoned" sink, as against the one status that finishes the main path). Every other transition's note is optional. The page looks this up by workflow and transition name; a task's own transitions (`GET /api/tasks/{id}`) carry no such field.

`layers` and `shelf` are the picture's own layered graph, computed from the transitions between statuses (never stored): `layers` is a list of layers, left to right, each one a list of status names, top to bottom in the profile's own declared order — every todo, active or done status is in exactly one layer, placed one past the longest chain of forward transitions from the initial status; a transition whose target's layer is not strictly greater than its source's layer is a back edge (a send-back), and does not decide layers. `shelf` lists the frozen, non-interrupt statuses instead, in the profile's own declared order; an interrupt status is in neither — a task there draws in the status it returns to (see `column` below).

### `GET /api/tasks`

One entry for each task, in the shape `acs list -o json` gives without `--full`. It has four more fields than the plain list view: `return_to` (the status a task returns to once its interrupt ends), `open_assumptions` (a count), `open_question` (the question, given only for a task in a decision interrupt), and `column` (the status the picture draws this task's chip under: `status` itself, unless `return_to` names one, for a task that waits in an interrupt).

A query parameter narrows the list. Its key must be one of the keys of `acs list --where`. Its value matches an exact value, the same way `acs list --status VALUE` does. A comma between values gives an OR.

This is smaller than the full `--where` grammar of the CLI. It has no `!=` and no `~`. A client that needs those reads the full list, and narrows it on its own side.

### `GET /api/tasks/{id}`

The full view of `acs show -o json`. It has the fields of the task, its body, and its full history. It also has the transitions a human can do at this time, with the cause of each one a validator stops. A missing task gives status 404.

Two fields past `acs show -o json`'s own shape, for the drawer: `body_html`, the task's body rendered as safe HTML (a deliberately small subset of Markdown — paragraphs, headings, fenced code blocks, lists, and the inline spans `` `code` ``, `**bold**` and `*italic*`; raw HTML in the body never passes through, only ever reaches the page as escaped text), and `body_human_html`, given only when the body's own first paragraph is the literal line "For the human", rendered the same way, so the drawer can show that part first, set apart from the rest. A `history` entry of type `check.ran` also carries `output`, the check's own command output, which its `summary` line never does.

### `GET /api/events`

Query parameters: `after` (a sequence number, default 0), `task`, `actor`, `type` (each an exact match), and `limit` (a count, default: no limit). The result is the events after `after` that match each given filter, oldest first, cut to `limit` entries. Each entry has `sequence`, `time`, `task`, `actor`, `type`, and `summary`: the same line `acs log` prints.

### `GET /api/needs-you`

The structured shape of the "Needs you" section of the board, in the order the page's own column shows them: `waiting` (an active task whose most recent session reported that it waits for a human in its own window — a permission prompt, for example — and has reported nothing since; this is not in the board's own markdown, since a table row alone had nowhere to put it), `unwatched` (an agent type that must watch, with no wait armed, and the time since), `needs` (one entry for each task whose status a human owns, with `needs`, `excerpt`, and `moves`, the transitions a human can do at this time), `questions` (a task in a decision interrupt), and `assumptions` (an open assumption, from any task).

### `GET /api/stream`

A stream of server-sent events. One `data: ...` line for each new log event, in the same shape as one entry of `GET /api/events`. A comment line (`: keep-alive`) every 20 seconds keeps the connection open when it has no event to send. The stream gives a new event about one second after it enters the log, from any process.

### `GET /`

The page: the project's own workflows, each drawn as a layered graph, with every task a chip inside its status box (see `layers` and `shelf` above, and `column` on `GET /api/tasks`), the moves a selected task can do, the drawer, and the "Needs you" column — see [Acting on the page](#acting-on-the-page). It holds the stream of `GET /api/stream` open and redraws what changed. Plain HTML, CSS and one ES module (`/app.js`, `/style.css`), embedded in the binary; no build step and no vendored library.

Three query parameters, each read-only — none of them ever sends a request on their own, only a human's own later click does:

- `?theme=dark` or `?theme=light` overrides the browser's own light/dark preference.
- `?select=ID` selects a task once the first load finishes, as if its chip had been clicked.
- `&drawer=1`, with `select`, also opens the drawer; `&open_move=NAME`, with `select`, opens the note box of transition `NAME` of the selected task, as if its "+ note" or "note…" control had been clicked.

## Acting on the page

Selecting a chip (a click, or the arrow keys) shows the moves open from the task's status as buttons beside it, named by their transition, in the profile's own declared order; a blocked one is disabled, with the engine's own reason shown under it. A triggered transition is never a button: it shows as "happens by itself: TRIGGER" instead, since only a poll of its trigger makes that move. A task in a decision interrupt gets an answer box instead of a move button; asking is not a human action from the dashboard, so an `ask` or `ask --blocked-by` option is never shown.

A move whose `note_mandatory` is true (see `GET /api/workflows` above) opens its note box the moment its button is clicked, and does not send until the box has text. Every other move can still take an optional note, behind a small "+ note" control. Enter opens the drawer on the selected task; Escape closes it. The drawer repeats the same buttons, plus the priority control, the note box, the task's open assumptions with "acknowledge", and — the drawer only — a "force…" control beside each button, which opens a confirmation naming exactly what force skips (the move's own `validators` and `actions`, by name, from `GET /api/workflows`) before it sends `{"force": true}`.

A write's own answer decides what the page shows: success reloads every list and redraws; a refusal (status 409) shows the engine's own text in place, under the button that was clicked, unchanged.

![The "Needs you" column: a session waiting for input in its own window, an unwatched agent, two open questions with answer boxes, tasks in the human's own statuses with their move buttons, and an open assumption with "acknowledge".](img/dashboard-needs-you-light-1600.png)

![The drawer open on a task: its body, a blocked-by link, its session, its move buttons, an open assumption, the priority control, notes, and its history.](img/dashboard-drawer-light-1600.png)

## Write endpoints

Every write endpoint acts as the actor `human`, through the same functions the CLI uses. On success, it returns status 200 with the full detail view of the task, the same shape as `GET /api/tasks/{id}`.

A refusal from the engine gives status 409, with `{"error": "..."}`, the same text the CLI would print. Three examples of a refusal: a validator that does not pass, a status that does not exist, or a task that does not exist. A body that is not correct JSON gives status 400.

| Method and path | Body | Engine call |
|---|---|---|
| `POST /api/tasks/{id}/move` | `{"to", "note", "force"}` | `acs move` |
| `POST /api/tasks/{id}/answer` | `{"text"}` | `acs answer` |
| `POST /api/tasks/{id}/ack` | `{"sequences"}` (a list of numbers. An empty list, or none, acknowledges each open assumption) | `acs ack` |
| `POST /api/tasks/{id}/note` | `{"text"}` | `acs note` |
| `POST /api/tasks/{id}/priority` | `{"priority"}` (a number, or `null` to clear it) | `acs edit --priority` |

A move that runs a check validator, or an action, does not answer until the check or the action stops. The request waits as long as the move itself takes.
