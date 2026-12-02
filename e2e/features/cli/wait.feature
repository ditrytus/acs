Feature: a wait gathers what lands while it settles

  @slow
  Scenario: a stop and the hand-over after it end the wait in one batch
    Given a task "First" in in-development with a developer session
    And the coordinator waits with a settle time
    When the developer session stops its turn
    And the developer hands "First" over inside the settle time
    Then the wait ends once
    And it prints the stop and the move together

  Scenario: a wait goes on when a task is created in a workflow added after it started
    Given a session that waits on the board
    When a workflow is added to the profile
    And a task is created in that workflow
    Then the wait does not end with an error
    And the wait wakes on the next event that concerns its session
