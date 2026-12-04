Feature: one full check at a time
  The heavy targets of the repository's Makefile take a place in one queue
  for the machine. A stand-in takes the place of the tests: it only waits.

  Scenario: a second check waits for the first
    Given a check runs in the worktree "one"
    When a check starts in the worktree "two"
    Then the check of "two" says that 1 check is ahead, in the worktree "one"
    And the check of "two" runs no test while the check of "one" runs

  Scenario: the next check starts when the holder ends
    Given a check runs in the worktree "one"
    And a check waits in the worktree "two"
    When the check of "one" ends
    Then the check of "two" says how long it waited, and runs

  Scenario: checks run in the order in which they joined
    Given a check runs in the worktree "one"
    And a check waits in the worktree "two"
    And a check waits in the worktree "three"
    When the check of "one" ends
    Then the check of "two" runs, and the check of "three" says that 1 check is ahead

  Scenario: a whole check takes one place
    Given no check runs
    When a check with its unit tests and its scenarios runs in the worktree "one"
    Then the queue holds "one" once, from its first tests to its last

  Scenario: a holder that is gone frees the queue
    Given a check runs in the worktree "one"
    And a check waits in the worktree "two"
    When the check of "one" is killed
    Then the check of "two" runs within 30 seconds

  Scenario: the queue is shown
    Given a check runs in the worktree "one"
    And a check waits in the worktree "two"
    When the developer asks for the queue
    Then the answer names "one" as running and "two" as waiting
