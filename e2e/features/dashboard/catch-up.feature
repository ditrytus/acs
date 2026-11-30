@old-dashboard
Feature: the dashboard catches up with the board before a step acts

  Scenario: a task made after the page opened is on the page before the next step
    Given the dashboard is open
    And the human switches the view to workflows
    When the human creates a task "Late" in new
    And the dashboard has caught up with the board
    Then the dashboard shows "Late" in new

  Scenario: a step that waits for the board does not wait when the page is current
    Given the dashboard is open
    And no event was written since the page opened
    When the dashboard has caught up with the board
    Then the step ends at once

  Scenario: the wait lasts until the page has drawn a late write
    Given the dashboard is open
    When the human creates a task "Late" in new
    Then the page has drawn the last event of the board

  Scenario: a burst of events costs at most two reloads
    Given the dashboard is open
    When five notes are written to one task in the same second
    And the dashboard has caught up with the board
    Then the page has asked for the list of tasks at most twice since the first note
    And the page has drawn the last event of the board

  Scenario: the page shows a new task without the dashboard's periodic look
    Given the dashboard runs with its periodic look switched off, and is open
    And the human switches the view to workflows
    When the human creates a task "Late" in new
    Then the dashboard shows "Late" in new

  @slow
  Scenario: the page shows a session's tool use without the periodic look
    Given the dashboard runs with its periodic look switched off
    And a task "Busy" in in-development with a developer session that is alive
    And the dashboard is open
    When the developer's session reports that the tool "Read" starts
    Then the developer's session line names the tool "Read"
