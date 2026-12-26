# The dashboard API

`acs dashboard [--url] [--port N] [--open] [--no-reexec]` starts a small HTTP server for one project. It is for the human only. With `--url`, the command starts no server and only prints the address. This page lists the API in full. See [the command reference](command-reference.md#acs-dashboard) for the command itself.

## The addresses

`GET /next/` serves the dashboard, the one page of the server. `GET /` answers with status 302 and sends the browser to `/next/`. Thus the address that `acs dashboard` and `acs dashboard --url` print leads to the page.

- A link of the form `/#task=ID` opens that task, because a browser keeps the fragment across the redirect.
- `GET /?select=ID` answers with status 302 to `/next/#task=ID`.
- The redirect drops each other query parameter.
- No file of the page has an address at the root: `/app.js`, `/style.css` and `/index.html` give status 404.

`GET /next/manifest.webmanifest` is the web app manifest of the page, with the name of the project. Chrome ("Install page as app") and Safari ("Add to Dock") can offer to install the page as an app; see [The dashboard as an installed app](dashboard-app.md).

`GET /next/icon` is the icon of the page. For a project with an emoji, it is an SVG picture that holds the emoji, and the manifest names it. For a project with no emoji, it is the PNG file `icon-192.png`. The answer has an `ETag`, and the browser asks each time if the icon changed.

## The page

The page has a header, a column on its left and a list of tasks. The column holds the [saved views](#the-saved-views) and, under them, the [filters](#the-filters). The header holds the button that hides the column, [the emoji and the name of the project](#the-project-in-the-header), the [search](#the-search), [the roles of the project](#the-roles-in-the-header) and [the state of the board](#when-the-board-stops-answering). The top of the list has the name of the open view, the number of rows that it shows and the controls that [group and order](#the-groups-and-the-order) them. Each task of `GET /api/tasks` is a row of two lines with a fixed height. A long text is cut with an ellipsis.

A row has four columns, each with two lines: the emoji and the ID, the title, the status, and the session.

- Title column, line 1: the title. Line 2: the mark of one session, the chips of what the task needs from you, the chips of its relations, and a text. The text is the first line of the open question when the task has one, else of the last note that is not empty, without its markdown marks.
- Status column, line 1: the status. Line 2: the type of the task (`feature`, `bug`, `ops`, and so on).
- Session column, line 1: the mark of one session with its agent, or the owner of the status when no live session of the owner is shown. Line 2: the age of that session's last sign of life. While the session runs a tool, the tool's name and its time take the place of that age. For a session whose turn is over, the age is that of [After a turn ends](#after-a-turn-ends).

A row of a task that needs something from you has an orange edge on its left, and one chip for each need, in this order: `question` (its tooltip is the question), one chip for the open [items](concepts.md#items) of each type that has a card, such as `1 assumption` or `N assumptions`, `proposal`, `review` or `blocked` (the status that you own), and the kind of permission that a session waits for in its window, or `permission` (its tooltip says which agent waits). The last chip is `failed move`, for a [triggered move whose action failed](profile-reference.md#triggers); its tooltip has the move, the action and what the action printed. This chip goes when the move is made or the task leaves the status another way, not when the trigger stops firing. A task has at most one chip of each kind. A row with none of them has no orange edge. These are the values of the `Needs you` block of the filter. All but `failed move` also have a card in [What waits for you](#what-waits-for-you).

The session cell shows the owner of the task's status. When the owner of the status is an agent type and the task has a live session of that type, the cell shows that session; with several, it shows the one with the youngest sign of life. A live session of another agent type is not on the row, but the detail lists it. With no live session of the owner, the cell shows the name of the owner alone: the agent type, `you` for the human, or `system`. A task with no owner (done, dropped, or in a status that waits for an answer or for another task) has an empty cell. A session that is `closed` or `ended` does not count, and a task with no session has no mark. The head of the detail shows what the cell shows. The sign of life is the latest of the session's start, its last change of state, its last tool use and the start of the tool that it runs now.

- Moving bars, `12s ago`: the session is in a turn, it runs no tool and its sign is younger than 90 seconds.
- A dashed `?`, `no sign for 10m`: the session is in a turn, it runs no tool and its sign is older.
- Moving bars, `Bash · 10m`: the session runs a tool. The line names the tool and how long it has run, however long that is. A long name is cut, and the time stays whole.
- `!`, `waits for you · 2m`: the session waits in its window.
- `×`, `process gone · 5s`: its process is gone. The age counts from the last sign of life.
- A ring, `starting · 4s`: acs started the session, and it has not started a turn.
- A mark and words for a session whose turn is over: see [After a turn ends](#after-a-turn-ends).

An age, and the time of a tool, is in the largest whole unit: `s`, `m`, `h` or `d`. So that an age of up to 99 years stays in its box, one of 100 days or more is in weeks (`14w`), and one of 100 weeks or more is in years of 365 days (`1y`).

The colours follow the light or dark setting of the browser. When the list is 640 pixels wide or less, the session column gives way: the mark moves to line 2, and the agent, the tool and the age do not show. At 430 pixels or less, the status column gives way too, and with it the status and the type.

The page reads the whole list once, and then asks `GET /api/tasks?since=N&epoch=E` for what changed. It writes only the part of a row that differs. Between two events, it counts the ages itself. `GET /api/stream` keeps the list current. After each read of the list that it draws, the `data-sequence` attribute of the `#live-status` element holds the `X-Acs-Sequence` of that read, so a script can tell how far the page is.

The reads that follow the stream run in rounds, one round at a time: the events that arrive during a round share the next one, so a burst of events does not start a read for each of them. A task that you open while a round reads the list is read in that round; one that you open later in the round is read when the round ends. 30 seconds after a round starts, the page stops each request of the round that has no answer. A stopped read of the list or of the project counts as no answer from the board. A stopped read of the open task, of what waits for you or of the workflows does not, and the page asks for it again.

The page counts the tasks that need you, by the rules of [the badge](dashboard-app.md#what-the-badge-counts). The filters do not change this count. The title is the number, the name of the project (`GET /api/project`) and the word `dashboard`, for example `(3) myproject dashboard`. With no task that needs you, the title has no number. It calls `navigator.setAppBadge` with the number, and `navigator.clearAppBadge` when the number is zero. A browser without these calls gets the title only.

### After a turn ends

The words come from what the harness reports: the [`background`](#get-apitasks) of the session and the tool calls of its `subagent`. The page does not look at processes.

| What the session left | The line | Mark |
|---|---|---|
| a command that runs in the background | `waits for a command · 5m` | quiet bars |
| a monitor | `watches · 5m` | quiet bars |
| a background subagent | `a subagent works · 5m` | moving bars |
| a subagent that uses a tool now | `subagent: Bash · 12s` | moving bars |
| work of another kind | `background work runs · 5m` | quiet bars |
| a scheduled prompt | `wakes itself · next in 12m` | a dot |
| nothing | `idle · ended 5m ago` | a dot |
| no report | `turn ended 5m ago` | a dot |

- Quiet bars are bars that do not move.
- The age of a line for work that runs counts from the end of the turn. The age of `subagent: Bash` is the time of that tool call.
- With more than one piece of work, the line is that of the first one in the order of the table, and `+2` counts the other pieces.
- The tooltip of the line lists each piece of work with its kind and its short text.
- On a row with no room for the whole line, the words are cut. The count and the age stay whole.
- `next in` is the time of the next scheduled prompt. The page reads it from a schedule in the five fields of cron, in the local time of the browser. For a schedule that it cannot read, or whose first time after the end of the turn is already past, the line is `wakes itself · 5m`, the time since the end of the turn.
- A session has no report when its harness said nothing about background work, or when a turn started after the report.
- A session in a turn that its own background work started reads as any session in a turn. The tooltip of its line says `started by its own background work`, unless the session waits in its window or its process is gone.

### The project in the header

After the button that hides the column, the header shows the `emoji` and the `name` of [`GET /api/project`](#get-apiproject). A project with no `emoji` shows its name alone. The name and the emoji take at most 20 times the font size; a longer name is cut with an ellipsis in any window. In a window with too little room, the name is cut first, down to a width of about six letters; only then do the roles give way. Its tooltip has the full name. In a window of 430 pixels or less, the name and the emoji do not show; while a restart waits, they do not show in a window of 680 pixels or less. A change of `name` or `emoji` in `acs.yaml` shows with no reload.

### The roles in the header

The header shows one entry for each agent type of the profile with project scope, the coordinator first and the others in the order of their names. An entry has the name of the role and the mark of its session. The mark and its rule are those of a row (see above), from `sessions` of [`GET /api/project`](#get-apiproject). A session that waits in its window has the `!` in the colour of "needs you". A role with no session, or whose session is `closed` or `ended`, has the mark of no session, an empty dashed ring.

Hover an entry to see the name of the session and the words of its line, with the age as on a row (see above and [After a turn ends](#after-a-turn-ends)), and the list of its background work. A click asks the server to show the session's window ([`POST /api/sessions/focus`](#post-apisessionsfocus) with no task), for a session that has `can_focus` and a `ref`. A click on an entry whose session cannot show its window does nothing.

With more than four roles, the header shows the first four and `+N roles`. That entry has the mark of the most urgent role that it hides: one that waits in its window, then one whose process is gone, then one with no sign, then one that works, then one with quiet bars, then one that starts, then one with a dot, then one with no session. A click opens a list of the hidden roles, with the same entries. `Escape` or a click outside closes it.

The header keeps its height. In a narrow window, the names of the roles are cut. In a very narrow window, the roles themselves are cut, and `+N roles` stays whole. While the board does not answer, each mark is `not known`. A change of a project session shows with no reload by you.

### When the board stops answering

The header says `Reading the board…` until the stream is open and the first read of the board works. A read of the board is a read of the tasks and of the project. It says `Up to date` while the stream is open and the last read of the board worked. While a [restart on a new binary](#restart-on-a-new-binary) waits, it says instead, for example, `A new version is installed. The restart waits for the move of ACS-1.` It names at most three writes; with more, it names two and counts the others, and its tooltip names them all. When the stream breaks, or a read of the board fails, it says `No answer for 12s`. The time counts from the last answer that the page got from the board: a read of the board that worked, or a frame of the stream while the page was up to date. The stream gives a sign of life every 5 seconds, so on a board with no events, when the server stops, the time starts below 5 seconds. When the stream is open but gives no frame of any kind for 15 seconds, the page counts it as no answer. The page then closes the stream and opens a new one, because a dead connection gives no error and no frame. When the new stream answers, the page reads the board again, and is up to date when that read works. Only time in which the page itself ran counts to the 15 seconds. After the machine slept, or in a tab that the browser slowed down, they start again. A sign of life on its own, while the page is up to date, starts no read and draws no row.

While there is no answer:

- A banner above the list says the time of the last read that worked: the page shows the board as it was then. When no read has worked, the banner has no time, and the count in the header starts when the page opened.
- Each session mark, in the header, the rows and the detail, is the dashed `?` with `not known`, and its line says `not known · last 3m`. This is also true for a session that is `closed` or `ended`. No row has a permission chip, and the detail has no permission card.
- The head of the detail of a task with no live session of its owner shows the name of the owner alone, as the row does. It does not say that the task has no session.
- The status, the title and the text of each task stay. The filters keep the values that they had when the answers stopped, so no row leaves the list while there is no answer. The counts of `need you` on the group headers keep them too.
- You can still use the buttons and the boxes that write. A send that fails keeps its text.

Before the words about the board, the header has the words about the
[relay](command-reference.md#acs-relay): `Last pass 2m ago`, with the age of
the last polling pass, or `No pass yet`, or `The relay does not run`. They
come from `relay` of [`GET /api/project`](#get-apiproject). While the board
does not answer, they do not show. They also do not show in a window of 680
pixels or less, and while the search field takes the place of the name and the
roles.

The browser connects the stream again by itself. When the server answers the request for the stream with an error, the browser gives up, and the page opens a new stream 2 seconds later. After a read that fails while the stream is open, the page reads again 2 seconds later. When the stream is open and a read works, the banner goes, the marks come back and the header says `Up to date`, with no reload by you.

### Acting from a row

A click on a row selects it and opens its [detail](#the-detail-of-a-task), and `j` and `k` walk the rows that show. One row at most is selected. The actions of a row are an overlay at its right end. They show only while the pointer is on the row, and nothing else in the row moves. While they show, they cover the cells under them.

- A filled button with an arrow is a move. The row has one for each move of the task's `moves` that has a `shortcut`, in the order of that number; the profile chooses them for each status ([Shortcuts](profile-reference.md#shortcuts)). When the status lists them (`shortcuts_listed`), a row too narrow for them shows the first ones that fit, each with its whole name, and the menu has the others; the note, window, PR and menu buttons keep their place (when the list is 430 pixels wide or less, only `⋯` shows). Press a move button to open a box with a note field. Nothing is sent before you send. When the move has `note_mandatory`, the send button is off while the field is empty.
- A dashed button opens a box for a note alone.
- After a divider: `window` asks the server to show the session's window, for a session that has `can_focus` and a `ref` and is not `closed` or `ended`. `PR` opens the `pr` link in a new tab. The `⋯` button, or a right click on the row, opens a menu: every move, with the moves of the shortcuts first, in their order; `✎ Note`; the links, the working folder (see [the detail](#the-detail-of-a-task)) and one `window` entry for each session; and `Copy the id`, which copies the task's id to the clipboard and shows `Copied` and the id, for example `Copied T-1`, for 6 seconds. A page that the browser does not serve from a secure origin has no clipboard, and shows `Could not copy` and the id. The server opens a file link ([`POST /api/tasks/{id}/open`](#post-apitasksidopen)). A link that is not a web page or a file is listed but off.

Each box keeps its text for its task and its move, in the storage of the browser, until you send it. `Escape` or a click outside closes the box. `⌘↵` or `Ctrl+Enter` sends. A refusal stays in the box, with your text. A refusal of an action that has no box shows for 6 seconds. The page sends the move by its name, so the server refuses it for a task that left the status of the box. When the list is 430 pixels wide or less, a row shows only `⋯`.

On the selected row, `m` opens the box of the first of the task's `moves`, in the profile's order, whatever the row offers; `n` the note box, `f` shows the window and `p` opens the PR. No key acts while you type in a field, or on a selected row that the filters or a folded group hide. `Escape` with a box or a menu open closes that. If not, it closes the [detail](#the-detail-of-a-task), and with no detail open it clears the selection. The page cannot force a move.

### A request in progress

While a request of the page has no answer, the button that sent it shows a spinner and the word for what it does: `Moving…`, `Adding…`, `Answering…`, `Opening…`, or for the close of an item `Closing…` (for an assumption, `Acknowledging…` or `Rejecting…`). With the "reduce motion" setting of the system, the spinner is a still mark. The entry of a role in the header keeps its name, and the spinner takes the place of its mark.

The button takes no second press, and it keeps the focus. The text field of the box or of the card is dimmed, and you cannot change it. While the request runs, `Cancel` of a box reads `Close`: it closes the box and does not stop the request. After two seconds, the line under the text field says how long the request has run, and counts. When the server runs a check or a script for the move ([`GET /api/tasks/{id}/running`](#get-apitasksidrunning)), the line names it, for example `a check runs (make test), 40s`.

The row of a task and the head of its detail show a small spinner until the answer comes in these cases:

- You closed the box of the request, or you left the detail of its card. A refusal of such a request shows for 6 seconds, as a notice.
- The request opens a link, a folder or a window of the task. The spinner shows also while the button of the request is in view, because the buttons of a row hide and the menu closes.

### The keyboard focus

An action by keyboard keeps the keyboard focus on a control. When the control that had the focus leaves the page, hides or turns off, the focus goes to what replaced it. A box or a menu that closes gives the focus back to what opened it. When no control takes its place, the focus goes to the selected row. When no row is selected, it goes to the list. When the selected row does not show, because an open detail covers the list, it goes to the open tab of the detail. When a row or the list has the focus and `j` or `k` selects another row, the focus goes to that row. `Escape` in the filters, and a choice in `Group by` or `Order by`, give the focus to the selected row or the list. The pointer does not move the focus in this way, and a modifier key or a shortcut of the browser does not either.

### The detail of a task

A click anywhere on a row, or `Enter` on the selected row, opens the detail of that task beside the list. A click on a button or a link of the row does only what that control does. A drag that selects text in a row opens and closes nothing. A click on a row that closes a box or a menu only selects the row. A click on the row whose detail is open closes the detail and clears the selection. The ✕ or `Escape` also closes the detail. Back closes a detail that you opened from the list. When the detail changes from one task to another, the page adds no history entry, except for a click on a card of the Map tab. Drag the left edge of the detail for the width; a double click on the edge puts the default width back. The browser keeps the width, and the address keeps the open task (`/next/#task=T-1&tab=task`), so a reload opens it again. For an address with a task that is not on the board, the page shows one line that says so, and no detail.

A window needs room for the left column (if open, at the width that you set), a list of 260 px and a detail of 340 px: 824 px with the column at its default width of 224 px, or 600 px with the column closed. In a narrower window, the open detail takes the whole width under the header. The column and the list are not shown, and the edge for the width is not there. The key `[` still hides or shows the column, and the page keeps the change: it shows when the detail closes. The row keys (`j`, `k`, `Enter`, `m`, `n`, `f`, `p`) and the number keys of the views do nothing. The find key `\` does not open the column when the detail would then cover the list. The banner stays in sight above the detail. A box or a menu of a row, and the emoji picker of a view, close; a box that the detail opened stays. A text in [the search](#the-search) closes the detail, so that the list that the text narrows is in sight. A close of the detail gives the list back with its selection and its scroll place. A change of the window's width switches at once, with the task still open. The tabs go to a second line when one line has no room.

The head of the detail shows the emoji, the ID, the task's type (its tooltip names the workflow too), the status with its age, and the mark of the session. Below it the detail shows the moves with the boxes of the row, the links, the working folder and the session windows. Beside the working folder it has two actions, "Open in Finder" ("Open folder" on a system that is not macOS) and "Open in terminal"; the row's menu has the same two. A refusal shows as the other refusals of the page do. `openable_workdir` in the task answer lists `files` and `terminal`, the ways that the server can open the folder; an action is off when its way is not in the list. It has four tabs, and the address keeps the open one (`tab=task`, `tab=notes`, `tab=history` or `tab=map`). If the page cannot read the task, the tab says so, and the page tries again.

- **Task** shows the sessions, the "For the human" part of the body, the rest of the body under "Written for agents" (closed until you open it), and the facts of the task.
- **Notes** shows the notes, questions, answers and items of the task and the notes of its moves, newest first, formatted. Each entry names its kind and its actor, and shows its age; the full time shows on hover. An answer names its question, and a question says whether it is open, answered or not answered. The entry of an [item](concepts.md#items) says whether the item is open or how it closed (an assumption is acknowledged, rejected or withdrawn), with the note of the one who closed it. A long entry is clipped, and "Show all" opens it in place. It stays open until you close the detail or open another task. The note of a move is an entry of the kind `move`, and it names the move (`review → in-development`). A move that no actor wrote a note for is not there. The text that the engine writes for a move that a trigger made is not a note.
- **History** shows one line for each event of the task, newest first, under the day of the event: the time, the actor and the line. A line that is too long ends with "…"; its tooltip is the whole line of `acs show`. The line of a deferred return says "deferred the return of the task". The switch "sessions, checks and actions" adds the events of sessions, checks and actions. The browser keeps it.
- **Map** has three columns. "It waits for" has a card for each task in the `blocked_by` of this task. "This task" has this task. "Waits for it" has a card for each task that has this task in its `blocked_by`, by number. A card shows the emoji, the ID, the title, the status and the mark of the session that its row shows (that of the owner of its status; a task with none has no mark). The card of a task that is done or dropped is dimmed, and its status says which. A card on the left says `waits for 2 more` when its task has blockers of its own. A card on the right says `2 more wait for it` (`1 more waits for it` for one). These numbers count every such task, also a done or dropped one, as the columns do. An empty column says `waits for nothing` or `nothing waits for it`.

A click on a card opens the detail of its task on the Map tab, so you can walk along the chain. When you press a card with `Enter` or `Space`, the focus goes to the card of the task that you came from. Each such step is in the history of the browser: Back returns to the task before. The ✕ or `Escape` closes the detail after any number of steps, and Back then does not open it again. The cards follow the board without a reload.

A new event shows in the open tab without a reload. When you have scrolled the detail, what you read stays where it is. The tabs write nothing.

### What waits for you

Between the links and the tabs, the detail has one card for each thing that waits for you, in this order:

1. Each open question: the question, a box and **Answer**. An empty box sends nothing.
2. Each open item of a type that has a card: its text, a box and a button for each outcome that the card [offers](profile-reference.md#items): those that you can choose, without the ones whose `restrict` names `opener`, such as a withdrawal, unless you have no other. For an assumption, these are **Acknowledge** and **Object with this text**. An objection is `reject` with the text of the box as its note; an empty box sends nothing. A card of a type with `response: text` asks for an answer: each of its buttons sends the text of the box as the note. A card of a type with `response: choice` has one button for each option, such as **in scope**, **new task** and **not at all** for found work (the buttons of outcomes are in the order of their names), and each button sends the text of the box as an optional note.
3. A status that you own (a proposal, a review or a blocked task): a box for a note and the first three moves. A move that needs a note is not sent without one.
4. Each session that waits in its window: a button that shows the window. You can answer a permission only in that window.

In a box, the keys of the list do nothing. `Cmd+Enter` or `Ctrl+Enter` presses the main button of the card: Answer or the first move. On an item with an objection, such as an assumption, it presses the other button (**Acknowledge**) when the box is empty or holds only spaces, and **Object with this text** when the box has text. On any other item, it presses the first button that needs no note, else the first button. On a card with a choice, it presses nothing. The browser keeps the text of each box until the board accepts it. If the board refuses a send, the card stays with its text and shows the refusal until you leave the task.

### Jump to a window

A session with `can_focus` and a recorded reference, and that is not `closed` or `ended`, has a button that shows its window on this machine. The button is in these places:

- `window` in the actions of a row, and in the menu of the row. The key `f` does the same on the selected row.
- One button for each such session under the head of the detail, and `window` on the line of the session in the Task tab.
- **go to the window** on the card of a session that waits in its window.
- The entry of a role in [the header](#the-roles-in-the-header).

A click calls [`POST /api/sessions/focus`](#post-apisessionsfocus) and changes nothing on the board. When the server refuses, the page shows the text of the refusal for 6 seconds.

### The filters

The filters have one block for each of these properties of a task: Needs you, Stage, Status, Owner, Sessions, Waits for, then the [labels](#the-blocks-of-the-labels), then Type, Workflow and Priority. Each value of a block has a tick and a count. The count of a value is the number of tasks that have the value and that the filters of all the other blocks keep.

A block lists every value that can exist, also a value that no task has at this time; Priority is the exception (see below). A block also lists a value that your filter of the block names, even if nothing else has that value. A value with the count `0` is dimmed. Thus you can filter for something that does not occur yet.

- Status is every status of every workflow of the profile. Type is every task type of the profile, and Workflow every workflow.
- Owner is `you`, every agent type that owns a status, and `—`.
- Needs you is `question`, the name of a type of items (such as `assumption`), `proposal`, `review`, `blocked`, `permission`, `failed move` or `nothing`: what the task [needs from you](#what-waits-for-you). A task with two needs has two values. Under the title of this block, the page shows the line `saved_state_off` of `GET /api/project` while the saved state is switched off.
- Stage is `active`, `to do`, `frozen` or `done`.
- Sessions is `working now`, `background work`, `waits in its window`, `not known`, `starting`, `idle`, `process gone` or `no session`. `background work` is a session whose turn is over and left work that runs or a scheduled prompt (see [After a turn ends](#after-a-turn-ends)). `idle` is one that left nothing, or has no report.
- Waits for is `nothing` or `other tasks`. It is `other tasks` for a task that is not done and has a blocker that is not done.
- `—` in the block of a label is a task without that label. In Owner, it is a task that is done or has no owner.
- Priority is every priority of a task that is not done, in the order of the numbers, and `—` for a task with no priority. `—` is always listed. A priority that only done tasks have is listed only when your filter of the block names it.
- Every value starts ticked. Untick a value to hide its tasks. A task can have more than one value in a block, such as two sessions. It shows while one of these values is ticked.
- `only`, shown on a value under the pointer or with the keyboard focus, keeps that value alone.
- `all`, in the header of a block with a filter, ticks every value of the block. `show everything` shows at the top of the column when a block has a filter, and does this for every block.
- A click on the header of a block folds or opens it. Type and Workflow start folded. A folded block with a filter shows `filtered`.
- The button in the header, or the key `[` typed outside a field without Ctrl, Cmd or Alt, hides and shows the column.
- You set the width of the column. A handle on its right edge drags it: the cursor changes over the handle, and the handle shows a line under the cursor and during a drag. The width is at least 160 px. It has no fixed greatest width: a drag stops at the right edge of the window. The browser keeps the width, and a reload gives it back. A double click on the handle gives back the default of 224 px. A hidden column has no handle, and shows again at the width that it had. An open detail that takes the whole window covers the column and its handle.
- The key `\`, typed in the same way, puts the cursor in the search box under `Filters`, described below. It shows the column when it is hidden.
- With the focus in the filters, `↓` and `↑` walk them in the order on the page: the search box under `Filters`, the name of each block, the search box of the block when it has one, its values and, during a search under `Filters`, its `N more in <block>` line, described below. A folded block has only its name here. A block or a value that a search hides is not on the page, so the walk skips it. The column scrolls to the line with the focus. `Enter` or `Space` on a name folds or opens the block, except for a block that a search under `Filters` found by its values. On a value, it ticks or unticks the value. `Enter` or `Space` on an `N more` line shows all the values of the block and moves the focus to the name of the block. When the line with the focus leaves the page, such as a value under `also ticked` that you untick, the line that takes its place gets the focus. `Esc` on a name, a value or an `N more` line leaves the filters, so `↓` and `↑` no longer walk them. Outside the filters, the page does not use `↓` and `↑` to walk the list of tasks.

A search box under `Filters`, over all blocks, finds blocks and values. It does not change the ticked values or the list of tasks.

- A block whose name holds the text you type, in any case, looks the same as with an empty box, folded or open. The match is marked in its name.
- A block whose name does not hold the text, but which has a value whose name holds it, shows open, also when it was folded. It keeps only those values, with the match marked. After `only`, a ticked value that the text does not match stays under `also ticked`.
- The line `N more in <block>` under such a block shows all its values. While the search box under `Filters` has a text, such a block has no search box of its own, and a click on its header does not fold it.
- The other blocks do not show. With no block to show, the column says `no block and no option has “<text>”`.
- When you clear the box, each block is folded or open as before.
- `Esc` clears the text, and a second `Esc` leaves the box. The `×` also clears the text. While you type in the box, no key of the page acts.
- Nothing keeps the text, and a saved view does not hold it. A reload, another view and `Reset` empty the box. A fold of a block does not.
- The search box of a single block, described next, keeps its text while the search under `Filters` hides that box. The text is there when the box comes back.

An open block that lists more than 8 values has a search box under its header. The box finds values. It does not change the filters or the list of tasks.

- The text you type keeps the values whose name holds it, in any case, and marks the part that matches. With no such value, the block shows `no option has “<text>”`.
- After `only`, a ticked value that the text does not match stays under `also ticked`. In a block with no filter, or with a filter that is a list of values to hide, a ticked value hides like the others.
- `Esc` clears the text, and a second `Esc` leaves the box. The `×` also clears the text. While you type in a box, no key of the page acts.
- Nothing keeps the text, and a saved view does not hold it. A reload, another view, `Reset` and a fold of the block empty the box. When a block no longer lists more than 8 values, its box goes, and so does its text.

If you untick values and do not use `only`, the filter is a list of values to hide. A value that appears later then shows. After `only`, it is a list of values to keep, so a new value stays hidden. The browser keeps the filters, the folded blocks and the state of the column. If the browser refuses its storage, the page works and keeps your changes until you reload it.

The statuses are in the order of their lowest position in the workflows. Needs you, Stage, Sessions and Waits for have a fixed order, as listed above, and Priority is in the order of the numbers, with `—` last. In Status and in these five blocks, a value with the count `0` stays where the order puts it. The other blocks put the values with tasks first, and in each part the largest count first, equal counts by name, and `—` last.

The column takes the statuses and the workflows from `GET /api/workflows`. It reads them when the page opens, when the server or the project changes, and when a task has a status that they do not have. It takes the task types from `task_types` of [`GET /api/project`](#get-apiproject), which the page reads for the header.

#### The blocks of the labels

A label has a block when a task that is not done carries it. The block has the name of the label. A dropped task is done. The block of `initiative` has the name Initiative and is the first; the others follow by name. The label `emoji` has no block.

A saved view stores the filter of such a block under `label:NAME`, and that of Initiative under `initiative`.

The values of such a block are every value of the label on any task of the board, the done and the dropped included, and `—`. When no task that is not done carries the label, the block goes, unless a filter of the list names it, so that you can take the filter off.

### The groups and the order

`Group by` is `none`, `stage`, `status`, `owner`, `type`, `workflow` or `initiative`. `Order by` is one of these:

- `dependencies`: each task comes after every task that it waits for, see [below](#the-order-by-dependencies).
- `priority`: the lowest number first, and a task with no priority last.
- `last change`: the newest first. The time is the one when the task reached its status.
- `number`: the highest number of a task ID first.

Two rows that are equal in `priority` or `last change` are in the order of their numbers, the lowest first. The page starts with no group, in the order by priority.

With a group, the rows are under one header for each value, and the order applies inside each group. A header has the value and the number of its rows that the filters keep. When some of those rows need you, it also says so, in orange: `1 needs you` or `2 need you`. These are the rows that the `Needs you` block does not count as `nothing`, and a folded group shows the number too. A header is one line: in a narrow window, the value ends in an ellipsis, and the number of needs stays whole. A value with no such row has no header. The headers are in the order of the values in the [filter block](#the-filters) of the same property, so `—`, a task with no initiative or no owner, is last. In the blocks that put the largest count first, a filter or a change on the board can change the order of the headers.

A click on a header folds its group: the rows go and the header stays with its number. A second click opens it. `j` and `k` skip the rows of a folded group. When a fold or a filter hides the selected row, they start at its place. When no row shows, they keep the selection, and the row is selected again when its group opens. The groups do not change the filters or their counts.

After a choice in `Group by` or `Order by`, the keys of the rows act at once. When you close one of these controls with no choice, the control can keep the focus, because the browser does not tell the page that you closed it. The next `Escape`, `j`, `k`, `m`, `n`, `f` or `p` on the control gives the focus back to the list. A row key (`j`, `k`, `m`, `n`, `f` or `p`) also acts on the list with that same press. Thus these keys do not select a value in the control by its first letter.

The browser keeps the choice in `Group by`, the order, the choice between the tree and the marks, and the folded groups. A fold belongs to a value of one property, and stays when you change `Group by`.

### The order by dependencies

A task waits for the tasks in its `blocked_by` that are not over. A done or dropped task is no blocker, and waits for nothing.

With this order, a switch `tree` / `marks` shows beside `Order by`. The page starts with the tree. The tree and the marks both put each task after every task that it waits for. Among tasks that do not wait for each other, the marks follow the order of `priority`: the lowest number first, then the lowest task number. The tree uses that order too, but keeps the children of a task right after it, so a child can be above an unrelated task with a lower number. With a group, this applies inside each group: a task can be above a task of another group that it waits for. The tasks of a cycle are listed together, in the order of their numbers. A [saved view](#the-saved-views) holds the order, but not the choice between the tree and the marks.

The tree: a task is under the task that it waits for, one step in for each level, up to five steps. A task that waits for two or more tasks is under the last of them in the list, so that it is below all of them. A chip `waits for 293` (`waits for 293 +1` for more than one) names the others. A task that the filters hide, or that is in another group, is no parent: its child goes under the shown task of the same group that the missing task waits for, or to the top level when there is none. A task that waits for a task of a cycle is one level below the whole cycle, and its chip names that task unless it is the row just above.

The marks: the list is flat. On line 2, a row that waits for tasks has the chip `waits for 293` (`+1` and so on for more), and a row that tasks wait for has the chip `2 wait for it` (`1 waits for it` for one). That chip is a button: it selects the row and opens the detail of the task on its [Map tab](#the-detail-of-a-task). On a row with this chip, the actions of the row take line 1 only, so that they do not cover it. While the pointer is on a row, the rows that it waits for are marked `needed`, the rows that wait for it are marked `waiting`, and the other rows are faint.

A chip names or counts each open task of the relation, also one that the filters hide or that is in another group or a folded group. The highlight marks only rows that are shown: when no related row is shown, no row is marked or faint.

### The saved views

A view has a name and an emoji, and holds the filters, the `Group by` choice and the order of the list. The block "Views" is at the top of the left column. Each view shows the number of tasks that its saved filters keep now. The groups that are folded are not part of a view.

- A click on a view sets the filters, the group and the order that it holds. A click on the open view changes nothing: only `Reset` sets what it holds again. The top of the list shows the name of the open view.
- A browser starts with two views, and `All tasks` open. `Needs you` hides the tasks that need nothing, so a new kind of need shows in it. `All tasks` has no filter.
- `Needs you` is first and has a lock. You cannot remove it, rename it, save over it, move it or change its emoji, which is 🔔. Its number is orange when it is not zero.
- When the filters, the group or the order differ from the open view, the view has a dot, and a line under it offers `Save` (write them to this view), `Save as new` (type a name, add a view) and `Reset` (set what the view holds). `Needs you` has no `Save`.
- A double click on the name of a view renames it. The `⋯` button of a view has `Rename` and `Remove`. When you remove the open view, `Needs you` opens. In the box for a name, `Enter` or a click elsewhere keeps the name, and `Escape` drops it. The element that you click also gets the click: the views and the title of the open view change only after that click. An empty name changes nothing.
- Each view shows its emoji before its name. A view that you gave none has 📌. A click on the emoji opens a picker with every emoji of its data file, in headed groups. The field at the top narrows them as you type: each word must be in the name or in the keywords of an emoji. In each group, an emoji whose name is what you typed comes first, then those with the words in their name. The group with the best match comes first. A click on an emoji, or `Enter` for the first one found, sets it and closes the picker. `Escape` or a click outside closes it with no change. While the picker is open, the keys of the page do not act.
- Drag a view to put it in another place of the block. With the keyboard, give a view the focus with `Tab` and press `Alt`+`↑` or `Alt`+`↓` (`Option` on macOS).
- The keys `1` to `9` open the first nine views, in the order of the block, typed outside a field without Ctrl, Cmd or Alt.

The browser keeps the views with their emoji and their order, and which one is open, for the address of the dashboard. A second browser has its own views. If the browser refuses its storage, the page has the two first views and keeps your changes until you reload it.

The data of the picker is one file in the binary, `GET /next/emoji.json`. The page reads it when a picker first opens, not when it loads. [`vendor/README.md`](../internal/dashboard/next/vendor/README.md) says where the file comes from and its licence.

### The held list

While you read the list, no change on the board moves a row. The list is held while the pointer is on it, while a move box or a note box is open, or while the focus is in a card of the detail that has a box.

- A held list keeps its rows, its group headers, their order and the level of each row in the tree. A row still changes in place: its status, chips, marks and text, and the count of a header and its number of needs.
- A row whose task is no longer shown stays, dimmed. That is so when a filter hides the task, when the task is gone, or when it moves into a folded group.
- A new task and a new order wait.
- A pill in a strip above the first row says what is held, such as `2 new · 1 left · new order`. **Show now** applies it at once, and an open box stays open. With nothing held there is no pill; the strip stays, so the pill covers no row and moves none. The pointer on the strip holds the list too.
- The held changes also apply when the pointer leaves the list and no box holds it.
- A change that you make to what the list shows applies at once: a search, a filter, a fold, a view that you pick, `Group by`, the order or the way the relations show. What the list held applies with it.

The menu of a row is not a box: with the pointer on the menu, the list is not held. The detail is never held.

A cell whose content changes flashes once, in a held list and in a free one. The first drawing of the page flashes nothing, and neither does a new row or an age that only the clock changes.

### The search

The header has a search field. The key `/`, typed outside a field without Ctrl, Cmd or Alt, puts the cursor in it. As you type, the list keeps only the rows that match, inside what the filters keep. The count at the top of the list is the count of these rows.

The field takes only the room that the other entries of the header leave, so the name, the roles and the state of the board give way as with no field. With too little room for a phrase, the header shows the key `/` alone. While the field has the cursor or a text, it then takes the place of the name and the roles; it never covers the state of the board. While a restart waits, its words give way to the roles, down to a width of two short lines.

- A task matches when each word of the phrase is in its ID, its title or the value of a label. Capital and small letters are equal. The search does not read bodies or notes.
- A number, or a whole ID, names one task: `336` and `ACS-336` both find `ACS-336`. When the list shows that task, it is the first row, and its group is the first group. In the order by dependencies, it is then above the tasks that it waits for.
- When tasks that the filters leave out match too, a line says how many (`3 more outside this view.`) and has the button **Search every task**. The button shows every match. The filters are then aside, and the column says so. **Only this view**, a change of a filter, a view that you open, or an empty field puts them back.
- When nothing matches, the list says so in one line.
- While the field has text, every group is open and a header does not fold it. The folds come back with an empty field.
- `Enter` in the field opens the detail of the first row. `Escape` empties the field and gives the keys back to the list. In the field, the keys of the list do nothing.

The page does not keep the search after a reload.

## Bind and start

- The server listens on `127.0.0.1` only, on one port.
- The default port comes from a hash of the project name, into the range 7300-7999 (FNV-1a of the name, then mod 700, then plus 7300). The same name always gives the same port.
- If the port is in use, the command names `--port N` as the fix.
- The command refuses to start when `ACS_AGENT` is set. It also refuses when the shell belongs to a harness session. It cannot tell a human at an agent shell from an agent itself, so it refuses there too.
- `Ctrl-C` (SIGINT) stops the server.

## Restart on a new binary

The dashboard watches the binary it started from, resolved through symlinks, every 10 seconds, by its size and modification time. On a change, once the file has gone 2 seconds without changing again — an install still writing it — the dashboard logs one line and replaces itself in place: same arguments, same environment, same port. The page's own connection to `GET /api/stream` drops and reconnects on its own, the way it does after any other lost connection, and reloads the state. A failure to replace the process is logged and leaves the old one running; it is not retried until the file changes again. `--no-reexec` turns this off, for a binary under development that changes often.

The restart waits until no request to a [write endpoint](#write-endpoints) is in flight. A write that comes during the wait is served, and the restart waits for it too. During the wait, `restart_waits` of [`GET /api/project`](#get-apiproject) names the writes, and the stream sends `refresh` when the list changes. While the restart waits, a write that has run for the time limit of a check, plus the wait that its checks report, has its check or script stopped; a move that is stopped is refused with status 409, and its error says that the dashboard restarts. If a write still runs one minute after the stop, in a built-in action, the restart cuts it. Once the server starts to replace the process, a write endpoint answers with status 503. The server's other work needs no wait: its background loop and its reads change nothing, and a window that `open` or `focus` asked for stays open.

## The guard

A request with a method that is not GET or HEAD must carry the header `Content-Type: application/json`. If the request also carries an `Origin` header, that value must match the origin of the server (`http://127.0.0.1:PORT`). A GET or a HEAD request always passes, from one origin or another, with one header or none. A request the guard refuses gets status 403, in plain text, not the `{"error": "..."}` JSON shape a write endpoint's own refusal uses.

There is no token and no login. The loopback address is the one boundary: a program on a different machine cannot reach the server at all.

## Read endpoints

Every read endpoint returns JSON. `GET /api/project`, `/api/workflows`, `/api/tasks`, `/api/tasks/{id}` and `/api/needs-you` also set the header `X-Acs-Sequence`: the sequence of the last event of the log that the answer was built from. The server keeps one cached, folded copy of the log, and checks the size and the change time of the log file on every read; it re-folds only when one of those changed. It also checks the size and the change time of each file the project was loaded from: `acs.yaml`, the profile and every profile it extends. When one changed, the server loads the project again, so a new limit, role or transition shows with no restart, and re-folds. A load that fails (a syntax error, say) keeps the last good project, logs one warning for each distinct error, and is tried again on the next check. A background loop, for `GET /api/stream`, checks the same way on each file event of the log or of a session record, and once a second.

### `GET /api/project`

The facts of the project: `name`, `prefix`, `root`, `started`, `profile_chain`, `agents`, `task_types`, `limits`, and `sessions`, plus `card_types`, the types of items that have a card, and `emoji` (the project's own `emoji:` field of `acs.yaml`, missing when the project declares none). `relay` has `running` and `last_pass`. `running` is true while a [relay](command-reference.md#acs-relay) runs for the board. `last_pass` is the time when the last polling pass ended. While a pass runs, it is the time when that pass started. The field is missing when no pass is recorded. The stream sends `refresh` when either changes. `version` is the version of the binary that runs the dashboard. `adopted_version` is the version of the last `acs adopt`, else the version that made the project (`acs init`). It is `""` only for a project whose log has neither. `saved_state_off` is the line of "Needs you" that says that the [saved state](durability.md#the-saved-state) is switched off; it is missing while it is not, and the page at `/next/` shows it under the title of the block Needs you. `restart_waits` lists the writes that a restart on a new binary waits for, for example `the move of ACS-1`; it is missing while no restart waits. `started` is when the server process began: it moves to a later time when the dashboard restarts itself on an installed binary (see [Restart on a new binary](#restart-on-a-new-binary)). `profile_chain` is the profile's own extends chain, root first: it always starts with `builtin`, the engine's own built-in root profile that every profile extends, whether or not it names its own `extends:`. Each entry of `agents` has `name`, `scope` (`task` or `project`), `limit` (missing when the type has none), and `count`: how many tasks count against it at this time. Each entry of `task_types` has `type` and `workflow`: the profile's own `task_types` map, one entry per type. The [filters](#the-filters) take the task types from it. `limits` has one entry for each named limit of the profile, in the order of their names: `name`, `max`, `count` and `tasks`, the IDs that hold a slot. A task that waits in an interrupt holds none. A profile with no named limit gives no `limits` field. The limit of an agent type is in `agents`.

`sessions` lists the project's own project-scope sessions: one entry for each project-scope agent type the log has a recorded session for, in the profile's own order with the coordinator first. Each entry has `agent`, `name`, `backend`, `ref`, `state`, `process_gone` (true when the process of that live session no longer runs; [the header](#the-roles-in-the-header) then has the mark `process gone` for the role), and `can_focus` — the same meaning as a task's own session (`GET /api/tasks/{id}` below). Each entry also has what a task's session has in `GET /api/tasks` about what it does, with the same names: `started`, `state_since`, `turn_origin` and `background` (see below), `waits` (the kind of the wait of a session that waits in its window, missing for a report with no kind), `last_activity` and `last_tool` (the time and the name of the last tool use), `in_tool` and `in_tool_since` (the tool that runs now and its start), `subagent` (the tool calls of its subagents: `in_tool`, `in_tool_since` and `last_activity`; missing means not known, see [`acs show`](command-reference.md#acs-show)), and `process_gone_since`. A session with no heartbeat has no `last_activity`, `last_tool`, `in_tool` or `in_tool_since`. An entry has no session ID, no hook message and no prompt state. An agent type with no recorded session at all is left out of the list, not given an empty entry.

### `GET /api/workflows`

One entry for each workflow of the merged profile: `name`, `initial` (the name of the initial status), `statuses`, `transitions`, `layers`, `shelf`, and `counts`.

`counts` is `{active, needs_you}`, the live numbers of the workflow: `active` is how many of the workflow's own tasks have a current status whose category is `active`; `needs_you` is how many of the "Needs you" entries (`waiting`, `silent`, `needs`, `failed_moves`, `questions` and `items` — see `GET /api/needs-you` below) name a task of this workflow. `unwatched` names an agent type, not a task, so it never counts toward any workflow.

Each status has `name`, `category`, `owner`, `owner_kind` (`human`, `agent`, `project-role`, or `none`), `interrupt` (given only for an interrupt status), `initial` (correct for the initial status of the workflow), `final`, and `needs`.

Each transition has `name`, `from`, `to`, `restrict`, `trigger` (the name of an `on:` trigger, when it has one), `order` (the declared value, or 100 for a triggered transition with none), `validators` (one short entry for each validator, for example `"blockers: done"`, `"approval: human"`, `"check: make check"`), `actions`, and `note_mandatory`: true for a transition that the page does not send until the human types a note — a send-back (a move backward in the profile's own declared status order), a move that freezes the task (its target status is frozen), or a drop (its target is a status more than one other status also flows into, the workflow's own shared "abandoned" sink, as against the one status that finishes the main path). Every other transition's note is optional. The page reads this field from the `moves` of [`GET /api/tasks`](#get-apitasks). A task's own transitions (`GET /api/tasks/{id}`) carry no such field.

`layers` and `shelf` are a layered graph of the workflow, computed from the transitions between statuses (never stored): `layers` is a list of layers, left to right, each one a list of status names, top to bottom in the profile's own declared order — every todo, active or done status is in exactly one layer, placed one past the longest chain of forward transitions from the initial status; a transition whose target's layer is not strictly greater than its source's layer is a back edge (a send-back), and does not decide layers. `shelf` lists the frozen, non-interrupt statuses instead, in the profile's own declared order; an interrupt status is in neither. To place a task in an interrupt status on this graph, use the status that it returns to (see `column` below).

### `GET /api/tasks`

One entry for each task, in the shape `acs list -o json` gives without `--full`, except that it has no `transitions`: the server has no actor to list them for, and the page uses `moves` instead — `labels` (a task's `name: value` map from `acs create`/`acs edit --label`) among them, which the [filters](#the-filters) read, and `emoji` beside it: the value of the task's own `emoji` label, when it is exactly one emoji, else a stable pick from a fixed list of about 80 by a hash of the task's own ID, so the same task always shows the same emoji and every project agrees on it. It has more fields than the plain list view: `moves` (see below), `shortcuts_listed` (see below), `openable_links` and `openable_workdir` (see [`GET /api/tasks/{id}`](#get-apitasksid) and [`POST /api/tasks/{id}/open`](#post-apitasksidopen)), `return_to` (the status a task returns to once its interrupt ends), `open_items` (a list of `{"type", "count"}` for the open items that have a card), `failed_move` (the last triggered move from the current status of the task whose action failed, with `on`, `to`, `action` and `output`; missing when the task has none), `open_question` (the question, given only for a task in a decision interrupt whose return is not deferred: when the return is deferred, the question has its answer,
and `return_deferred` says when the task returns), `question_sequence` (the sequence number of the `task.asked` event the task waits on, given for a task in an interrupt), and `column` (for a client that draws the graph of `layers` and `shelf`, the status under which it puts the task: `status` itself, unless `return_to` names one, for a task that waits in an interrupt).

An entry also carries `stacked_on` (the base task) and `stacked_by` (the tasks stacked on it), `after` (the tasks that it finishes after) and `awaited_by` (the tasks that list it in their `after`). `stale` is there for a stale task, see [Stale tasks](running-a-project.md#stale-tasks).

`moves` lists the moves out of the task's status whose `restrict` names the human, in the profile's order: `name`, `to`, `note_mandatory` (see [`GET /api/workflows`](#get-apiworkflows)) and `shortcut`, the place of the move among the shortcuts of a row, from 1. A move that a row does not offer has no `shortcut`. The status's [`shortcuts`](profile-reference.md#shortcuts) give the places; a status with no `shortcuts` key gives them to its first two moves. A move that a trigger fires is not in it. The validators do not run for this field, so `POST /api/tasks/{id}/move` can refuse a move that the field lists. `shortcuts_listed` is true when the status has the key, an empty list included, and missing otherwise.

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

Fields past `acs show -o json`'s own shape, for the tabs of the detail: `body_html`, the task's body rendered as safe HTML (CommonMark with the tables, task lists, autolinks and two-tilde strikethrough of GitHub, where a single newline is a line break; raw HTML in the body never passes through, only ever reaches the page as escaped text; an `http`, `https` or `mailto` link opens in a new tab, and a link with another target shows as markdown text; an image is a link to its file; a link reference definition is not read, so it stays as written), and `body_human_html`, the "For the human" part of the body, rendered the same way, so a page can show that part first, apart from the rest. `body_html` then holds the rest. The first line of the body that is not blank must start the part. If that line is a heading with the text "For the human", the part is its section, down to the next heading with the same or fewer `#` characters. If that line reads "For the human", the part is its paragraph, and a blank line after the line adds the next paragraph. With no such line, `body_human_html` is missing. `last_note_html` renders `last_note` the same way; `question_sequence` is the sequence number of the `task.asked` event the task waits on, and is missing when the task waits in no interrupt; each entry of `history` also carries its own `summary_html` beside `summary`, and `block_html` when the entry's free text (a note, question, answer, item or stop tail) has more than one line or any markup: then `summary_html` ends before that text, and `block_html` renders it as a block, and a `check.ran` entry also carries `output`, the check's own command output, which `summary` never carries in full. Each entry of `history` also has `line_html`: its summary without the sequence number, the time, the actor and the name of the task, rendered as `summary_html` is. For an entry with `block_html`, `summary_html` ends before the free text, but `line_html` has that text too, flattened onto the line. The line of a deferred return says "the task," in place of the name of the task. `notes` has the notes, questions, answers and items of the task and the notes of its moves, oldest first; it is missing when there is none. Each has `sequence`, `time`, `actor`, `kind` (`note`, `question`, `answer`, `move`, or the type of an item, such as `assumption`) and `html`, its whole text rendered as `body_html` is. An entry of the kind `move` has `move`, with the statuses `from` and `to`; a move with no note, or with a blank note, has no entry. A question has `state`: `open`, `answered` or `not answered` (the task left the wait with no answer). A wait for a task is not a question. An answer has `question`, with the `sequence` of its question and `line_html`, the first line of that question. An answer names a question only when it ends, or defers the end of, the wait of that question; an answer to a wait for a task has no `question`. An answer that a limit deferred is there once, with the actor who gave it; a later answer of the same deferral takes its place. The entry of an item has `state` (`open`, or the word of the outcome that closed it), `reason_html` for the note of the close, and `closed_by` for the actor who closed it, missing when only the human can choose that outcome. `openable_links` is a sorted list of the kinds in `links` that [`POST /api/tasks/{id}/open`](#post-apitasksidopen) accepts as file links; it is missing when there is none. It does not say that the file exists.

`closed_items`, missing when there are none, has one `{"sequence", "type", "actor", "text_html", "state", "closed_by", "reason_html"}` for each item of the task that was closed with a note.

The `_html` fields of this API are of two groups.

- Markdown fields hold a text that a person or an agent wrote: `body_html`, `body_human_html`, `last_note_html`, `block_html`, the `html` and `reason_html` of a note, the `reason_html` and `text_html` of a closed item, and the `message_html`, `needs_html`, `excerpt_html`, `question_html` and `text_html` of `GET /api/needs-you`. The `line_html` of a note's `question` is markdown too, with inline spans only. A markdown field is rendered as `body_html` is: an `http`, `https` or `mailto` link, a bare `http` or `https` URL, a `www.` address and a mail address become links; a link with another target shows as markdown text.
- Summary fields hold a line that `acs` wrote about an event: `summary_html` and the `line_html` of a history entry. They are not markdown. A bare `http` or `https` URL and a markdown-style link (square brackets around the text, parentheses around the URL right after) to such a URL become links; a URL of any other scheme stays plain text.

In both groups a link to a URL opens in a new tab. A task ID of this project (its prefix, a dash, then digits) becomes a link that opens the detail of that task on the page, with no reload, when that ID names a task on the board, its own `emoji` before it; one that does not stays plain text. In a markdown field, a task ID in code or in a link stays as it is, and the markup of emphasis or strikethrough at the edge of an ID does not join it to a word. A task ID is a link only when it stands as a word of its own, not as a part of a longer name or a path: it has no letter, digit, `-`, `/`, `_`, `.` or `~` right before it, and no letter, digit, `-`, `/`, `_` or file extension right after it. A `/` between two task IDs joins neither, so `ACS-1/ACS-2` links both; a path or a name at one end of such a chain keeps all of it as text. The page sets its own HTML only from an `_html` field, never from plain text.

Each entry of `sessions` also carries `background`, here, in `GET /api/tasks` and in `GET /api/project`: what the last stop of the session said about its background work. It has `known` (false when no stop said anything), `work` (missing when empty; `known` true with no `work` means none) and `before_turn` (true when a turn started after that stop, so the record can be old; missing otherwise). Each entry of `work` has `kind` (`command`, `monitor`, `subagent`, `scheduled` or `other`), `id`, `text` and, for `scheduled`, `schedule`. See [Background work](agents.md#background-work-at-the-end-of-a-turn). A session that ended, is closed or lost its process has `known` false, because its work ended with the process.

Each entry of `sessions` also carries `turn_origin`, in the same three places: `human`, `background` or `unknown`, what gave the session the prompt of its current or last turn (see [The origin of a turn](agents.md#the-origin-of-a-turn)).

Each entry of `sessions` also carries `can_focus`: true when its own `backend` can bring its window to the front (see [`POST /api/sessions/focus`](#post-apisessionsfocus)), the fact that shows, or hides, the [button that shows the window](#jump-to-a-window).

A session's own hook events (`session.started` and its siblings) and its own `acs spawn` record (which names `name`, `backend` and `ref`) come from two different sources that share no session identifier, so the engine pairs them by time: a hook session takes the latest spawn record of its own agent type from before it, not one already taken by a hook session that started later. A hook session with no spawn from before it (a session started outside `acs spawn`, or one resumed by hand with no fresh spawn of its own) shows with no `name`, `backend` or `ref`, and `can_focus` false. A spawn record with no hook session after it shows on its own, state `spawned`. This is why the coordinator's own session, `sessions` on `GET /api/project` above, always carries the backend and the reference of whichever `acs start` or `acs spawn` most recently preceded its current hook session, even across a restart that left older hook sessions with no spawn of their own in between.

### `GET /api/tasks/{id}/running`

The check or the script that a request to the [move endpoint](#write-endpoints) of the task runs now: `{"kind": "check", "name": "make test"}`. The name of a check is its command, as the profile has it. The name of a script is the name of its action. The kind of a script is `script`. The answer is `{}` when no request from the page runs a check or a script for the task, also for a task that does not exist. A built-in action is not reported, and neither is a move that the CLI makes. It changes nothing on the board.

### `GET /api/events`

Query parameters: `after` and `before` (each a sequence number; the result keeps an event strictly between the two — `after` defaults to 0, `before` defaults to unbounded), `task`, `actor` and `type` (each one or more comma-separated exact values, an OR — the same convention `GET /api/tasks`'s own filters use), `q` (a case-insensitive match of part of the summary), and `limit` (a count, default: no limit). With no `before`, `limit` keeps the first matching events, oldest first — the same order `GET /api/stream` sends; with `before`, it keeps the last matching events instead, so a client can page backward through history from a point it already has, for example to load older events.

Each entry has `sequence`, `time`, `task`, `actor`, `type`, and `summary`: the same line `acs log` prints. `summary_html` renders `summary` as safe HTML, with a link for a URL or a task ID in it (see `GET /api/tasks/{id}` above). `block_html` is set under the same rule as a history entry's. Two more fields, both often empty: `output` is a `check.ran` event's own command output, or a failed `action.ran` event's own error text, since `summary` never carries either in full; `notify` is true for an event that wants the attention of the human, with `notify_title` and `notify_text` the words for it. The page raises no notification: these fields are for a client of the API.

The server sets `notify` for these events, and for no other, so never for an `item.opened` event:

- a task that enters a status a human owns: the title is the task, the text is that status's own needs line;
- a task that opens a new decision interrupt (a new open question): the title is the task, the text is the question;
- `session.waiting`: the title is the task, the text is the session's own wait message, or what it waits for and for which tool, for example "developer waits for a permission to use Bash";
- `session.unwatched`, for an agent type the profile marks `watch: true`: the title is the agent type, the text says it has no wait armed.

### `GET /api/needs-you`

The structured shape of the "Needs you" section of the board, in the order of the board: `waiting` (an active task whose most recent session reported that it waits for a human in its own window — a permission prompt, for example — and has reported nothing and used no tool since, with `waits`, what it waits for, when the report gave a kind (`message` then holds the same words), and `process_gone`, true when the process that the waiting session recorded no longer runs (the page then has no permission chip and no permission card for that session; absent for a live process and for a session with no recorded process); this is not in the board's own markdown, since a table row alone had nowhere to put it), `unwatched` (an agent type that must watch, with no wait armed, and the time since), `silent` (a stale task, see [Stale tasks](running-a-project.md#stale-tasks): `id`, `title`, `emoji`, `agent`, the owner of the status, `since`, the time of the task's last event, and `state`, the state of that agent's session: `idle`, `ended`, `gone` or `none`), `needs` (one entry for each task whose status a human owns, with `needs`, `excerpt`, and `moves`, the transitions a human can do at this time), `failed_moves` (a task whose last triggered move failed in an action, with `status`, `on`, `to`, `transition`, `action`, `output`, and `since`, the time of the failure; it goes when the move is made or the task leaves the status), `questions` (a task in a decision interrupt whose return is not deferred, with `sequence`, the number of the event that asked), `items` (an open item that has a card, from any task, with `sequence`, `type`, `actor`, `verb`, the word for what the actor did, `text`, `response` (`none`, `text` or `choice`) and `outcomes`, a list of `{"name", "label", "note_required", "busy"}`, where `name` is the `outcome` that the close sends (an outcome, or an option that the opener gave), `label` is the text of the button of a choice and is missing for the other responses, and `busy` is what the button says while the close runs, missing for `Closing…`) and `saved_state_off` (the line about a saved state that is switched off; missing while it is on). The page at `/next/` reads `questions` and `items` for the [cards of the detail](#what-waits-for-you). Every entry naming a task (every kind but `unwatched`) carries that task's own `emoji` beside its `id`, the same value `GET /api/tasks` gives it.

Each entry's own free text carries an `_html` twin beside it, rendered the same way `GET /api/tasks/{id}` renders `body_html` (see above), as markdown: `waiting`'s `message` has `message_html`; `needs`'s `needs` and `excerpt` have `needs_html` and `excerpt_html`; `questions`'s `question` has `question_html`; `items`'s `text` has `text_html`.

### `GET /api/stream`

A stream of server-sent events. One `data: ...` line for each new log event, in the same shape as one entry of `GET /api/events` (including `output`, `notify`, `notify_title` and `notify_text`). After the server loads the project again, one frame `event: project` with the data `{}`; the page then reads the list, the project and the workflows again. One frame `event: refresh`, also with the data `{}`, tells the page the same when something changed that is not an event: a session's heartbeat file (`prompts/sessions`), a task that turned stale as time passed, the server found that the process of a live session is gone, or the switch-off file of the [saved state](durability.md#the-saved-state) appeared or went. The server also asks once a second if the process of each live session still runs. Thus a session that died without a `session.ended` event shows in about two seconds. At each look, the server examines the size and the change time of each session record file. Every 5 seconds the stream also sends the sign of life, one frame `event: alive` with the data `{}`. It says that the server answers and carries nothing of the board. It also keeps an idle connection open. An `EventSource` gives it only to a listener for `alive`. A client that reads the lines itself must skip each frame that has an `event:` line, or it takes the `data: {}` of the sign of life for an event of the log. The server watches the directory of the log and the session record directory with the system's file events. So the stream gives a new event, or the `refresh` frame of a heartbeat, soon after the write, from any process. The delay is 20 milliseconds plus the time that the server uses to read the log. The server also looks once a second, so a change with no file event comes in about one second. If the watch cannot start, the server writes one line to its log and only looks once a second.

### `POST /api/sessions/focus`

Body: `{"task", "agent"}`. It runs the backend's own focus operation for that task's own live session of that agent — cmux checks the session's recorded reference against its own place, the title of the task's workspace and the name of the session's tab, first, falls back to a lookup of that place when cmux has since renumbered or reused that reference, selects whichever tab the check settles on, raises its own window, then, on macOS, activates the cmux application itself through Launch Services (`open -b`), since macOS refuses a window's own raise once a real click gave another application the focus — and answers `{"ok": true}` on success. It changes nothing on the board: no event, no lock.

With `task` empty (or left out), `agent` names a project-scope agent type instead (ACS-124): it runs the project's own live session of that agent the same way, with no task to check first. This is the entry of a role in [the header](#the-roles-in-the-header) (see `sessions` on `GET /api/project` above), not a task's.

An unknown task gives status 404, the same as `GET /api/tasks/{id}`; this never applies with `task` empty. A refusal past that gives status 409 with `{"error": "..."}`, the same as a write endpoint: no live session for that agent, a backend with no way to bring a window to the front at all — a plain terminal window, or `ACS_BACKEND=none`, always refuses this way — or, for cmux, a place that the lookup could not settle on a single tab for (nowhere in the list, or on more than one tab at once); the error text names the workspace title and the tab, and, for two tabs, both references. `can_focus` on the session (`GET /api/tasks/{id}`, or `sessions` on `GET /api/project`) is false for a backend with no way to focus at all, so the page never shows the button in the first place; a place that the fallback cannot settle gives status 409, as any other refusal does.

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

## Write endpoints

Every write endpoint acts as the actor `human`, through the same functions the CLI uses. On success, it returns status 200 with the full detail view of the task, the same shape as `GET /api/tasks/{id}`.

A refusal from the engine gives status 409, with `{"error": "..."}`, the same text the CLI would print. Three examples of a refusal: a validator that does not pass, a status that does not exist, or a task that does not exist. A body that is not correct JSON gives status 400.

| Method and path | Body | Engine call |
|---|---|---|
| `POST /api/tasks/{id}/move` | `{"to", "transition", "note", "force"}` | `acs move` |
| `POST /api/tasks/{id}/answer` | `{"text", "question"}` (`question` is optional: the `question_sequence` of the question that `text` answers) | `acs answer --question` |
| `POST /api/tasks/{id}/items/{item}/close` | `{"outcome", "note"}` (the note is required for an outcome that needs one) | `acs item close` |
| `POST /api/tasks/{id}/note` | `{"text"}` | `acs note` |
| `POST /api/tasks/{id}/priority` | `{"priority"}` (a number, or `null` to clear it) | `acs edit --priority` |

An answer that names a `question` is refused when that question is not the open question of the task, and nothing is written. The status is 409, and the body is `{"error": "...", "question_closed": true}`. The error is `that question was already answered; the task now asks another`, or `that question was already answered` when the task waits on no question. A question whose answer is recorded and whose return is deferred is still open for this endpoint, so an answer that names it is accepted. The page and the read endpoints do not list that question, because it has an answer. An answer with no `question` answers the open question, whichever it is.

`transition` is optional: the name of the one transition that the move can use. The server refuses it when that transition does not lead from the task's status to `to`, or when a trigger fires it. Without it, the server takes a transition that leads to `to`.

The page sends no `force` and no priority. There is no endpoint for `acs ask`.

A move that runs a check validator, or an action, does not answer until the check or the action stops. The request waits as long as the move itself takes.
