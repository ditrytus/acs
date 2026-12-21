Feature: a polling pass

  Background:
    Given a project whose profile limits the statuses in-development and in-review together to 1 task

  @slow
  Scenario: a pass runs the probes of different tasks at the same time
    Given 25 tasks in human-review whose probes each take 2 seconds and do not fire
    When the board is polled
    Then the pass ends in less than 15 seconds
    And the poll says that it ran 25 probes and moved nothing

  Scenario: the last pass is shown when it moved nothing
    Given a task "First" in human-review whose trigger does not fire
    When the board is polled
    And the human asks for the last pass
    Then the answer says when the pass started and ended, and that it ran 1 probe

  @slow
  Scenario: a wait that polls moves a task whose trigger fires after the wait started
    Given a task "First" in human-review whose trigger for a conflict does not fire yet
    And the coordinator waits and polls
    When the trigger of "First" starts to fire
    And a developer writes a note on another task during the next pass
    Then "First" is in in-development within the interval and one pass

  Scenario: the last pass of a wait is shown
    Given a task "First" in human-review whose trigger does not fire
    And the coordinator waits and polls
    When the human asks for the last pass
    Then the answer names a pass that the wait ran

  Scenario: a triggered move that a limit holds is counted
    Given a task "First" in human-review whose trigger for a conflict fires
    And a task "Second" in in-development
    When the board is polled
    Then the poll says that 1 move waits for room, and names "First" and the limit in-flight
    And the poll reports no error

  Scenario: a task that moved while its probe ran is left for a later pass
    Given a task "First" in human-review whose probe takes 2 seconds and fires
    When the board is polled
    And the human moves "First" while the probe runs
    Then the pass makes no move for "First"

  Scenario: a pass that is ended in the middle says so
    Given a task "First" in human-review whose probe takes 10 seconds
    When the board is polled
    And the poll is ended after 1 second
    And the human asks for the last pass
    Then the answer says that the pass did not end

  Scenario: an interrupted pass stops its probes
    Given 3 tasks in human-review whose probes each take a minute
    When the board is polled and the poll is interrupted
    Then no probe is left
    And the last pass says that it did not end

  Scenario: an interrupted wait stops the probes of its pass
    Given 3 tasks in human-review whose probes each take a minute
    When the coordinator waits and polls, and the wait is interrupted during the pass
    Then no probe is left
    And the wait left no record
    And the last pass says that it did not end

  @slow
  Scenario: a pass inside a wait reads no event again
    Given a board with a long log and a task "First" in human-review whose trigger does not fire
    And the coordinator waits and polls
    When a pass runs
    Then the pass read no event of the log again

  Scenario: a pass does not move a task that moved a moment before
    Given a task "First" in human-review whose trigger for a conflict fires
    And the coordinator waits and polls
    When the human moves "First" just before the pass makes its move
    Then the pass makes no move for "First"

  Scenario: a triggered move whose action fails the same way writes one line
    Given a task "First" in human-review whose trigger fires and whose move has an action that fails with "the worktree has changes"
    When the board is polled 5 times
    Then the history of "First" has one line for the failed action
    And "First" is in human-review

  Scenario: a triggered move whose action fails is in Needs you
    Given a task "First" in human-review whose trigger fires and whose move has an action that fails with "the worktree has changes"
    When the board is polled
    Then Needs you lists "First" with the move, the action and "the worktree has changes"

  Scenario: the move is made when the action passes
    Given a task "First" in human-review whose trigger fires and whose move has an action that fails with "the worktree has changes"
    And the board is polled
    When the action starts to pass
    And the board is polled
    Then "First" is in in-development
    And Needs you does not list "First"

  Scenario: a different failure is one more line
    Given a task "First" in human-review whose trigger fires and whose move has an action that fails with "the worktree has changes"
    And the board is polled
    When the action starts to fail with "the branch is gone"
    And the board is polled 2 times
    Then the history of "First" has two lines for the failed action
    And Needs you lists "First" with the move, the action and "the branch is gone"
