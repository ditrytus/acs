Feature: one full check at a time
  The heavy targets of the repository's Makefile take a place in one queue
  for the machine. A stand-in takes the place of the tests: it only waits.
  A push goes to a remote of the scenario's own, through the repository's
  pre-push hook, and stand-ins take the place of its tools.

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

  Scenario: a push does not wait for a check
    Given a check runs in the worktree "one"
    When the developer pushes from the worktree "two"
    Then the push ends while the check of "one" still runs

  Scenario: a push with a lint fault is still refused
    Given a commit in the worktree "two" that the linter refuses
    When the developer pushes from the worktree "two"
    Then the push is refused and names the linter's finding

  Scenario: a push with a file that is not formatted is refused
    Given a commit in the worktree "two" with a file that is not formatted
    When the developer pushes from the worktree "two"
    Then the push is refused and names the file to format

  Scenario: a lint fault does not hide the file that is not formatted
    Given a commit in the worktree "two" with a file that is not formatted
    And a commit in the worktree "two" that the linter refuses
    When the developer pushes from the worktree "two"
    Then the push is refused and names the linter's finding
    And the push is refused and names the file to format

  Scenario: a unit test that fails stops the check, not the push
    Given a commit in the worktree "two" with a unit test that fails
    When the developer pushes from the worktree "two"
    Then the push is accepted
    And a check of the worktree "two" is refused

  Scenario: the queue's program follows the package it is built from
    Given the queue's program is built
    When a file of the wait-file package changes
    And the developer asks for the queue
    Then the queue's program was built again
