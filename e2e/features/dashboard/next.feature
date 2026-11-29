Feature: the new dashboard page, beside the old one

  Scenario: the new page lists the tasks
    Given tasks "First" and "Second" in new
    When the human opens the new dashboard
    Then the list shows "First" and "Second" with their ids

  Scenario: a new task shows without a reload
    Given a task "First" in new
    And the new dashboard is open
    When the human creates a task "Late" in new
    Then the list shows "Late"
    And the rows that were there are the same elements as before

  Scenario: a changed task changes its own row only
    Given tasks "First" and "Second" in new
    And the new dashboard is open
    When the human renames "First" to "Renamed"
    Then the list shows "Renamed"
    And the rows that were there are the same elements as before
    And nothing was redrawn outside the row of "Renamed"

  Scenario: a row stays with its task when the order changes
    Given a task "First" in new
    And the new dashboard is open
    When the server starts to list the tasks newest first
    And the human creates a task "Late" in new
    Then the list shows "Late"
    And the rows that were there are the same elements as before

  Scenario: the old page is still there
    Given a task "First" in new
    When the human opens the dashboard
    Then the chip of "First" is shown
