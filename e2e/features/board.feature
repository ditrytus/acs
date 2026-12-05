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

  Scenario: the list is the same after it stopped building histories
    Given a board with three tasks that each have a history of moves and notes
    When the human lists the tasks
    Then the list names the three tasks with their status, as before

  Scenario: the list in JSON keeps its fields
    Given a board with a task "First" that has a history
    When the human lists the tasks as JSON
    Then each field that the list gave before is there with the same value
