# The dashboard API

`acs dashboard [--url] [--port N] [--open] [--no-reexec]` starts a small HTTP server for one project. It is for the human only. With `--url`, the command starts no server and only prints the address. This page lists the API in full. See [the command reference](command-reference.md#acs-dashboard) for the command itself.

`GET /` serves the page. It opens on the [dependency view](#the-dependency-view): the board as one graph of what blocks what. The workflow view is a switch away: the workflow drawn as a layered graph, each task a chip inside its status, live over one event stream. A click on a chip selects it and shows its task tab in the column on the right: the full detail of the task, with every action on it. The column's other tab, "Needs you", lists what wants the human across the whole project. It also gets the human's attention: a count on the tab, a notification, and a panel with the full event stream — see [Attention and the stream](#attention-and-the-stream). See [img/dashboard-picture-light-1600.png](img/dashboard-picture-light-1600.png) for the picture alone, and [img/dashboard-acting-light-1600.png](img/dashboard-acting-light-1600.png) for a task selected with its task tab shown.

![The dashboard's picture: two workflows, each a layered graph of status boxes with task chips inside them, a shelf of frozen statuses below the path, and collapsed done/dropped counts.](img/dashboard-picture-light-1600.png)

![The dashboard acting on a task: the task's details on a selected chip, with its move buttons, one of them showing a note box with a refusal from a failed check underneath it.](img/dashboard-acting-light-1600.png)

`GET /next/` serves the start of a new page that will replace this one. The old page does not change.

The new page has a header, a column on its left and a list of tasks. The column holds the [saved views](#the-saved-views-of-the-new-page) and, under them, the [filters](#the-filters-of-the-new-page). The header holds the button that hides the column, [the roles of the project](#the-roles-in-the-header) and [the state of the board](#when-the-board-stops-answering). The top of the list has the name of the open view, the number of rows that it shows and the controls that [group and order](#the-groups-and-the-order-of-the-new-page) them. Each task of `GET /api/tasks` is a row of two lines with a fixed height. A long text is cut with an ellipsis.

- Line 1: the task's emoji, ID, title and status, and the mark of one session with its agent.
- Line 2: the first line of the last note that is not empty, without its markdown marks, the owner of the status (`you` for the human, whose status also has its own colour until the task is done), and the age of that session's last sign of life. While the session runs a tool, the tool's name and its time take the place of that age.

The row shows the session of the status's owner. With none, it shows the session with the youngest sign of life. A session that is `closed` or `ended` does not count, and a task with no session has no mark. The sign of life is the latest of the session's start, its last change of state, its last tool use and the start of the tool that it runs now.

- Moving bars, `12s ago`: the session is in a turn, it runs no tool and its sign is younger than 90 seconds.
- A dashed `?`, `no sign for 10m`: the session is in a turn, it runs no tool and its sign is older.
- Moving bars, `Bash · 10m`: the session runs a tool. The line names the tool and how long it has run, however long that is. A long name is cut, and the time stays whole.
- `!`, `waits for you · 2m`: the session waits in its window.
- `×`, `process gone · 5s`: its process is gone. The age counts from the last sign of life. The old page counts from the time the dashboard saw the process gone.
- A ring, `starting · 4s`, or a dot, `idle · ended 3m ago`: the session has not started a turn, or its turn is over.

An age, and the time of a tool, is in the largest whole unit: `s`, `m`, `h` or `d`. So that an age of up to 99 years stays in its box, one of 100 days or more is in weeks (`14w`), and one of 100 weeks or more is in years of 365 days (`1y`).

The colours follow the light or dark setting of the browser. When the list is 640 pixels wide or less, the session column gives way: the mark moves to line 2, and the agent, the tool and the age do not show. At 430 pixels or less, the status column gives way too, and with it the status and the owner.

The page reads the whole list once, and then asks `GET /api/tasks?since=N&epoch=E` for what changed. It writes only the part of a row that differs. Between two events, it counts the ages itself. `GET /api/stream` keeps the list current. `GET /next/manifest.webmanifest` is its web app manifest, with the name of the project. Chrome ("Install page as app") and Safari ("Add to Dock") can offer to install the page as an app; see [The dashboard as an installed app](dashboard-app.md).

The reads that follow the stream run in rounds, one round at a time: the events that arrive during a round share the next one, so a burst of events does not start a read for each of them. A task that you open while a round reads the list is read in that round; one that you open later in the round is read when the round ends. 30 seconds after a round starts, the page stops each request of the round that has no answer. A stopped read of the list or of the project counts as no answer from the board. A stopped read of the open task, of what waits for you or of the workflows does not, and the page asks for it again.

The page counts the tasks that need you, by the rules of [the badge](dashboard-app.md#what-the-badge-counts). The filters do not change this count. The title is the number and the name of the project (`GET /api/project`), for example `(3) myproject`. With no task that needs you, the title is the name alone. It calls `navigator.setAppBadge` with the number, and `navigator.clearAppBadge` when the number is zero. A browser without these calls gets the title only.

### The roles in the header

The header shows one item for each agent type of the profile with project scope, the coordinator first and the others in the order of their names. An item has the name of the role and the mark of its session. The mark and its rule are those of a row (see above), from `sessions` of [`GET /api/project`](#get-apiproject). A session that waits in its window has the `!` in the colour of "needs you". A role with no session, or whose session is `closed` or `ended`, has the mark of no session, an empty dashed ring.

Hover an item to see the name of the session, its state and the age of its last sign of life. A click asks the server to show the session's window ([`POST /api/sessions/focus`](#post-apisessionsfocus) with no task), for a session that has `can_focus` and a `ref`. A click on an item whose session cannot show its window does nothing.

With more than four roles, the header shows the first four and `+N roles`. That item has the mark of the most urgent role that it hides: one that waits in its window, then one whose process is gone, then one with no sign, then one that works, then one that starts, then an idle one, then one with no session. A click opens a list of the hidden roles, with the same items. `Escape` or a click outside closes it.

The header keeps its height. In a narrow window, the names of the roles are cut. In a very narrow window, the roles themselves are cut, and `+N roles` stays whole. While the board does not answer, each mark is `not known`. A change of a project session shows with no reload by you.

### When the board stops answering

The header says `Reading the board…` until the stream is open and the first read of the board works. A read of the board is a read of the tasks and of the project. It says `Up to date` while the stream is open and the last read of the board worked. When the stream breaks, or a read of the board fails, it says `No answer for 12s`. The time counts from the last answer that the page got from the board: a read of the board that worked, or a frame of the stream while the page was up to date. The comment line that keeps the stream open is not visible to the page. Because of this, on a board with no events, the time can start high.

While there is no answer:

- A banner above the list says the time of the last read that worked: the page shows the board as it was then. When no read has worked, the banner has no time, and the count in the header starts when the page opened.
- Each session mark, in the header, the rows and the detail, is the dashed `?` with `not known`, and its line says `not known · last 3m`. This is also true for a session that is `closed` or `ended`. No row has a permission chip, and the detail has no permission card.
- The status, the title and the text of each task stay. The filters keep the values that they had when the answers stopped, so no row leaves the list while there is no answer.
- You can still use the buttons and the boxes that write. A send that fails keeps its text.

The browser connects the stream again by itself. When the server answers the request for the stream with an error, the browser gives up, and the page opens a new stream 2 seconds later. After a read that fails while the stream is open, the page reads again 2 seconds later. When the stream is open and a read works, the banner goes, the marks come back and the header says `Up to date`, with no reload by you.

A server that keeps the stream open and sends nothing is not detected.

### Acting from a row

A click on a row selects it and opens its [detail](#the-detail-of-a-task), and `j` and `k` walk the rows that show. One row at most is selected. The actions of a row are an overlay at its right end. They show only while the pointer is on the row, and nothing else in the row moves. While they show, they cover the cells under them.

- A filled button with an arrow is a move, and the row has one for each of the first two of the task's `moves`. Press it to open a box with a note field. Nothing is sent before you send. When the move has `note_mandatory`, the send button is off while the field is empty.
- A dashed button opens a box for a note alone.
- After a divider: `window` asks the server to show the session's window, for a session that has `can_focus` and a `ref` and is not `closed` or `ended`. `PR` opens the `pr` link in a new tab. The `⋯` button, or a right click on the row, opens a menu of every move and every link. The server opens a file link ([`POST /api/tasks/{id}/open`](#post-apitasksidopen)). A link that is not a web page or a file is listed but off.

Each box keeps its text for its task and its move, in the storage of the browser, until you send it. `Escape` or a click outside closes the box. `⌘↵` or `Ctrl+Enter` sends. A refusal stays in the box, with your text. The page sends the move by its name, so the server refuses it for a task that left the status of the box. At 430 pixels or less, a row shows only `⋯`.

On the selected row, `m` opens the box of the first move, `n` the note box, `f` shows the window and `p` opens the PR. No key acts while you type in a field, or on a selected row that the filters or a folded group hide. `Escape` with a box or a menu open closes that. If not, it closes the [detail](#the-detail-of-a-task), and with no detail open it clears the selection. The page has no force; the old page has it.

### The detail of a task

A click anywhere on a row, or `Enter` on the selected row, opens the detail of that task beside the list. A click on a button or a link of the row does only what that control does. A drag that selects text in a row opens and closes nothing. A click on a row that closes a box or a menu only selects the row. A click on the row whose detail is open closes the detail and clears the selection. The ✕ or `Escape` also closes the detail. Back closes a detail that you opened from the list. When the detail changes from one task to another, the page adds no history entry, except for a click on a card of the Map tab. Drag the left edge of the detail for the width; a double click on the edge puts the default width back. The browser keeps the width, and the address keeps the open task (`/next/#task=T-1&tab=task`), so a reload opens it again. For an address with a task that is not on the board, the page shows one line that says so, and no detail.

The detail shows the status, the session, the moves with the boxes of the row, the links, the working folder and the session windows. Beside the working folder it has two actions, "Open in Finder" ("Open folder" on a system that is not macOS) and "Open in terminal"; the row's menu has the same two. A refusal shows as the other refusals of the page do. `openable_workdir` in the task answer lists `files` and `terminal`, the ways that the server can open the folder; an action is off when its way is not in the list. It has four tabs, and the address keeps the open one (`tab=task`, `tab=notes`, `tab=history` or `tab=map`). If the page cannot read the task, the tab says so, and the page tries again.

- **Task** shows the sessions, the "For the human" part of the body, the rest of the body under "Written for agents" (closed until you open it), and the facts of the task.
- **Notes** shows the notes, questions, answers and assumptions of the task, newest first, formatted. Each item names its kind and its actor, and shows its age; the full time shows on hover. An answer names its question, and a question says whether it is open, answered or not answered. An assumption says whether it is open, acknowledged, rejected or withdrawn, with the note of the one who rejected or withdrew it. A long item is clipped, and "Show all" opens it in place. It stays open until you close the detail or open another task. The note of a move is not here: it is in History.
- **History** shows one line for each event of the task, newest first, under the day of the event: the time, the actor and the line. A line that is too long ends with "…"; its tooltip is the whole line of `acs show`. The switch "sessions, checks and actions" adds the events of sessions, checks and actions. The browser keeps it.
- **Map** has three columns. "It waits for" has a card for each task in the `blocked_by` of this task. "This task" has this task. "Waits for it" has a card for each task that has this task in its `blocked_by`, by number. A card shows the emoji, the ID, the title, the status and the mark of the session. The card of a task that is done or dropped is dimmed, and its status says which. A card on the left says `waits for 2 more` when its task has blockers of its own. A card on the right says `2 more wait for it` (`1 more waits for it` for one). These numbers count every such task, also a done or dropped one, as the columns do. An empty column says `waits for nothing` or `nothing waits for it`.

A click on a card opens the detail of its task on the Map tab, so you can walk along the chain. Each such step is in the history of the browser: Back returns to the task before. The ✕ or `Escape` closes the detail after any number of steps, and Back then does not open it again. The cards follow the board without a reload.

A new event shows in the open tab without a reload. When you have scrolled the detail, what you read stays where it is. The tabs write nothing.

### What waits for you

Between the links and the tabs, the detail has one card for each thing that waits for you, in this order:

1. Each open question: the question, a box and **Answer**. An empty box sends nothing.
2. Each open assumption: the assumption, a box, **Acknowledge** and **Object with this text**. An objection is `reject` with the text of the box as its note; an empty box sends nothing.
3. A status that you own (a proposal, a review or a blocked task): a box for a note and the first three moves. A move that needs a note is not sent without one.
4. Each session that waits in its window: a button that shows the window. You can answer a permission only in that window.

In a box, the keys of the list do nothing. `Cmd+Enter` or `Ctrl+Enter` presses the main button of the card: Answer or the first move. On an assumption, it presses **Acknowledge** when the box is empty or holds only spaces, and **Object with this text** when the box has text. The browser keeps the text of each box until the board accepts it. If the board refuses a send, the card stays with its text and shows the refusal until you leave the task.

### The filters of the new page

The filters have one block for each of these properties of a task: Needs you, Stage, Status, Owner, Sessions, Waits for, then the [labels](#the-blocks-of-the-labels), then Type and Workflow. Each value of a block has a tick and a count. The count of a value is the number of tasks that have the value and that the filters of all the other blocks keep.

A block lists every value that can exist, also a value that no task has at this time. It also lists a value that your filter of the block names, even if nothing else has that value. A value with the count `0` is dimmed. Thus you can filter for something that does not occur yet.

- Status is every status of every workflow of the profile. Type is every task type of the profile, and Workflow every workflow.
- Owner is `you`, every agent type that owns a status, and `—`.
- Needs you is `question`, `assumption`, `proposal`, `review`, `blocked`, `permission` or `nothing`: what the task [needs from you](#what-waits-for-you). A task with two needs has two values.
- Stage is `active`, `to do`, `frozen` or `done`.
- Sessions is `working now`, `waits in its window`, `not known`, `starting`, `idle`, `process gone` or `no session`.
- Waits for is `nothing` or `other tasks`. It is `other tasks` for a task that is not done and has a blocker that is not done.
- `—` in the block of a label is a task without that label. In Owner, it is a task that is done or has no owner.
- Every value starts ticked. Untick a value to hide its tasks. A task can have more than one value in a block, such as two sessions. It shows while one of these values is ticked.
- `only`, shown on a value under the pointer or with the keyboard focus, keeps that value alone.
- `all`, in the header of a block with a filter, ticks every value of the block. `show everything` shows at the top of the column when a block has a filter, and does this for every block.
- A click on the header of a block folds or opens it. Type and Workflow start folded. A folded block with a filter shows `filtered`.
- The button in the header, or the key `[` typed outside a field without Ctrl, Cmd or Alt, hides and shows the column.

If you untick values and do not use `only`, the filter is a list of values to hide. A value that appears later then shows. After `only`, it is a list of values to keep, so a new value stays hidden. The browser keeps the filters, the folded blocks and the state of the column. If the browser refuses its storage, the page works and keeps your changes until you reload it.

The statuses are in the order of their lowest position in the workflows. Needs you, Stage, Sessions and Waits for have a fixed order, as listed above. In Status and in these four blocks, a value with the count `0` stays where the order puts it. The other blocks put the values with tasks first, and in each part the largest count first, equal counts by name, and `—` last.

The column takes the statuses and the workflows from `GET /api/workflows`. It reads them when the page opens, when the server or the project changes, and when a task has a status that they do not have. It takes the task types from `task_types` of [`GET /api/project`](#get-apiproject), which the page reads for the header.

#### The blocks of the labels

A label has a block when a task that is not done carries it. The block has the name of the label. A dropped task is done. The block of `initiative` has the name Initiative and is the first; the others follow by name. The label `emoji` has no block.

A saved view stores the filter of such a block under `label:NAME`, and that of Initiative under `initiative`.

The values of such a block are every value of the label on any task of the board, the done and the dropped included, and `—`. When no task that is not done carries the label, the block goes, unless a filter of the list names it, so that you can take the filter off.

### The groups and the order of the new page

`Group by` is `none`, `stage`, `status`, `owner`, `type`, `workflow` or `initiative`. `Order by` is one of these:

- `dependencies`: each task comes after every task that it waits for, see [below](#the-order-by-dependencies).
- `priority`: the lowest number first, and a task with no priority last.
- `last change`: the newest first. The time is the one when the task reached its status.
- `number`: the highest number of a task ID first.

Two rows that are equal in `priority` or `last change` are in the order of their numbers, the lowest first. The page starts with no group, in the order by priority.

With a group, the rows are under one header for each value, and the order applies inside each group. A header has the value and the number of its rows that the filters keep. A value with no such row has no header. The headers are in the order of the values in the [filter block](#the-filters-of-the-new-page) of the same property, so `—`, a task with no initiative or no owner, is last. In the blocks that put the largest count first, a filter or a change on the board can change the order of the headers.

A click on a header folds its group: the rows go and the header stays with its number. A second click opens it. `j` and `k` skip the rows of a folded group. When a fold or a filter hides the selected row, they start at its place. The groups do not change the filters or their counts.

The browser keeps the choice in `Group by`, the order, the choice between the tree and the marks, and the folded groups. A fold belongs to a value of one property, and stays when you change `Group by`.

### The order by dependencies

A task waits for the tasks in its `blocked_by` that are not over. A done or dropped task is no blocker, and waits for nothing.

With this order, a switch `tree` / `marks` shows beside `Order by`. The page starts with the tree. The tree and the marks both put each task after every task that it waits for. Among tasks that do not wait for each other, the marks follow the order of `priority`: the lowest number first, then the lowest task number. The tree uses that order too, but keeps the children of a task right after it, so a child can be above an unrelated task with a lower number. With a group, this applies inside each group: a task can be above a task of another group that it waits for. The tasks of a cycle are listed together, in the order of their numbers. A [saved view](#the-saved-views-of-the-new-page) holds the order, but not the choice between the tree and the marks.

The tree: a task is under the task that it waits for, one step in for each level, up to five steps. A task that waits for two or more tasks is under the last of them in the list, so that it is below all of them. A chip `waits for 293` (`waits for 293 +1` for more than one) names the others. A task that the filters hide, or that is in another group, is no parent: its child goes under the shown task of the same group that the missing task waits for, or to the top level when there is none. A task that waits for a task of a cycle is one level below the whole cycle, and its chip names that task unless it is the row just above.

The marks: the list is flat. On line 2, a row that waits for tasks has the chip `waits for 293` (`+1` and so on for more), and a row that tasks wait for has the chip `2 wait for it` (`1 waits for it` for one). That chip is a button: it selects the row and opens the detail of the task on its [Map tab](#the-detail-of-a-task). On a row with this chip, the actions of the row take line 1 only, so that they do not cover it. While the pointer is on a row, the rows that it waits for are marked `needed`, the rows that wait for it are marked `waiting`, and the other rows are faint.

A chip names or counts each open task of the relation, also one that the filters hide or that is in another group or a folded group. The highlight marks only rows that are shown: when no related row is shown, no row is marked or faint.

### The saved views of the new page

A view has a name and an emoji, and holds the filters, the `Group by` choice and the order of the list. The block "Views" is at the top of the left column. Each view shows the number of tasks that its saved filters keep now. The groups that are folded are not part of a view.

- A click on a view sets the filters, the group and the order that it holds. A click on the open view changes nothing: only `Reset` sets what it holds again. The top of the list shows the name of the open view.
- A browser starts with two views, and `All tasks` open. `Needs you` hides the tasks that need nothing, so a new kind of need shows in it. `All tasks` has no filter.
- `Needs you` is first and has a lock. You cannot remove it, rename it, save over it, move it or change its emoji, which is 🔔. Its number is orange when it is not zero.
- When the filters, the group or the order differ from the open view, the view has a dot, and a line under it offers `Save` (write them to this view), `Save as new` (type a name, add a view) and `Reset` (set what the view holds). `Needs you` has no `Save`.
- A double click on the name of a view renames it. The `⋯` button of a view has `Rename` and `Remove`. When you remove the open view, `Needs you` opens. In the box for a name, `Enter` or a click elsewhere keeps the name, and `Escape` drops it. An empty name changes nothing.
- Each view shows its emoji before its name. A view that you gave none has 📌. A click on the emoji opens a picker with every emoji of its data file, in headed groups. The field at the top narrows them as you type: each word must be in the name or in the keywords of an emoji. In each group, an emoji whose name is what you typed comes first, then those with the words in their name. The group with the best match comes first. A click on an emoji, or `Enter` for the first one found, sets it and closes the picker. `Escape` or a click outside closes it with no change. While the picker is open, the keys of the page do not act.
- Drag a view to put it in another place of the block. With the keyboard, give a view the focus with `Tab` and press `Alt`+`↑` or `Alt`+`↓` (`Option` on macOS).
- The keys `1` to `9` open the first nine views, in the order of the block, typed outside a field without Ctrl, Cmd or Alt.

The browser keeps the views with their emoji and their order, and which one is open, for the address of the dashboard. A second browser has its own views. If the browser refuses its storage, the page has the two first views and keeps your changes until you reload it.

The data of the picker is one file in the binary, `GET /next/emoji.json`. The page reads it when a picker first opens, not when it loads. [`vendor/README.md`](../internal/dashboard/next/vendor/README.md) says where the file comes from and its licence.

### The held list of the new page

While you read the list, no change on the board moves a row. The list is held while the pointer is on it, while a move box or a note box is open, or while the focus is in a card of the detail that has a box.

- A held list keeps its rows, its group headers, their order and the level of each row in the tree. A row still changes in place: its status, chips, marks and text, and the count of a header.
- A row whose task is no longer shown stays, dimmed. That is so when a filter hides the task, when the task is gone, or when it moves into a folded group.
- A new task and a new order wait.
- A pill over the list says what is held, such as `2 new · 1 left · new order`. **Show now** applies it at once, and an open box stays open. With nothing held there is no pill.
- The held changes also apply when the pointer leaves the list and no box holds it.
- A change that you make to what the list shows applies at once: a filter, a fold, a view that you pick, `Group by`, the order or the way the relations show. What the list held applies with it.

The menu of a row is not a box: with the pointer on the menu, the list is not held. The detail is never held.

A cell whose content changes flashes once, in a held list and in a free one. The first drawing of the page flashes nothing, and neither does a new row or an age that only the clock changes.

## Bind and start

- The server listens on `127.0.0.1` only, on one port.
- The default port comes from a hash of the project name, into the range 7300-7999 (FNV-1a of the name, then mod 700, then plus 7300). The same name always gives the same port.
- If the port is in use, the command names `--port N` as the fix.
- The command refuses to start when `ACS_AGENT` is set. It also refuses when the shell belongs to a harness session. It cannot tell a human at an agent shell from an agent itself, so it refuses there too.
- `Ctrl-C` (SIGINT) stops the server.

## Restart on a new binary

The dashboard watches the binary it started from, resolved through symlinks, every 10 seconds, by its size and modification time. On a change, once the file has gone 2 seconds without changing again — an install still writing it — the dashboard logs one line and replaces itself in place: same arguments, same environment, same port. The page's own connection to `GET /api/stream` drops and reconnects on its own, the way it does after any other lost connection, and reloads the state. A failure to replace the process is logged and leaves the old one running; it is not retried until the file changes again. `--no-reexec` turns this off, for a binary under development that changes often.

## The guard

A request with a method that is not GET or HEAD must carry the header `Content-Type: application/json`. If the request also carries an `Origin` header, that value must match the origin of the server (`http://127.0.0.1:PORT`). A GET or a HEAD request always passes, from one origin or another, with one header or none. A request the guard refuses gets status 403, in plain text, not the `{"error": "..."}` JSON shape a write endpoint's own refusal uses.

There is no token and no login. The loopback address is the one boundary: a program on a different machine cannot reach the server at all.

## Read endpoints

Every read endpoint returns JSON. `GET /api/project`, `/api/workflows`, `/api/tasks`, `/api/tasks/{id}` and `/api/needs-you` also set the header `X-Acs-Sequence`: the sequence of the last event of the log that the answer was built from. The server keeps one cached, folded copy of the log, and checks the size and the change time of the log file on every read; it re-folds only when one of those changed. It also checks the size and the change time of each file the project was loaded from: `acs.yaml`, the profile and every profile it extends. When one changed, the server loads the project again, so a new limit, role or transition shows with no restart, and re-folds. A load that fails (a syntax error, say) keeps the last good project, logs one warning for each distinct error, and is tried again on the next check. A background loop, for `GET /api/stream`, checks the same way on each file event of the log or of a session record, and once a second.

### `GET /api/project`

The facts of the project: `name`, `prefix`, `root`, `started`, `profile_chain`, `agents`, `task_types`, `limits`, and `sessions`, plus `emoji` (the project's own `emoji:` field of `acs.yaml`, missing when the project declares none). `started` is when the server process began: it moves to a later time when the dashboard restarts itself on an installed binary (see [Restart on a new binary](#restart-on-a-new-binary)). `profile_chain` is the profile's own extends chain, root first: it always starts with `builtin`, the engine's own built-in root profile that every profile extends, whether or not it names its own `extends:`. Each entry of `agents` has `name`, `scope` (`task` or `project`), `limit` (missing when the type has none), and `count`: how many tasks count against it at this time. Each entry of `task_types` has `type` and `workflow`: the profile's own `task_types` map, one entry per type. The picture uses it to pick which workflow draws as the main graph: the one the most task types create into. `limits` has one entry for each named limit of the profile, in the order of their names: `name`, `max`, `count` and `tasks`, the IDs that hold a slot. A task that waits in an interrupt holds none. A profile with no named limit gives no `limits` field. The limit of an agent type is in `agents`.

`sessions` lists the project's own project-scope sessions: one entry for each project-scope agent type the log has a recorded session for, in the profile's own order with the coordinator first, so the coordinator's own button always shows leftmost. Each entry has `agent`, `name`, `backend`, `ref`, `state`, `process_gone` (true when the process of that live session no longer runs; the header button of the old page then reads `its process is gone` in its tooltip), and `can_focus` — the same meaning as a task's own session (`GET /api/tasks/{id}` below). Each entry also has what a task's session has in `GET /api/tasks` about what it does, with the same names: `started`, `state_since`, `background` (see below), `waits` (the kind of the wait of a session that waits in its window, missing for a report with no kind), `last_activity` and `last_tool` (the time and the name of the last tool use), `in_tool` and `in_tool_since` (the tool that runs now and its start), and `process_gone_since`. A session with no heartbeat has no `last_activity`, `last_tool`, `in_tool` or `in_tool_since`. An entry has no session ID, no hook message and no prompt state. An agent type with no recorded session at all is left out of the list, not given an empty entry.

### `GET /api/workflows`

One entry for each workflow of the merged profile: `name`, `initial` (the name of the initial status), `statuses`, `transitions`, `layers`, `shelf`, and `counts`.

`counts` is `{active, needs_you}`, the workflow's own live numbers for its heading bar (ACS-112): `active` is how many of the workflow's own tasks have a current status whose category is `active`; `needs_you` is how many of the "Needs you" column's own items (`waiting`, `silent`, `needs`, `questions` and `assumptions` — see `GET /api/needs-you` below) name a task of this workflow. `unwatched` names an agent type, not a task, so it never counts toward any workflow. Both numbers are the workflow's own, not the current view's: a filter (see [Filter](#filter) below) never changes them. The page renders the two numbers as given and computes nothing.

Each status has `name`, `category`, `owner`, `owner_kind` (`human`, `agent`, `project-role`, or `none`), `interrupt` (given only for an interrupt status), `initial` (correct for the initial status of the workflow), `final`, and `needs`.

Each transition has `name`, `from`, `to`, `restrict`, `trigger` (the name of an `on:` trigger, when it has one), `order` (the declared value, or 100 for a triggered transition with none), `validators` (one short entry for each validator, for example `"blockers: done"`, `"approval: human"`, `"check: make check"`), `actions`, and `note_mandatory`: true for a transition the page does not send until the human types a note — a send-back (a move backward in the profile's own declared status order), a move that freezes the task (its target status is frozen), or a drop (its target is a status more than one other status also flows into, the workflow's own shared "abandoned" sink, as against the one status that finishes the main path). Every other transition's note is optional. The page looks this up by workflow and transition name; a task's own transitions (`GET /api/tasks/{id}`) carry no such field.

`layers` and `shelf` are the picture's own layered graph, computed from the transitions between statuses (never stored): `layers` is a list of layers, left to right, each one a list of status names, top to bottom in the profile's own declared order — every todo, active or done status is in exactly one layer, placed one past the longest chain of forward transitions from the initial status; a transition whose target's layer is not strictly greater than its source's layer is a back edge (a send-back), and does not decide layers. `shelf` lists the frozen, non-interrupt statuses instead, in the profile's own declared order; an interrupt status is in neither — a task there draws in the status it returns to (see `column` below).

### `GET /api/tasks`

One entry for each task, in the shape `acs list -o json` gives without `--full` — `labels` (a task's `name: value` map from `acs create`/`acs edit --label`) among them, which the page's own filter bar reads, and `emoji` beside it: the value of the task's own `emoji` label, when it is exactly one emoji, else a stable pick from a fixed list of about 80 by a hash of the task's own ID, so the same task always shows the same emoji and every project agrees on it. It has seven more fields than the plain list view: `moves` (see below), `openable_links` (see [`GET /api/tasks/{id}`](#get-apitasksid)), `return_to` (the status a task returns to once its interrupt ends), `open_assumptions` (a count), `open_question` (the question, given only for a task in a decision interrupt whose return is not deferred: when the return is deferred, the question has its answer,
and `return_deferred` says when the task returns), `question_sequence` (the sequence number of the `task.asked` event the task waits on, given for a task in an interrupt), and `column` (the status the picture draws this task's chip under: `status` itself, unless `return_to` names one, for a task that waits in an interrupt).

`moves` lists the moves out of the task's status whose `restrict` names the human, in the profile's order: `name`, `to` and `note_mandatory` (see [`GET /api/workflows`](#get-apiworkflows)). A move that a trigger fires is not in it. The validators do not run for this field, so `POST /api/tasks/{id}/move` can refuse a move that the field lists.

![Two chips: B-28's own emoji picked by a hash of its ID, B-29's own "emoji" label, 🚀, each on the chip's first line before its own ID, above the title with none.](img/dashboard-emoji-chips-light-1042.png)

A query parameter narrows the list. Its key must be one of the keys of `acs list --where`. Its value matches an exact value, the same way `acs list --status VALUE` does. A comma between values gives an OR.

This is smaller than the full `--where` grammar of the CLI. It has no `!=` and no `~`. A client that needs those reads the full list, and narrows it on its own side.

Besides `X-Acs-Sequence` (see [Read endpoints](#read-endpoints)), the answer has the header `X-Acs-Epoch`. It names the epoch of the server that answered: a new one begins when the server restarts, and when it loads the project again.

#### Only what changed

`GET /api/tasks?since=N` asks for what changed since an earlier answer, where `N` is the `X-Acs-Sequence` of that answer. Send its `X-Acs-Epoch` too, as `&epoch=E`. The answer is an object, not a list:

- `full`: true when `tasks` is the whole list, which replaces what the client has.
- `tasks`: entries of the same shape as in the whole list. With `full` false, it holds each task that has an event after `N`. It also holds each task that changed with no event of its own after the answer that gave `N`. Such a change is a new heartbeat, a session process that is gone, a task that turned stale, a prompt that is not current, or a field that comes from a different task, for example `blocks` or `waits_for`.
- `gone`: the IDs of changed tasks that the filters of the query leave out. The client removes them. It is empty when `full` is true.

A client sends the same filters on each read, and replaces each task it gets, by ID. A task can come again although it did not change: after a change with no event, each read with the same `since` holds the task, until a new event gives a higher sequence. A change to a prose file reaches this answer up to 10 seconds late.

A `since` that the server cannot serve never gives an error: the answer is the whole list, with `full` true. These are examples:

- a value from before a restart or a new load of the project;
- a value that is not a sequence of this log;
- an `epoch` that is not the current one.

Without `epoch`, the server cannot always tell an `N` from before a restart or a new load from a current one: when no event came in between, and a different client read the list first, it answers with only what changed after that client's read. A client that does not send `epoch` must read without `since` after the stream connects again, and after a `project` frame.

### `GET /api/tasks/{id}`

The full view of `acs show -o json`. It has the fields of the task, its body, and its full history. It also has the transitions a human can do at this time, with the cause of each one a validator stops. A missing task gives status 404.

Fields past `acs show -o json`'s own shape, for the tabs of the detail: `body_html`, the task's body rendered as safe HTML (CommonMark with the tables, task lists, autolinks and two-tilde strikethrough of GitHub, where a single newline is a line break; raw HTML in the body never passes through, only ever reaches the page as escaped text; an `http`, `https` or `mailto` link opens in a new tab, and a link with another target shows as markdown text; an image is a link to its file; a link reference definition is not read, so it stays as written), and `body_human_html`, the "For the human" part of the body, rendered the same way, so a page can show that part first, apart from the rest. `body_html` then holds the rest. The first line of the body that is not blank must start the part. If that line is a heading with the text "For the human", the part is its section, down to the next heading with the same or fewer `#` characters. If that line reads "For the human", the part is its paragraph, and a blank line after the line adds the next paragraph. With no such line, `body_human_html` is missing. `last_note_html` renders `last_note` the same way; `question_sequence` is the sequence number of the `task.asked` event the task waits on, and is missing when the task waits in no interrupt; each entry of `history` also carries its own `summary_html` beside `summary`, and `block_html` when the entry's free text (a note, question, answer, assumption or stop tail) has more than one line or any markup: then `summary_html` ends before that text, and `block_html` renders it as a block, and a `check.ran` entry also carries `output`, the check's own command output, which `summary` never carries in full. Each entry of `history` also has `line_html`: its summary without the sequence number, the time, the actor and the name of the task, rendered as `summary_html` is. For an entry with `block_html`, `summary_html` ends before the free text, but `line_html` has that text too, flattened onto the line. `notes` has the notes, questions, answers and assumptions of the task, oldest first; it is missing when there is none. Each has `sequence`, `time`, `actor`, `kind` (`note`, `question`, `answer` or `assumption`) and `html`, its whole text rendered as `body_html` is. A question has `state`: `open`, `answered` or `not answered` (the task left the wait with no answer). A wait for a task is not a question. An answer has `question`, with the `sequence` of its question and `line_html`, the first line of that question. An answer names a question only when it ends, or defers the end of, the wait of that question; an answer to a wait for a task has no `question`. An answer that a limit deferred is there once, with the actor who gave it; a later answer of the same deferral takes its place. An assumption has `state` (`open`, `acknowledged`, `rejected` or `withdrawn`), `reason_html` for the note of a rejection or a withdrawal, and `closed_by` for the actor who withdrew it. `openable_links` is a sorted list of the kinds in `links` that [`POST /api/tasks/{id}/open`](#post-apitasksidopen) accepts as file links; it is missing when there is none. It does not say that the file exists.

`withdrawn_assumptions`, missing when there are none, has one `{"sequence", "actor", "text_html", "withdrawn_by", "reason_html"}` for each assumption of the task that `acs withdraw` closed.

The `_html` fields of this API are of two groups.

- Markdown fields hold a text that a person or an agent wrote: `body_html`, `body_human_html`, `last_note_html`, `block_html`, the `html` and `reason_html` of a note, the `reason_html` and `text_html` of a withdrawn assumption, and the `message_html`, `needs_html`, `excerpt_html`, `question_html` and `text_html` of `GET /api/needs-you`. The `line_html` of a note's `question` is markdown too, with inline spans only. A markdown field is rendered as `body_html` is: an `http`, `https` or `mailto` link, a bare `http` or `https` URL, a `www.` address and a mail address become links; a link with another target shows as markdown text.
- Summary fields hold a line that `acs` wrote about an event: `summary_html` and the `line_html` of a history entry. They are not markdown. A bare `http` or `https` URL and a markdown-style link (square brackets around the text, parentheses around the URL right after) to such a URL become links; a URL of any other scheme stays plain text.

In both groups a link to a URL opens in a new tab. A task ID of this project (its prefix, a dash, then digits) becomes a link that selects that task on the page, with no reload, when that ID names a task on the board, its own `emoji` before it; one that does not stays plain text. In a markdown field, a task ID in code or in a link stays as it is, and the markup of emphasis or strikethrough at the edge of an ID does not join it to a word. A task ID is a link only when it stands as a word of its own, not as a part of a longer name or a path: it has no letter, digit, `-`, `/`, `_`, `.` or `~` right before it, and no letter, digit, `-`, `/`, `_` or file extension right after it. A `/` between two task IDs joins neither, so `ACS-1/ACS-2` links both; a path or a name at one end of such a chain keeps all of it as text. The page sets its own HTML only from an `_html` field, never from plain text.

Each entry of `sessions` also carries `background`, here, in `GET /api/tasks` and in `GET /api/project`: what the last stop of the session said about its background work. It has `known` (false when no stop said anything), `work` (missing when empty; `known` true with no `work` means none) and `before_turn` (true when a turn started after that stop, so the record can be old; missing otherwise). Each entry of `work` has `kind` (`command`, `monitor`, `subagent`, `scheduled` or `other`), `id`, `text` and, for `scheduled`, `schedule`. See [Background work](agents.md#background-work-at-the-end-of-a-turn). A session that ended, is closed or lost its process has `known` false, because its work ended with the process.

Each entry of `sessions` also carries `can_focus`: true when its own `backend` can bring its window to the front (see [`POST /api/sessions/focus`](#post-apisessionsfocus)), the fact that shows, or hides, a "jump to a window" button beside it.

A session's own hook events (`session.started` and its siblings) and its own `acs spawn` record (which names `name`, `backend` and `ref`) come from two different sources that share no session identifier, so the engine pairs them by time: a hook session takes the latest spawn record of its own agent type from before it, not one already taken by a hook session that started later. A hook session with no spawn from before it (a session started outside `acs spawn`, or one resumed by hand with no fresh spawn of its own) shows with no `name`, `backend` or `ref`, and `can_focus` false. A spawn record with no hook session after it shows on its own, state `spawned`. This is why the coordinator's own session, `sessions` on `GET /api/project` above, always carries the backend and the reference of whichever `acs start` or `acs spawn` most recently preceded its current hook session, even across a restart that left older hook sessions with no spawn of their own in between.

### `GET /api/events`

Query parameters: `after` and `before` (each a sequence number; the result keeps an event strictly between the two — `after` defaults to 0, `before` defaults to unbounded), `task`, `actor` and `type` (each one or more comma-separated exact values, an OR — the same convention `GET /api/tasks`'s own filters use), `q` (a case-insensitive match of part of the summary), and `limit` (a count, default: no limit). With no `before`, `limit` keeps the first matching events, oldest first — the same order `GET /api/stream` sends; with `before`, it keeps the last matching events instead, so a client can page backward through history from a point it already has, for the event panel's own "loads older events on scroll".

Each entry has `sequence`, `time`, `task`, `actor`, `type`, and `summary`: the same line `acs log` prints. `summary_html` renders `summary` as safe HTML, with a link for a URL or a task ID in it (see `GET /api/tasks/{id}` above). `block_html` is set under the same rule as a history entry's, and the page shows it under the line. Two more fields, both often empty: `output` is a `check.ran` event's own command output, or a failed `action.ran` event's own error text — what the event panel's own expanded row shows, since `summary` never carries either in full; `notify` is true for an event the page raises a browser notification for, with `notify_title` and `notify_text` the words it uses — see [Notifications](#notifications).

### `GET /api/needs-you`

The structured shape of the "Needs you" section of the board, in the order the page's own column shows them: `waiting` (an active task whose most recent session reported that it waits for a human in its own window — a permission prompt, for example — and has reported nothing and used no tool since, with `waits`, what it waits for, when the report gave a kind (`message` then holds the same words), and `process_gone`, true when the process that the waiting session recorded no longer runs (the page then reads `its process is gone` in place of `waits in its own window` and has no `jump to window` button; absent for a live process and for a session with no recorded process); this is not in the board's own markdown, since a table row alone had nowhere to put it), `unwatched` (an agent type that must watch, with no wait armed, and the time since), `silent` (a stale task, see [Stale tasks](running-a-project.md#stale-tasks): `id`, `title`, `emoji`, `agent`, the owner of the status, `since`, the time of the task's last event, and `state`, the state of that agent's session: `idle`, `ended`, `gone` or `none`), `needs` (one entry for each task whose status a human owns, with `needs`, `excerpt`, and `moves`, the transitions a human can do at this time), `questions` (a task in a decision interrupt whose return is not deferred, with `sequence`, the number of the event that asked), and `assumptions` (an open assumption, from any task). Every entry naming a task (every kind but `unwatched`) carries that task's own `emoji` beside its `id`, the same value `GET /api/tasks` gives it.

Each entry's own free text carries an `_html` twin beside it, rendered the same way `GET /api/tasks/{id}` renders `body_html` (see above), as markdown: `waiting`'s `message` has `message_html`; `needs`'s `needs` and `excerpt` have `needs_html` and `excerpt_html`; `questions`'s `question` has `question_html`; `assumptions`'s `text` has `text_html`.

### `GET /api/stream`

A stream of server-sent events. One `data: ...` line for each new log event, in the same shape as one entry of `GET /api/events` (including `output`, `notify`, `notify_title` and `notify_text`). After the server loads the project again, one frame `event: project` with the data `{}`; the page then fetches `GET /api/project` and the other read endpoints again, and redraws. One frame `event: refresh`, also with the data `{}`, tells the page the same when something changed that is not an event: a session's heartbeat file (`prompts/sessions`), a task that turned stale as time passed, or the server found that the process of a live session is gone. At each look, the server examines the change time of the directory. If that time changed, it also examines the files. A comment line (`: keep-alive`) every 20 seconds keeps the connection open when it has no event to send. The server watches the directory of the log and the session record directory with the system's file events. So the stream gives a new event, or the `refresh` frame of a heartbeat, soon after the write, from any process. The delay is 20 milliseconds plus the time that the server uses to read the log. The server also looks once a second, so a change with no file event comes in about one second. If the watch cannot start, the server writes one line to its log and only looks once a second.

### `POST /api/sessions/focus`

Body: `{"task", "agent"}`. It runs the backend's own focus operation for that task's own live session of that agent — cmux checks the session's recorded workspace against its own title first, falls back to a title lookup when cmux has since renumbered or reused that reference, selects whichever workspace the check settles on, raises its own window, then, on macOS, activates the cmux application itself through Launch Services (`open -b`), since macOS refuses a window's own raise once a real click gave another application the focus — and answers `{"ok": true}` on success. It changes nothing on the board: no event, no lock.

With `task` empty (or left out), `agent` names a project-scope agent type instead (ACS-124): it runs the project's own live session of that agent the same way, with no task to check first. This is the header's own button (see `sessions` on `GET /api/project` above), not a task's.

An unknown task gives status 404, the same as `GET /api/tasks/{id}`; this never applies with `task` empty. A refusal past that gives status 409 with `{"error": "..."}`, the same as a write endpoint: no live session for that agent, a backend with no way to bring a window to the front at all — a plain terminal window, or `ACS_BACKEND=none`, always refuses this way — or, for cmux, a title the workspace lookup could not settle on a single window for (nowhere in the list, or on more than one row at once); the error text names the title, and, for two rows, both references. `can_focus` on the session (`GET /api/tasks/{id}`, or `sessions` on `GET /api/project`) is false for a backend with no way to focus at all, so the page never shows the button in the first place; a title the fallback cannot settle is a 409 the button clears itself, same as any other refusal.

### `POST /api/tasks/{id}/open`

Body: `{"kind"}`, the kind of one of the task's links (`acs link ID KIND URL`), for example `{"kind": "wiki"}`. The server opens the file or the folder of that link with the system's default application: `open` on macOS, `xdg-open` on other systems. A page cannot do this itself, because a browser blocks a `file://` link from a page that a server gave. It changes nothing on the board: no event, no lock. On success it answers `{"path": "..."}`, the path it opened.

The server opens only the path that the task's own link holds. The request names no path, and the server ignores a field such as `path`. [The guard](#the-guard) applies, so a different web site cannot make the server open a link.

A file link is a `file://` URL of an absolute path on this machine (no host, or `localhost`), with no `?` and no `#`. A `?` or a `#` that is a part of a file name must be written as `%3F` or `%23`.

An unknown task gives status 404. These give status 409 with `{"error": "..."}`: the task has no link of that kind, the link is not a file link, the file does not exist, or the path is not a file and not a folder. A body that is not correct JSON gives status 400. If the opener itself fails, the status is 500 and the error has its words. The server waits 5 seconds for the opener; one that still runs then counts as a success.

The system decides what "open" does for each file type. For some types, for example an application bundle, it runs the file.

The body has a second form: `{"workdir": "files"}` or `{"workdir": "terminal"}`. It opens the task's working folder (`workdir` in `acs show`), the one that the board records.

- `files` opens the folder with the system's default application, as for a link.
- `terminal` opens a plain terminal at the folder and brings it to the front. With cmux, this is a new workspace named `ID folder`, with no command. Without cmux the server uses the Terminal application on macOS. On another system the server refuses with status 409 and says that it knows no terminal. A backend that cannot be chosen, for example because `ACS_BACKEND` has an unknown value, counts as no backend. The server gives a terminal 10 seconds to open; after that, the status is 500.

A terminal that opens this way is not a session: the server writes no event and no session record, and nothing on the board counts it. This form refuses a body that has a `path` or a `kind` (status 400), as it does a `workdir` that is neither `files` nor `terminal`. A task with no working folder gives status 409, and so does a working folder that is not an absolute path, a folder that does not exist (`the folder does not exist: PATH`) or a path that is not a folder. `GET /api/tasks` and `GET /api/tasks/{id}` carry `openable_workdir`, the ways that the server can open the folder now (`files`, `terminal`); it is missing for a task with no working folder, or one that is not an absolute path. It does not say that the folder exists.

### `GET /`

The page. It draws one of two views: the [dependency view](#the-dependency-view), which is the default, or the workflow view. The workflow view draws the project's own workflows, each as a layered graph, with every task a chip inside its status box (see `layers` and `shelf` above, and `column` on `GET /api/tasks`). The page also has the moves a selected task can do, and the right column with its "Needs you" and task tabs — see [Acting on the page](#acting-on-the-page). It holds the stream of `GET /api/stream` open and redraws what changed. After each load that it draws, the `data-sequence` attribute of its `#live-status` element holds a sequence number: the graphs, the header and the Needs you tab show the log at least up to that event. The event bar and the event panel follow the stream instead, so a dropped frame can leave them behind, and a task tab whose own read failed keeps what it showed. The number is the lowest `X-Acs-Sequence` of the answers of that load (see [Read endpoints](#read-endpoints)), so a script can tell from it how far the page is. The page runs one load at a time: all the events that arrive during a load cause one more load after it. It also loads each time the stream connects. The page gives up a load that gets no answer in 30 seconds. It then keeps what it last drew, and `data-sequence` does not change, until the next load ends.

A handful of query parameters, each read-only — none of them ever sends a write of its own, only a human's own later click does:

- `?theme=dark` or `?theme=light` overrides the browser's own light/dark preference.
- `?select=ID` selects a task once the first load finishes and shows its task tab, as if its chip had been clicked.
- `&open_move=NAME`, with `select`, opens the note box of transition `NAME` of the selected task, as if its "+ note" or "note…" control had been clicked.
- `&events=1` opens the event panel, as if the bar at the bottom had been clicked; `&expand_event=SEQ`, with it, also opens that event's own output, as if its own row had been clicked.
- `?view=dependencies` or `?view=workflows` chooses the picture. The page also writes it back to the URL when the human switches the view — see [The dependency view](#the-dependency-view).
- `&finished=N` or `&finished=all` sets how far finished tasks show from open work in the dependency view — see [The dependency view](#the-dependency-view). The page writes it back to the URL when the human changes the control.
- `&label=NAME:V1,V2` (repeatable, one for each label name) and `&id=`, `&status=`, `&category=`, `&type=`, `&workflow=`, `&needs-you=` and `&priority=`, each a comma-joined list of values (`category` spells the done category `finished`), are the filter's own selection — see [Filter](#filter) below. Unlike the others, the page writes them back to the URL itself, with `history.replaceState`, on every change the human makes to the filter; they are not plain deep links, only their initial read is.

## Acting on the page

The page does not scroll. The graph and the right column are two panes between the header and the event bar, side by side, and each has its own scroll: the wheel over the graph moves only the graph, and the wheel over the right column moves only the column. The tab strip stays at the top of the column while its content scrolls. The header does not move. A chip that a `?select=ID` link selects scrolls into view in the graph. At phone width (under 900px) the panes stack and the page scrolls as one.

The right column has a tab strip at its top: "Needs you (N)" and, while a task is selected, "<emoji> <task id>" with a close (×). One tab shows at a time, and nothing covers the graph, so the graph stays in view while a task tab is open. Selection and the task tab are one thing: a click on an unselected chip selects it and shows its task tab; a second click on the selected chip clears the selection and returns the column to Needs you. Two states, two clicks; the × on the tab, and Escape with no text box focused, do the same. The arrow keys move the selection from chip to chip and the tab follows; Enter shows the task tab of the selected chip. The human can switch to the Needs-you tab while a task stays selected: the chip stays highlighted and the strip still offers the task's tab. The chips themselves never move when the selection changes — nothing beside a chip grows or shrinks to show it is selected.

A chip's own first line is the task's own `emoji` before its ID, in the same size as the ID (ACS-133) — the value of the task's own `emoji` label, when it is exactly one emoji, else a stable pick from a fixed list of about 80 by a hash of the task's own ID, so the same task always shows the same emoji. Its title comes next, on its own, with no emoji before it (the title wraps up to two lines before it is cut, with an ellipsis), then a meta row of small badges — priority, type, an open-assumptions count, an interrupt icon — and, below that, one line per session that may still run (ACS-125), in the order the task's own `sessions` lists them: `<agent> · <state>`; the sessions that are over, `closed` or `ended`, follow as one line for each agent type and state with a count, `<agent> · closed ×3` (ACS-210), and a lone one keeps its own line. A running session adds the age of its last tool use: `<agent> · running · 12s ago`; the page words the age again every few seconds from the time it has, with no request. While it runs a tool, the line reads `<agent> · in Bash for 40s` in place of the state and that age. On a chip, a long tool name is cut and the time stays. A live session whose process is gone reads `<agent> · its process is gone · 5s ago`, with the time since the dashboard first saw the process gone. The server asks once a second whether the process of each live session still runs. When one is gone, it sends a `refresh` frame, so a session that died with no goodbye shows within two seconds. The line of the owner's last session on a stale task adds `· silent 25m` in the danger colour, from `stale` on the task. A task with a single session still gets its own line, now naming the agent; a task with several tells them apart the same way, each on its own line. The task tab's own "Sessions" section (below) reads the same wording, one row per session; a line with a count is a disclosure that opens to a row for each of its sessions, with its message.

![A chip with a long title wrapped to two lines, and two session lines telling a developer and a reviewer apart, only the developer's own line with a "jump to a window" control.](img/dashboard-chip-sessions-after-light.png)

The right column's own inner edge, the one that faces the graph, is a resize handle that runs the whole height of the column, down to the event bar, however short the content is (`cursor: col-resize`, pointer events, so a touch drag works too; ACS-119). Dragging it sets the column's width live, from 240px up to 60% of the window's own width, and the graph beside it takes whatever space is left; both tabs use that one width. A double-click on the edge resets it to the default, 320px. The chosen width is kept in the browser (localStorage), the same as the notifications choice, and never reaches the server. A blocked storage means the default width every time, and a window that shrinks below the remembered width clamps it down. At phone width the column drops below the graph, tabs and all, and has no handle.

A task ID inside a body, a note, an assumption, a history entry or an event's own summary is a link too (see the `_html` fields above): clicking it selects that task and shows its task tab, the same as clicking its chip. It works through the URL: the link's own `href` is `#task=ID`, and the page reads that from the URL on every change, with no request and no reload — the same read-only convention `?select=ID` already uses (see `GET /` below).

However it opens, the task tab's own header reads the same way the chip's first line does: the task's own `emoji` before its ID, above the title, with no emoji on the title itself (ACS-133).

![The task tab's own header: the task's own emoji before its ID, above the title.](img/dashboard-emoji-drawer-light-1042.png)

The task tab lists the task's links. A file link (see `openable_links` under [`GET /api/tasks/{id}`](#get-apitasksid)) has an "open" button, which calls [`POST /api/tasks/{id}/open`](#post-apitasksidopen). A refusal shows under the link, and stays until the next press of an "open" button.

A task view carries `stacked_on` (the base task) and `stacked_by` (the tasks stacked on it). A task view also carries `after` (the tasks it finishes after) and `awaited_by` (the tasks that list it); the task tab lists both with a link to each task, and the overlay data has "after" pairs. The dependency overlay draws each pair as an arrow from the right edge of the first task. A blocker arrow lands on the left edge of the dependent task; an after arrow, and a stack, loop out to the right and land on its right edge. Selecting either one highlights the other; the task tab lists "stacked on" and "stacked by" with a link to each task.

The task tab shows the moves open from the task's status as buttons, named by their transition, in the profile's own declared order; a blocked one is disabled, with the engine's own reason shown under it. A triggered transition is never a button: it shows as "happens by itself: TRIGGER" instead, since only a poll of its trigger makes that move. A task in a decision interrupt, or one that waits on another task, gets an answer box instead of a move button; asking is not a human action from the dashboard, so an `ask` or `ask --blocked-by` option is never shown. A task whose return is deferred gets no answer box. A line says when it returns, and for a decision interrupt it says "answered" first. The text typed in an answer box belongs to one question: the task tab and the "Needs you" column show the same text for it, and the page drops it when the answer is sent from the page. When the question is answered elsewhere, or its wait ends, while its box has the focus or unsent text, the box stays with its text, says "this question was answered elsewhere; your text was not sent", and has a "discard" button in place of the send button; a new question of the same task gets its own empty box, which does not take the focus. The page sends each answer with the number of its question. When the board refuses the answer because that question is closed, the box stays in the same way, with the words of the refusal, before the page has drawn the change. Any other box of a closed question goes away. The text typed in the task tab's own note box belongs to its task.

A move whose `note_mandatory` is true (see `GET /api/workflows` above) opens its note box the moment its button is clicked, and does not send until the box has text. Every other move can still take an optional note, behind a small "+ note" control. The task tab also carries the priority control, a note box of its own, the task's open assumptions with "acknowledge" and "reject" (it opens a note box with the key `reject:TASK:SEQ`, which does not send until it has text; the "Needs you" column's assumptions carry the same two buttons), and a "force…" control beside each move button, which opens a confirmation naming the conditions and the checks that force skips (the move's own `validators`, by name, from `GET /api/workflows`) before it sends `{"force": true}`.

A write's own answer decides what the page shows: success reloads every list and redraws; a refusal (status 409) shows the engine's own text in place, under the button that was clicked, unchanged.

![The "Needs you" column: a session waiting for input in its own window, an unwatched agent, two open questions with answer boxes, tasks in the human's own statuses with their move buttons, and an open assumption with "acknowledge".](img/dashboard-needs-you-light-1600.png)

![The task tab on a task: its body, a blocked-by link, its session, its move buttons, an open assumption, the priority control, notes, and its history.](img/dashboard-drawer-light-1600.png)

## The dependency view

The page opens on the dependency view. It draws the tasks as chips in one graph, left to right as a timeline, and the dependencies as arrows. Nothing in it is new on the server: the page builds the graph from `GET /api/tasks` and `GET /api/workflows`.

**The switch.** The header has the control `view: dependencies | workflows`. The choice is kept in the browser (localStorage, guarded like the other choices) and in the `view=dependencies|workflows` parameter of the address, which the page reads on load and writes with `history.replaceState`, like `label=`. The parameter wins over the stored choice. With neither, the page opens on the dependency view. The `all dependencies` toggle belongs to the workflow view: the dependency view hides it and always draws every arrow.

**The nodes.** The graph has a chip for each task that passes the filter and is not in a final status. A task in a final status shows, muted, when it lies within N hops of open work. The open set is every task that passes the filter and is not in a final status. The page walks from the open set over dependencies, in both directions, through final tasks only, and stops at depth N; a final task shows when a path of at most N edges joins it to the open set and every task between is itself a final task that shows. A dropped task never shows and the walk does not pass through it: the page counts a task as dropped when its status is final and named `dropped`. N = 0 shows no final task. The choice `all` shows every final task that passes the filter, connected or not. The header control `finished within [N] hops [none] [all]` sets N: a number field with a stepper, then two buttons, `none` (0) and `all`, which puts the word `all` in the field; typing or stepping a number leaves `all`. The choice is kept in the browser (localStorage, guarded like the other choices) and in the `finished=N` or `finished=all` parameter of the address, which the page reads on load and writes with `history.replaceState`, like `view=`; the parameter wins over the stored choice. With neither, N is 1. The control belongs to the dependency view and the workflow view hides it. The chip is the chip of the workflow view with one more line: the name of the workflow and the name of the status, drawn under the status that the workflow view draws the chip in. The attribute `data-category` of the chip holds the category of that status, and four colours follow it: `todo`, `active`, `frozen` and `done`.

**The edges.** One arrow for each pair of the overlay with every dependency: a `blocks` arrow from the blocker to the blocked task, an `after` arrow from the earlier task to the later one, and a `stacked` arrow from the base to the stacked task. A pair with an end that is not a node has no arrow. A `blocks` arrow leaves the right edge of the first chip and lands on the left edge of the second. An `after` arrow and a `stacked` arrow leave the right edge of the first chip and land on the right edge of the second. The arrows have right angles only. The arrows of the selected task stand out.

**The timeline.** A layer is a column of chips. A blocker is in a layer before the layer of the task it blocks. A task that finishes after another, or is stacked on it, is in a later layer, so its right edge is right of the other right edge. Layers do not overlap, so this holds whatever the width of the chips.

**ELK.** The Eclipse Layout Kernel (`elkjs` 0.9.3, licence EPL-2.0) gives the places and the routes. The page runs it in a web worker, from `/vendor/elk-api.js` and `/vendor/elk-worker.min.js`: the layered algorithm, direction `RIGHT`, orthogonal edge routing. Each chip has three ports on fixed sides: west, for arrows that land from a blocker; east, for arrows that leave; and a second east port, for arrows that land from an earlier task or a base. The page measures the chips, sends their sizes to ELK, and places each chip absolutely where ELK says. It draws each arrow as one SVG path. Rendering is the page's own: ELK draws nothing. A chip changes size only when its text changes, so ELK runs again only when the nodes, the arrows or a chip's size change. A selection reuses the last layout.

**Boxes by properties.** The row `group by`, under the filter, shows in the dependency view only. It has one toggle for each property that the filter offers, except `id`: `status`, `category`, `type`, `workflow`, `needs-you` and `priority`, then each label name that the tasks carry, except `emoji`. A click adds the property at the end of the order. A second click removes it. The order shows as numbers on the toggles. The page keeps the order in the browser (localStorage, guarded like the other choices) and in the `group=KEY1,KEY2` parameter of the address. A key is a fixed property, or `label:NAME` for a label, for example `group=label:initiative,status`. A bare name that is not a fixed property is read as a label, so `group=initiative` means `label:initiative`, and the page writes the new spelling at once. The page reads the parameter on load and writes it with `history.replaceState`. The parameter wins over the stored choice. A key that no shown task has stays in the order and does nothing.

The first property makes one box for each distinct value among the shown tasks. The box has the value as its title, with three exceptions: `needs-you` reads `needs you` and `does not need you`, `priority` reads `P3` (the number of the task) and `no priority`, and the category `done` reads `finished`. Inside each box, the second property does the same, and so on. A task sits in the deepest box that its properties allow. Every fixed property has a value for every task, so a task is always in a box at that level. A task without the label of a level sits outside the boxes of that level and deeper. A box with no task, directly or deeper, is not drawn. The filter applies first, so the boxes hold only the tasks that show. `needs-you` and `status` change with the event stream, so a task moves from box to box without a reload. Each box is a `div.dep-box` with `data-box-id`, `data-box-title` and `data-box-parent`.

Each box is an ELK compound node with its title as its label and padding for it. The root has `hierarchyHandling: INCLUDE_CHILDREN`, so ELK lays out the whole hierarchy as one layered graph. A blocker in one box is in a layer before the task it blocks in another box, and the timeline holds across boxes. Each arrow joins the ports of two tasks. No arrow joins a box. The arrows cross the borders of the boxes at right angles.

**What stays the same.** A click on a chip selects it. The right column, the tabs, Needs you, the filter, the event panel and the deep links `select=` and `open_move=` work in both views. The arrow keys move the selection in layout order, left to right and then top to bottom, and Enter shows the task tab. A redraw keeps the selection and the scroll position of the graph pane.

## Workflow headings

Each workflow's own graph sits under a heading bar (ACS-112): the workflow's name, at about twice the size of a status title, and on the same line, `N active · M need you`, its own live `counts` from `GET /api/workflows` above. "need you" is highlighted once that number is not zero; a title on the two numbers says they are the workflow's own totals, unaffected by the filter below. A click anywhere on the bar, or on its own chevron, folds the workflow down to its bar alone and expands it again; the collapsed state is kept in the browser (`localStorage`), per project and per workflow name, the same guarded read/write the notifications choice and the column width already use — a blocked storage just means every workflow stays expanded, the default. The bar's own numbers, and the fold itself, both update live, over the same stream a new chip or a "Needs you" entry does.

![Two workflows, ops folded down to its bar alone; delivery's own heading shows "2 need you" highlighted.](img/dashboard-workflow-heading-light-1042.png)

Under a done status, the list is folded and shows its count (ACS-156). When opened, it lists the tasks newest first: the time each reached its status, then the id, both latest first. Each entry is its emoji, its id and its title. The id is a button. A click selects the task and shows its tab, as a chip click does. A second click on the selected entry clears the selection and returns the column to Needs you. The selected entry has a border. A selection from a text link or `?select=` opens the list that holds the task. The arrow keys move among chips only.

## Filter

The filter narrows the picture to the tasks that match. It works on the properties of a task (ACS-177) and on its labels (ACS-131), with one mechanism for all of them.

The filter also narrows the "Needs you" panel: a `waiting` item, a `silent` item, a `questions` item, an `assumptions` item or a `needs` item whose task does not match is left out. A line at the top of the panel reads "N hidden by the filter", with a "clear" button. `unwatched` items name no task and always show. The tab title's count and the header's counts do not follow the filter.

**The properties.** A bar under the header's controls holds the filter. A (+) button opens a menu of the properties that the filter does not hold yet. The seven fixed properties come first, in this order, then a thin rule, then one entry for each label name that the tasks carry (the union of every `labels` map from `GET /api/tasks`). The bar shows whenever the board has a task, because the fixed properties always exist.

| Property | Values |
| --- | --- |
| `id` | The id of every task, newest first. The search box is always shown. |
| `status` | The status names seen, one entry for each name, also when two workflows have a status of that name. |
| `category` | `todo`, `active`, `frozen` and `finished`. `finished` is the profile's `done` category. Only the filter and the address use that word. The profile, the chips and the counts keep `done`. |
| `type` | The task types seen. |
| `workflow` | The workflow names seen. |
| `needs-you` | `yes` and `no`. A task is `yes` while some `waiting`, `silent`, `needs`, `questions` or `assumptions` item of `GET /api/needs-you` names it. The value follows the stream: a task leaves the picture when its item clears. |
| `priority` | The distinct priorities seen, ascending, then `none` for a task with no priority. |
| a label name | The values of that label across the tasks. |

![The (+) menu open, listing the two label names ("area", "prio") this project's tasks carry.](img/dashboard-label-filter-add-light.jpg)

Choosing a property from the menu adds it as a chip, "TITLE: SUMMARY ▾", with every one of its values, currently on the board, selected. This is the widest match that a new property can give. The summary reads "all" once every listed value is selected, the selected values themselves (sorted) once there are at most three, and "N of M" past that, including "0 of M" with nothing selected at all.

A click on a chip's toggle opens its dropdown: one checkbox for each value, each change applying live. A search box narrows the list once it holds more than ten values. "select all" and "deselect all" act only on the values that the search lists. Each row has an `only this` button at its right end, shown while the pointer is over the row or its checkbox or button has keyboard focus, and in the tab order after the checkbox. A click selects that value and deselects every other value of the property, listed by the search or not. The dropdown and its search stay as they were. A value that has since disappeared from the board stays in the list, checked and greyed, marked "(gone)", so a filter read from a shared link keeps its meaning. Esc, or a click outside the bar, closes the open dropdown — at most one at a time. A chip's × drops its property from the filter. A "clear" button, shown only with a non-empty filter, drops every property at once.

**The id paste.** The search box of the `id` dropdown accepts a list of ids, pasted or typed and confirmed with Enter. A plain keystroke only narrows the list. Text that holds two or more items, separated by commas, spaces or newlines, selects exactly the ids among them that name a task on the board. The box ignores unknown items and then clears its search. With no known id, or with one item, the text stays a search.

![A chip's own dropdown, narrowed to the values that contain "a", with "select all" and "deselect all" above the list.](img/dashboard-label-filter-dropdown-light.jpg)

![Two chips active at once, "area" and "prio", combined as an AND; the hidden count beside "clear" says how many tasks fail it.](img/dashboard-label-filter-chips-light.jpg)

**The match.** A task matches the filter when, for every property that the filter holds, one of the selected values of that property is the task's own (an OR within a property, an AND across properties — the same as repeating `acs list --label`). A property with nothing selected matches no task. A label that the task does not carry fails the match. A non-empty filter hides every chip of a task that fails it, from the layered graph alike, and a count beside the bar (`N hidden`) says how many. The header's category counts and the workflow bars' counts are unaffected, and so are a selected task's tab and its move buttons. The same match also filters the event panel (below): an event whose task fails it is left out, the same as a hidden chip, while an event with no task (a project-scope one, such as `session.started` for the coordinator) always shows. This is a client-side filter only. `GET /api/tasks` and `GET /api/events` have no filter parameter, because the page already holds every task's full view once `GET /api/tasks` loads.

**The address.** The filter lives in the URL (see `GET /` above): `label=NAME:V1,V2` once for each label name, and one parameter for each fixed property — `id`, `status`, `category`, `type`, `workflow`, `needs-you` and `priority` — each a comma-joined list of values. The page reads them on the first load, and writes them back with `history.replaceState` on every change, in the order in which the properties were added to the bar. A reload or a link built from the current URL keeps exactly what was selected. `category` spells the fourth value `finished`. A property with nothing selected writes its parameter with an empty value. Each value is `encodeURIComponent`-escaped before it joins its list with a plain comma, so a value that holds a comma or a colon still round-trips. A link of the earlier format, with `label=` only, keeps working.

## Attention and the stream

The dashboard interrupts the human, so that a browser tab open in the background is enough: a count on the tab, a notification, and a panel with the full event stream, pulled up from the bottom.

### The tab and the favicon

The tab title is the project's name (`GET /api/project`'s own `name`) alone, or with the "Needs you" count (the sum of its six kinds) appended once that count is not zero — `acs`, or `acs 3` (ACS-110). It never repeats the project's own `emoji`: the favicon already carries it, so the title does not say it twice (ACS-133). The page's own `<title>`, `acs dashboard`, is only the fallback shown before the first load answers.

The page's own header, above the graph, keeps the project's `emoji` before its name.

![The header, its own emoji before the project's name.](img/dashboard-emoji-header-light-1042.png)

The favicon carries the project's own `emoji` fact instead of the tab title. With no project `emoji`, it stays exactly as before this field existed: blank, then a plain mark once the count is not zero. With one, the page draws it on a 64-pixel canvas, centered, in the system's own emoji font, and keeps that as the favicon regardless of the count; once the count is not zero, the same plain mark draws again on top of it, in one corner, so the emoji still shows through. A screenshot of the page cannot show a browser's own tab strip. Open the page and watch the tab itself to see it.

![The favicon a project's own emoji draws, plain.](img/dashboard-emoji-favicon-plain-64.png)
![The same favicon with the count mark drawn over its own corner, once "Needs you" is not zero.](img/dashboard-emoji-favicon-marked-64.png)

### Notifications

A small control in the header, "notifications: off", asks the browser's own permission the first time a human clicks it, never on load. A second click turns notifications back off; the choice stays in the browser (`localStorage`), never sent to the server.

Browser permission is not the whole chain: the browser can be granted permission for the page and still show nothing, because the operating system itself blocks that browser from raising any notification at all, silently, with no error on either side. On macOS, this is a per-browser setting under System Settings, Notifications. So the moment the control turns on, it fires one test notification of its own — "acs dashboard: notifications are on" — the only way for a human to see, at once and with their own eyes, whether the whole chain actually reaches the screen. If the browser instead reports an error building that notification, or the notification's own error event fires (a failure the page itself can see, unlike the silent system-level block above), the control shows "notifications: on, but the browser showed nothing" instead, naming the system's own notification setting as the likely cause.

Once on, and once the browser has granted permission, an event with `notify: true` (see `GET /api/events` above) raises a browser notification with `notify_title` and `notify_text`. The decision — which event notifies, and what it says — is made once, on the server, never in the page:

- a task that enters a status a human owns: the title is the task, the text is that status's own needs line;
- a task that opens a new decision interrupt (a new open question): the title is the task, the text is the question;
- `session.waiting`: the title is the task, the text is the session's own wait message, or what it waits for and for which tool, for example "developer waits for a permission to use Bash";
- `session.unwatched`, for an agent type the profile marks `watch: true`: the title is the agent type, the text says it has no wait armed.

Nothing else notifies — in particular, never a `task.assumed` event. Clicking a notification focuses the page and selects the event's own task.

A headless browser cannot show a notification. This part of the page has no screenshot; tests that run under `go test` cover the server's own decision above, and the toggle's own state (on, off, blocked, or on but showing nothing) from the stored choice and the browser's permission, instead.

### The event panel

One line at the bottom shows the latest event, live. Clicking it pulls up a panel: a list that fills live, newest first. It has filters for task, actor and kind, each one taking more than one value, an OR; a text search of the summaries; and a pause that holds the list still while events keep arriving in the background. Clicking an event selects its own task; a `check.ran` event, or a failed `action.ran` event, expands to its own output. Scrolling down loads older events.

![The event panel pulled up, with its filters, and a check.ran event expanded to its own output.](img/dashboard-events-panel-light-1600.png)

### Jump to a window

A live session with a recorded backend reference gets a "jump to a window" button, at the end of its own line on the chip and in the task tab's own session row (see `can_focus`, `GET /api/tasks/{id}` above, and `POST /api/sessions/focus` above). Clicking it brings that session's own window to the front, on this machine, even once cmux has renumbered or reused the recorded reference and the button had to fall back to a title lookup to find it, and changes nothing on the board. A refusal (status 409) shows the engine's own text beside the button that was clicked, the same as a refused move, but clears itself after a few seconds instead of waiting for the next click — nothing else about a focus button ever revisits it.

![The task tab's own session row, with the "jump to window" button next to a live, cmux-backed session.](img/dashboard-focus-button-light-1600.png)

The header carries the same button for each project-scope session, `sessions` on `GET /api/project` above: "coordinator ↗", and one more for each other project-scope agent type the profile declares that also has a live, focusable session, in that same order. An agent type that is not live, or cannot focus, gets no button at all, never a disabled one; the header redraws on every stream event, so a coordinator session that starts, ends, or changes backend updates it with no reload.

![The header's own "coordinator ↗" button, top right, on a fixture with a live, cmux-backed coordinator session.](img/dashboard-coordinator-button-light-1600.png)

## Write endpoints

Every write endpoint acts as the actor `human`, through the same functions the CLI uses. On success, it returns status 200 with the full detail view of the task, the same shape as `GET /api/tasks/{id}`.

A refusal from the engine gives status 409, with `{"error": "..."}`, the same text the CLI would print. Three examples of a refusal: a validator that does not pass, a status that does not exist, or a task that does not exist. A body that is not correct JSON gives status 400.

| Method and path | Body | Engine call |
|---|---|---|
| `POST /api/tasks/{id}/move` | `{"to", "transition", "note", "force"}` | `acs move` |
| `POST /api/tasks/{id}/answer` | `{"text", "question"}` (`question` is optional: the `question_sequence` of the question that `text` answers) | `acs answer --question` |
| `POST /api/tasks/{id}/ack` | `{"sequences"}` (a list of numbers. An empty list, or none, acknowledges each open assumption) | `acs ack` |
| `POST /api/tasks/{id}/reject` | `{"sequence", "note"}` (the note is required) | `acs reject` |
| `POST /api/tasks/{id}/note` | `{"text"}` | `acs note` |
| `POST /api/tasks/{id}/priority` | `{"priority"}` (a number, or `null` to clear it) | `acs edit --priority` |

An answer that names a `question` is refused when that question is not the open question of the task, and nothing is written. The status is 409, and the body is `{"error": "...", "question_closed": true}`. The error is `that question was already answered; the task now asks another`, or `that question was already answered` when the task waits on no question. A question whose answer is recorded and whose return is deferred is still open for this endpoint, so an answer that names it is accepted. The page and the read endpoints do not list that question, because it has an answer. An answer with no `question` answers the open question, whichever it is.

`transition` is optional: the name of the one transition that the move can use. The server refuses it when that transition does not lead from the task's status to `to`, or when a trigger fires it. Without it, the server takes a transition that leads to `to`.

A move that runs a check validator, or an action, does not answer until the check or the action stops. The request waits as long as the move itself takes.
