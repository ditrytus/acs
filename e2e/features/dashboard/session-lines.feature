@old-dashboard @slow
Feature: Session lines
  A task's chip and its tab show one line for each session that may still
  run. The sessions that are over, closed or ended, are one line for each
  agent type and state with a count, after the others.

  Background:
    Given a fixture project with the e2e profile

  Scenario: the closed sessions of one agent type are one line with a count
    Given a task "Rounds" in in-development whose developer session closed three times and runs a fourth
    When the dashboard is open
    Then the task's chip shows the session lines "developer · running" then "developer · closed ×3"

  Scenario: one closed session keeps its own line
    Given a task "Once" in rollout whose developer session closed and whose deployer session runs
    When the dashboard is open
    Then the task's chip shows the session lines "deployer · running" then "developer · closed"

  Scenario: a grouped line of the task tab opens to its sessions
    Given a task "Rounds" in in-development whose developer session closed three times and runs a fourth
    And the dashboard is open
    When the human selects the task
    Then the Sessions section shows "developer · running" and "developer · closed ×3"
    When the human opens the line "developer · closed ×3"
    Then 3 rows read "developer · closed", each with its session's message, in the order of the board's sessions

  @slow
  Scenario: a session whose process is gone says so
    Given a task "Busy" in in-development with a developer session that is alive
    And the dashboard is open
    When the developer session's process is killed
    Then the developer's session line says that its process is gone

  @slow
  Scenario: a session that waited when its process died is not shown as waiting in its window
    Given a task "Busy" in in-development with a developer session that is alive and waits for a permission
    And the dashboard is open
    When the developer session's process is killed
    Then the Needs you row of "Busy" says that the session's process is gone
    And the Needs you row of "Busy" has no button to jump to a window

  Scenario: a tool that runs shows on the session's line
    Given a task "Busy" in in-development with a developer session that has started a turn and not stopped
    When the developer's session reports that the tool "Bash" starts
    Then the developer's session line says that it is in Bash

  Scenario: the line clears when the tool ends
    Given a task "Busy" in in-development with a developer session that is in the tool "Bash"
    When the developer's session reports that it used the tool "Bash"
    Then the developer's session line does not say that it is in a tool

  Scenario: a tool's start does not end a wait
    Given a task "Busy" in in-development with a developer session that waits for a permission
    When the developer's session reports that the tool "Bash" starts
    Then the developer's session line still says that it waits

  Scenario: the line clears when the tool fails
    Given a task "Busy" in in-development with a developer session that is in the tool "Bash"
    When the developer's session reports that the tool "Bash" failed
    Then the developer's session line does not say that it is in a tool

  Scenario: the time of a running tool shows on a chip that can jump to a window
    Given the project's sessions run in cmux
    And a task "Busy" in in-development with a developer session that is in the tool "Bash"
    When the dashboard is open
    Then the developer's session line shows how long it is in Bash, not cut off

  Scenario: a long tool name leaves the time in view
    Given the project's sessions run in cmux
    And a task "Busy" in in-development with a developer session that is in the tool "mcp__grafana-dev__query_prometheus"
    When the dashboard is open
    Then the developer's session line shows how long it is in the tool, not cut off
