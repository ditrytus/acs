# The dashboard as an installed app

You can install [the dashboard](dashboard-api.md#the-page) as a web app
from Chrome. The app has its own window and its own Dock icon. The icon
shows a badge with the number of tasks that need you.

The app shows the page of a server. You can open its window at any time.
It shows the page only while `acs dashboard` runs.

## Install the app from Chrome

1. Start `acs dashboard` in the project, or use the one that runs. To see
   the address, run `acs dashboard --url`.
2. In Chrome, open that address, for example `http://127.0.0.1:7413`. It
   leads to the page at `/next/`.
3. In the Chrome menu, select **Cast, save, and share**, then
   **Install page as app**.
4. In the box that opens, select **Install**.

The app has the name of the project. Each project has its own port, so
each project can have its own app. The app keeps its address. If you
change the port, install the app again.

## The icon

The icon of the tab and of the app is the emoji of the project, the key
`emoji` of `acs.yaml`. A project with no emoji has the plain icon of the
dashboard.

The tab shows a new emoji after a reload of the page. You do not restart
`acs dashboard`. The header shows it with no reload.

An app that you installed before keeps its old icon. To get the new icon, remove the app and install it again. Chrome can also show **App
update available** in the window of the app. It is not known if this
changes the icon.

The icon of an installed app was tried with Chrome only. An app from
Safari's **Add to Dock** can show the plain icon.

## What the badge counts

The badge shows the number of tasks that have a need of one of these
kinds:

- an open question
- an open item that has a card, such as an assumption
- a status that you own, for example a proposal, a review or a blocked task
- a session that waits in its window
- a triggered move whose action failed

A task with two or more needs counts as one task. To see these tasks,
untick `nothing` in the **Needs you** block and use no other filter. The
filters do not change the badge.

While the [saved state](durability.md#the-saved-state) is switched off, the
**Needs you** block also shows a line that says so and what to do. The line
is not a task, so it is not in the badge.

- The badge changes when the board changes. You do not reload the page.
- With no task that needs you, the page removes the badge.
- While the server gives no answer, the badge keeps its last number.
- The title of the window starts with the same number, for example
  `(3) myproject dashboard`. A browser without badges shows the number there.
  With no task that needs you, the title is `myproject dashboard`.

Only an open page changes the badge.

## Start the dashboard at login (macOS)

These steps are for macOS only. There are two ways.

| Way | What the page can do |
| --- | --- |
| [cmux starts the dashboard](#cmux-starts-the-dashboard) | all of its actions |
| [`launchd` starts the dashboard](#launchd-starts-the-dashboard) | all of its actions, but not those that use cmux |

If you use cmux, use the first way. Use only one of the two.

### cmux starts the dashboard

macOS opens cmux when you log in. An
[automation rule](https://github.com/manaflow-ai/cmux/blob/main/docs/automations.md)
of cmux then runs [`acs up`](command-reference.md#acs-up) in a new tab.
cmux starts that process, thus the dashboard can connect to cmux. The
socket access of cmux stays at its default. These steps are for cmux
0.64.25.

Nobody tried these steps at a start of cmux or at a login. After your first
login, make sure that the dashboard answers. If it does not, run `acs up` in
a cmux tab.

1. If you loaded the `launchd` file before,
   [remove it](#load-examine-and-remove).
2. Save this text as `~/.cmuxterm/automations.json`. If the file exists,
   add only the rule to its `rules` list.

   ```json
   {
     "version": 1,
     "rules": [
       {
         "id": "acs-up-NAME",
         "when": { "event": "*" },
         "rate_limit": { "interval_seconds": 31536000, "maximum": 1 },
         "then": [
           {
             "action": "run",
             "command": "sleep 30; /Applications/cmux.app/Contents/Resources/bin/cmux new-workspace --name 'acs up NAME' --focus false --command 'acs -C \"PROJECT_ROOT\" up && exit'"
           }
         ]
       }
     ]
   }
   ```

3. Replace `NAME` with the name of the project, and `PROJECT_ROOT` with
   the full path of the folder that has `acs.yaml`. Do not use a path or
   a name that has a quotation mark, `$`, `` ` ``, `\` or `!`.
4. Run `cmux automation reload`. The rule operates at the next event of
   cmux. After approximately 30 seconds, a tab with the name `acs up NAME`
   runs `acs up`.
5. In **System Settings**, **General**, **Login Items & Extensions**, add cmux to
   **Open at Login**.

The parts of the rule:

- `"event": "*"` is each event of cmux. cmux has no event for its own
  start, and it possibly reads the rules only after its first events. Thus
  each event of cmux can start the rule.
- The rate limit lets the rule operate one time each time cmux reads its
  rules: at its start, and after a reload of its rules or configuration.
- `sleep 30` gives cmux time to resume its own sessions before `acs up`
  looks for them.
- `acs up` runs in a tab, thus it has the `PATH` of your shell. The tab
  closes when `acs up` is successful. If it is not, the tab stays open and
  shows the failure.

For more than one project, add one rule for each project. Each rule must
have its own `id`.

What this way costs:

- A cmux window opens when you log in. The dashboard runs only while cmux
  runs.
- `acs up` starts more than the dashboard. It also starts the coordinator
  and the sessions that are necessary, the relay, and the trace exporter. These
  sessions use tokens while you do not look at them. `acs up` has no flag
  that starts only the dashboard.
- The rule operates at each start of cmux, not only at login. It also
  operates again after cmux reads its rules or its configuration again.
  `acs up` does not change a session that runs.
- The dashboard is available approximately one minute after the start.
- If the tab does not open, the rule does not try again. Run
  `cmux automation reload` or `acs up`.
- If the dashboard stops, nothing starts it again until the rule operates
  or you run `acs up`.
- `cmux automation logs` fills with `skipped_rate_limit` lines.

To remove the start, delete the rule from the file, run
`cmux automation reload`, and remove cmux from **Open at Login**.

### `launchd` starts the dashboard

`launchd` starts the server when you log in, and starts it again if it
stops. Use this way if you do not use cmux.

#### Before you start: the limit with cmux

With its default socket access (`cmuxOnly`), cmux accepts only the
processes that cmux started. A dashboard that `launchd` starts cannot
connect to cmux. The `window` button then does not work, and a move from
the page cannot start or wake a session.

If you need the `window` button or moves that start a session, run `acs up`
in cmux, or use the first way. Remove the `launchd` file first: while its
dashboard answers on the default port of the project, `acs up` does not
start its own. `acs up` asks only that port. A `launchd` dashboard that
runs on another port, with `--port`, does not show to `acs up`, and `acs up` starts a
second dashboard on the default port.

#### The file

Save this text as `~/Library/LaunchAgents/acs.dashboard.NAME.plist`.

```xml
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>Label</key>
  <string>acs.dashboard.NAME</string>
  <key>ProgramArguments</key>
  <array>
    <string>ACS_PATH</string>
    <string>-C</string>
    <string>PROJECT_ROOT</string>
    <string>dashboard</string>
  </array>
  <key>EnvironmentVariables</key>
  <dict>
    <key>PATH</key>
    <string>SHELL_PATH</string>
  </dict>
  <key>RunAtLoad</key>
  <true/>
  <key>KeepAlive</key>
  <true/>
  <key>StandardOutPath</key>
  <string>HOME_DIR/Library/Logs/acs-dashboard-NAME.log</string>
  <key>StandardErrorPath</key>
  <string>HOME_DIR/Library/Logs/acs-dashboard-NAME.log</string>
</dict>
</plist>
```

Replace each placeholder. `launchd` does not expand `~` or variables.

| Placeholder | Value |
| --- | --- |
| `NAME` | the name of the project, with no spaces |
| `ACS_PATH` | the full path of `acs`, from `command -v acs` |
| `PROJECT_ROOT` | the full path of the folder that has `acs.yaml` |
| `SHELL_PATH` | the output of `echo "$PATH"` in your shell |
| `HOME_DIR` | your home folder, from `echo "$HOME"` |

`SHELL_PATH` is necessary because `launchd` gives a short `PATH`. A move
from the page runs the checks and the actions of your profile, which use
commands, for example `git`. If a value contains `&` or `<`, write `&amp;` or
`&lt;`.

To use a port other than the default, add `--port` and the number as two
more `<string>` lines after `dashboard`. Then `acs up` does not know that
this dashboard runs (see [the limit with
cmux](#before-you-start-the-limit-with-cmux)): remove the `launchd` file
before you run `acs up`.

#### Load, examine and remove

```sh
plutil -lint ~/Library/LaunchAgents/acs.dashboard.NAME.plist
launchctl bootstrap gui/$(id -u) ~/Library/LaunchAgents/acs.dashboard.NAME.plist
launchctl print gui/$(id -u)/acs.dashboard.NAME
```

The log file shows the address of the server, or why it did not start.
If a different dashboard holds the port, stop it. `launchd` tries again until
the port is free.

To stop the server and remove the start at login:

```sh
launchctl bootout gui/$(id -u)/acs.dashboard.NAME
rm ~/Library/LaunchAgents/acs.dashboard.NAME.plist
```
