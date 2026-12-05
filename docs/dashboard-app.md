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
- an open assumption
- a status that you own, for example a proposal, a review or a blocked task
- a session that waits in its window

A task with two or more needs counts as one task. To see these tasks,
untick `nothing` in the **Needs you** block and use no other filter. The
filters do not change the badge.

- The badge changes when the board changes. You do not reload the page.
- With no task that needs you, the page removes the badge.
- While the server gives no answer, the badge keeps its last number.
- The title of the window starts with the same number, for example
  `(3) myproject dashboard`. A browser without badges shows the number there.
  With no task that needs you, the title is `myproject dashboard`.

Only an open page changes the badge.

## Start the dashboard at login (macOS)

These steps are for macOS only. `launchd` starts the server when you log
in, and starts it again if it stops.

### Before you start: the limit with cmux

With its default socket access (`cmuxOnly`), cmux accepts only the
processes that cmux started. A dashboard that `launchd` starts cannot
connect to cmux. The `window` button then does not work, and a move from
the page cannot start or wake a session.

If you use cmux and need the `window` button or moves that start a
session, do not use the `launchd`
file below. Run [`acs up`](command-reference.md#acs-up) in cmux, which
starts the dashboard in a tab.

If you loaded the `launchd` file before, [remove it](#load-examine-and-remove)
before you run `acs up`. While the dashboard from `launchd` answers,
`acs up` does not start its own dashboard, and the limit stays.

### The file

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
more `<string>` lines after `dashboard`.

### Load, examine and remove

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
