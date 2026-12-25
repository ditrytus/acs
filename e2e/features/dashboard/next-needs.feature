Feature: what needs the human on the new dashboard

  Scenario: a task with an open question is marked
    Given a task "Asked" in development with an open question "Which port?"
    And a task "Quiet" in development
    When the human opens the new dashboard
    Then the row of "Asked" has the orange edge and the chip "question"
    And the row of "Asked" shows "Which port?" on its second line
    And the row of "Quiet" has no orange edge and no chip of a need

  Scenario: open assumptions are counted on the chip
    Given a task "Assumed" in development with 2 open assumptions
    When the human opens the new dashboard
    Then the row of "Assumed" has the chip "2 assumptions"

  Scenario: a status that the human owns names its kind
    Given a task "Offered" in proposed, a task "Stuck" in blocked and a task "Built" in human-review
    When the human opens the new dashboard
    Then the row of "Offered" has the chip "proposal"
    And the row of "Stuck" has the chip "blocked"
    And the row of "Built" has the chip "review"

  Scenario: a session that waits in its window is a need
    Given a task "Busy" in development with a developer session that waits for a permission
    When the human opens the new dashboard
    Then the row of "Busy" has the orange edge and a chip for the permission

  Scenario: a long permission leaves the question readable
    Given a task "Asked" in development with an open question "Which port?"
    And a developer session of "Asked" that waits for a permission to use a tool with a long name
    And a window 900 pixels wide
    When the human opens the new dashboard
    Then the row of "Asked" shows "Which port?" on its second line, not cut to nothing
    And the chip of the permission ends in an ellipsis
    And the tooltip of that chip has the tool's full name

  Scenario: the Needs you block counts each kind
    Given a task "Asked" in development with an open question "Which port?"
    And a task "Offered" in proposed
    And a task "Quiet" in development
    When the human opens the new dashboard
    Then the Needs you block is the first block of the left column
    And the Needs you block lists "question" with the count 1, "proposal" with the count 1 and "nothing" with the count 1

  Scenario: unticking nothing keeps only what needs the human
    Given a task "Asked" in development with an open question "Which port?"
    And a task "Quiet" in development
    And the new dashboard is open
    When the human unticks "nothing" in the Needs you block
    Then the list shows "Asked" and not "Quiet"

  Scenario: a need that ends leaves its row in place
    Given a task "Asked" in development with an open question "Which port?"
    And a task "Quiet" in development
    And the new dashboard is open
    When the human answers the question of "Asked"
    Then the row of "Asked" has no orange edge and no chip of a need
    And the row of "Asked" is the same element as before
    And the row of "Quiet" is the same element as before

  Scenario: a failed triggered move is marked
    Given a task "First" in human-review whose trigger fires and whose move has an action that fails with "the worktree has changes"
    And a task "Quiet" in development
    And the board is polled
    When the human opens the new dashboard
    Then the row of "First" has the orange edge and the chips "review" and "failed move"
    And the tooltip of the chip "failed move" names the move, the action and "the worktree has changes"
    And the row of "Quiet" has no orange edge and no chip of a need

  Scenario: the Needs you block counts a failed move
    Given a task "First" in development whose trigger fires and whose move has an action that fails with "the worktree has changes"
    And a task "Quiet" in development
    And the board is polled
    When the human opens the new dashboard
    Then the Needs you block lists "failed move" with the count 1 and "nothing" with the count 1

  Scenario: the Needs you view shows a task whose only need is a failed move
    Given a task "First" in development whose trigger fires and whose move has an action that fails with "the worktree has changes"
    And a task "Quiet" in development
    And the board is polled
    When the human opens the new dashboard
    And the human opens the view "Needs you"
    Then the list shows "First" and not "Quiet"
    And the page sets the app's badge to 1

  Scenario: a failed move that is made leaves no chip
    Given a task "First" in human-review whose trigger fires and whose move has an action that fails with "the worktree has changes"
    And the board is polled
    And the new dashboard is open
    And the row of "First" has the chip "failed move"
    When the action starts to pass
    And the board is polled
    Then the row of "First" has no chip "failed move"

  Scenario: Needs you says that the saved state is switched off
    Given a board whose saved state is switched off
    When the human opens the new dashboard
    Then "Needs you" has a line that says the saved state is switched off

  Scenario: Needs you has no such line while the saved state is on
    Given a board with a saved state
    When the human opens the new dashboard
    Then "Needs you" has no line about the saved state
