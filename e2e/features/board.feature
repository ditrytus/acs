Feature: The board

  Scenario: a task is created and moved
    Given an empty project
    When the human creates a task "x"
    Then acs list shows "x" in draft

  @old-dashboard
  Scenario: a task moved on the dashboard is moved on the board
    Given an empty project
    When the human creates a task "x"
    And the human opens the dashboard
    And the human switches the view to workflows
    Then the dashboard shows "x" in draft
    When the human moves "x" to new on the dashboard
    Then acs show says "x" is in new
    And the dashboard shows "x" in new

  Scenario: the board file holds a note right after the command that wrote it
    Given a task "First" in new
    When the human adds a note "seen" to "First"
    Then the board file names "First" with its note "seen"
