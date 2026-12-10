@slow
Feature: cmux workspaces and tabs
  In cmux a task is one workspace, each of its sessions a tab named by
  its role, and the project's own sessions share one project workspace.

  Background:
    Given a fixture project with the e2e profile, backend cmux and a fake cmux
    And the project's emoji is 🧭

  Scenario: show says that a session's process is gone
    Given a task "Dead" in in-development with a developer session whose process is gone
    Then acs show says that the developer session's process is gone

  Scenario: the first session on a task creates its workspace and its tab
    Given a task "Dashboard: the dependency view" with the label emoji=🕸️
    When the coordinator starts the task
    Then cmux has a workspace titled "🕸️ <id>" with the description "Dashboard: the dependency view" in the project's group
    And that workspace has one tab named "developer"
    And the tab's command changes to the task's working directory before it runs the launcher

  Scenario: a second session on the same task is a second tab, not a workspace
    Given a task "Two roles" in in-development with a developer session
    When the task is handed over and a reviewer session starts
    Then cmux has one workspace for the task
    And it has the tabs "developer" and "reviewer" in that order

  Scenario: a dead session is reopened as a tab of the task's workspace
    Given a task "Dead" in in-development with a developer session whose process is gone
    When the coordinator runs acs spawn on the task
    Then the "developer" tab was closed and a new "developer" tab opened
    And acs spawn says "resumed"
    And cmux still has one workspace for the task

  Scenario: a workspace that closed after the listing is replaced, not reported
    Given a task "Vanishing" in in-development with a developer session that is alive
    And the fake cmux will answer "Workspace not found" to the next new-surface on the task's workspace
    When the task is handed over and a reviewer session starts
    Then the reviewer's session runs in a new workspace of the task with one tab

  Scenario: a session closed by the same move is not the one woken
    Given a task "Rounds" in in-review with a reviewer session that is alive
    And a developer session on the same task that is alive
    And the send-back transition closes the task's sessions and spawns the developer
    When the reviewer sends the task back
    Then the developer's old tab was closed
    And a new developer session runs in a new tab of the task's workspace
    And the history says the developer's session was started, not found

  Scenario: closing the last session closes the workspace
    Given a task "Finishing" in rollout with a deployer session and a closed developer session
    When the coordinator finishes the task
    Then the "deployer" tab was closed
    And cmux has no workspace for the task

  Scenario: two sessions in one workspace are closed by one move
    Given a task "Two tabs" in rollout with a live reviewer session and a live deployer session
    And the fake cmux lists a closed surface once more after its close
    When the coordinator finishes the task
    Then both tabs are recorded closed and the move happened
    And cmux has no workspace for the task

  Scenario: the project's own sessions share one workspace
    When the human runs acs start
    Then cmux has a workspace titled "🧭 <project name>" in the project's group
    And it has a tab named "coordinator"
    When the human runs acs up
    Then that workspace has the tabs "coordinator" and "dashboard"
    And acs up says the coordinator is alive and the dashboard is started

  Scenario: a renamed task retitles its workspace's description
    Given a task "Old title" in in-development with a developer session
    When the human edits the task's title to "New title" with the CLI
    And the task is handed over and a reviewer session starts
    Then the task's workspace has the description "New title"

  Scenario: a workspace in the old shape converts when its session is dead
    Given a task "Legacy" in in-development with a developer session whose process is gone
    And cmux has a workspace titled "<id> developer" for it, in the old shape
    When the coordinator runs acs spawn on the task
    Then the old workspace was closed
    And cmux has a workspace titled "<emoji> <id>" with a "developer" tab

  Scenario: a workspace in the old shape is left alone while its session is alive
    Given a task "Legacy alive" in in-development with a developer session that is alive
    And cmux has a workspace titled "<id> developer" for it, in the old shape
    When the human runs acs up
    Then no workspace was closed
    And acs up says the session is alive

  Scenario: a wake is typed and then entered as two keystrokes
    Given a task "Wake me" in in-development with a developer session that is alive
    And a reviewer session on the same task that is alive
    When the coordinator wakes the developer by sending the task back
    Then the wake was typed into the "developer" tab and not into "reviewer"
    And the fake cmux received a send of the text with no line break, and then a send-key enter on the same tab

  Scenario: a wake reaches the right tab
    Given a task "Wake me" in in-development with a developer session that is alive
    And a reviewer session on the same task that is alive
    When the coordinator wakes the developer by sending the task back
    Then the wake was typed into the "developer" tab and not into "reviewer"

  Scenario: two tabs with the same name refuse, as two workspaces did
    Given a task "Twins" in in-development with a developer session that is alive
    And a reviewer session on the same task that is alive
    And cmux has a second tab named "developer" in the task's workspace
    When the coordinator wakes the developer by sending the task back
    Then the wake is refused and the history names both tabs

  Scenario: a forced spawn asks the live session for a handoff note
    Given a task "Handoff" in in-development with a developer session that is alive
    When the human runs acs spawn on it with --force-new and --handoff-timeout 30s
    Then the fake cmux received one send to that session's tab that names "handoff:" and the task
    When the session starts a turn with the request
    Then the replacement does not start before a session.stopped of that session is logged
    When a handoff: note and then a session.stopped of that session are logged
    Then the replacement starts, and its first message names the note's sequence

  Scenario: the handoff request tells the session to read its task first
    Given a task "Handoff" in in-development with a developer session that is alive
    When the human runs acs spawn on it with --force-new and --handoff-timeout 30s
    Then the fake cmux received one send to that session's tab that tells it to start from acs show of the task
    When a session.waiting of that session is logged after the request
    Then the replacement starts

  Scenario: no handoff note within the timeout
    Given a task "Quiet" in in-development with a developer session that is alive
    When the human runs acs spawn on it with --force-new and --handoff-timeout 1s
    And the session starts a turn with the request
    Then the replacement starts after the timeout, and its first message says that no handoff note came

  Scenario: a session blocked on a prompt counts as ended
    Given a task "Watching" in in-development with a developer session that is alive
    When the human runs acs spawn on it with --force-new and --handoff-timeout 30s
    And a session.waiting of that session is logged after the request
    Then the replacement starts

  Scenario: a session whose harness is gone is not asked
    Given a task "Gone" in in-development with a developer session whose process is gone
    When the human runs acs spawn on it with --force-new
    Then the fake cmux received no send, and the replacement starts at once

  Scenario: acs up brings back only the session that owns the task
    Given a task "First" in in-review that had a developer session and a reviewer session
    And every session of the project is gone, as after a restart
    When the human brings the project up
    Then the reviewer of "First" has a session again
    And the developer of "First" has none, and the output says that it comes back when the task moves to it

  Scenario: a task that waits for the human gets no session
    Given a task "First" in human-review that had a developer session and a tester session
    And every session of the project is gone, as after a restart
    When the human brings the project up
    Then no session starts for "First"

  Scenario: the project's own sessions come back
    Given a project whose coordinator session is gone, as after a restart
    When the human brings the project up
    Then the coordinator has a session again

  Scenario: a session that was left out comes back with its conversation
    Given a task "First" in in-review whose developer session was left out when the project came up
    When the reviewer sends "First" back
    Then the developer's session is resumed, not started fresh

  Scenario: acs up can still bring back every session
    Given a task "First" in in-review that had a developer session and a reviewer session
    And every session of the project is gone, as after a restart
    When the human brings the project up with every session
    Then the developer and the reviewer of "First" have a session again

  Scenario: a dry run names what would come back and what would not
    Given a task "First" in in-review that had a developer session and a reviewer session
    And every session of the project is gone, as after a restart
    When the human asks what bringing the project up would do
    Then the answer names the reviewer of "First" as coming back and the developer as left out
    And no session starts

  Scenario: a focus on a system that is not macOS asks only cmux
    Given acs runs on a system that is not macOS
    When the human asks for the window of a session
    Then acs asks cmux for the window
    And acs activates no application

  Scenario: a dashboard that was started the way the docs give for a login can start a session
    Given a project whose dashboard was started outside any cmux window, in the way the docs give
    And a task "Ready" that can start
    When the human starts the task from the dashboard
    Then the task's session opens in cmux

  Scenario: a tab that cannot be named is still the session of the task
    Given a cmux that fails to rename a tab
    And a task "First"
    When the coordinator starts "First"
    Then "First" is in in-development
    And the developer's session is recorded with its tab
    And the move warns that the tab could not be named
    And the history of "First" warns that the tab could not be named

  Scenario: a retry after such a start makes no second session
    Given a cmux that fails to rename a tab
    And a task "First"
    And the coordinator started "First"
    When acs starts the developer's session of "First" again
    Then cmux holds one tab for the developer of "First"

  Scenario: a later move reaches the tab that has no name
    Given a cmux that fails to rename a tab
    And a task "First"
    And the coordinator started "First"
    When the coordinator deploys "First"
    Then cmux holds no tab for the developer of "First"

  Scenario: a start that makes nothing fails and leaves nothing
    Given a cmux that fails to make a tab
    And a task "First"
    When the coordinator starts "First"
    Then the move is refused
    And cmux holds no tab for "First"

  Scenario: a tab that cmux made without an answer is found
    Given a cmux that makes the tab but gives no answer in time
    And a task "First"
    When the coordinator starts "First"
    Then the developer's session is recorded with its tab


  Scenario: a move that wakes a session with a saved state decodes no whole log
    Given a board with a saved state
    And a task "Wake me" in in-development with a developer session that is alive
    And a reviewer session on the same task that is alive
    When the coordinator wakes the developer by sending the task back
    Then the wake was typed into the "developer" tab and not into "reviewer"
    And the command decoded no whole log
