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
  Scenario: a stop that a quiet hand-over follows does not wake a watcher
    Given a task "First" in in-development with a developer session
    And the coordinator waits with a settle time
    When the developer session stops its turn
    And the coordinator blocks "First" after the wait has read the stop
    And the settle time ends
    Then the wait has not ended
    When the human unblocks "First"
    Then the wait ends on the unblock, after its own settle time

  Scenario: a wait goes on when a task is created in a workflow added after it started
    Given the coordinator waits on the board
    When a workflow is added to the profile
    And a task is created in that workflow
    Then the wait does not end with an error
    And the wait reports the new task

  Scenario: a session with background work is not silent
    Given a task "First" whose developer ended its turn long ago with a background command running
    When the coordinator reads the stale report
    Then "First" is not silent, and the report says that a background command runs

  Scenario: a session with nothing running is silent as before
    Given a task "First" whose developer ended its turn long ago with nothing running
    When the coordinator reads the stale report
    Then "First" is silent
