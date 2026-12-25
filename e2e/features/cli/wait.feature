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

  Scenario: a wait finds a saved state that disagrees with the log
    Given a board with a saved state
    And the coordinator waits on the board
    When one field of the task "First" is changed in the saved state
    Then the wait ends and gives the differing saved state as its reason
    And the saved state is put aside as switched off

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

  @slow
  Scenario: a wait that hears nothing reads nothing again
    Given a board with a long log
    And the coordinator waits
    When no event is written for three turns of the wait
    Then the wait read no event of the log again in those turns

  @slow
  Scenario: a wait still ends on an event after quiet turns
    Given a board with a long log
    And the coordinator waits through three quiet turns
    When a developer writes a note
    Then the wait ends and prints the note

  @slow
  Scenario: a wait goes on when the log is replaced
    Given the coordinator waits
    When the log file is replaced by one with more events
    Then the wait reads the log whole once and goes on

  Scenario: a wait does not end on its own caller's quiet events
    Given a board whose only new event is the end of the coordinator's own turn
    And the coordinator waits
    When the time of the quiet limit passes on the test's clock
    Then the wait goes on

  Scenario: a quiet event of another actor still ends the wait at the limit
    Given a board on which a developer's session ended a turn that wakes nobody
    And the coordinator waits
    When the time of the quiet limit passes on the test's clock
    Then the wait ends and prints the event of the developer

  Scenario: many quiet events of the caller do not end the wait
    Given a board on which the coordinator wrote as many quiet events as the limit of events
    And the coordinator waits
    Then the wait goes on
