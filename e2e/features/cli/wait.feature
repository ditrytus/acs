Feature: a wait gathers what lands while it settles

  @slow
  Scenario: a stop and the hand-over after it end the wait in one batch
    Given a task "First" in in-development with a developer session
    And the coordinator waits with a settle time
    When the developer session stops its turn
    And the developer hands "First" over inside the settle time
    Then the wait ends once
    And it prints the stop and the move together

  @slow
  Scenario: a wait stays asleep when the event that armed its window turns quiet
    Given a task "First" in in-development with a developer session
    And the coordinator waits with a settle time
    When the human notes "First"
    And the coordinator blocks "First" inside the settle time
    And the settle time ends
    Then the wait has not ended
    When the human unblocks "First"
    Then the wait has not ended
    And the wait ends on the unblock after its own settle time

  Scenario: a wait goes on when a task is created in a workflow added after it started
    Given the coordinator waits on the board
    When a workflow is added to the profile
    And a task is created in that workflow
    Then the wait does not end with an error
    And the wait reports the new task
