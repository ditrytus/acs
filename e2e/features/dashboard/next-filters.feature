Feature: the filters of the new dashboard

  Scenario: every value starts ticked, with its count
    Given tasks "First" and "Second" in new, and a task "Third" in development
    When the human opens the new dashboard
    Then the Status block lists "new" with the count 2 and "in-development" with the count 1
    And every value of the Status block is ticked
    And the list shows 3 rows

  Scenario: unticking a value hides its tasks
    Given tasks "First" in new and "Third" in development
    And the new dashboard is open
    When the human unticks "new" in the Status block
    Then the list shows "Third" and not "First"
    And the row of "Third" is the same element as before

  Scenario: only keeps one value
    Given tasks in new, in development and in review
    And the new dashboard is open
    When the human chooses "only" on "in-review" in the Status block
    Then the list shows only the task in review

  Scenario: all ticks the block again
    Given tasks in new and in development
    And the new dashboard is open with "new" unticked in the Status block
    When the human chooses "all" in the Status block
    Then the list shows both tasks

  Scenario: a value that appears later shows when values were only unticked
    Given a task "First" in new and a task "Third" in development
    And the new dashboard is open with "new" unticked in the Status block
    When the human moves "Third" to in-review
    Then the list shows "Third"
    And the Status block lists "in-review", ticked

  Scenario: the filters are there after a reload
    Given tasks "First" in new and "Third" in development
    And the new dashboard is open with "new" unticked in the Status block
    When the human reloads the page
    Then "new" is unticked in the Status block
    And the list shows "Third" and not "First"

  Scenario: the column hides and comes back
    Given a task "First" in new
    And the new dashboard is open
    When the human presses the key for the left column
    Then the left column is hidden and the list is wider
    When the human presses the key for the left column
    Then the left column is shown

  Scenario: a row that comes back is the same row, and no other row is redrawn
    Given a task "First" in new
    And a task "Second" in draft
    And the new dashboard is open
    When the human unticks "new" in the Status block
    And the human chooses "all" in the Status block
    Then the list shows 2 rows
    And the rows that were there are the same elements as before
    And nothing was redrawn outside the row of "First"

  Scenario: the page works when the browser refuses its storage
    Given a task "First" in new
    And a browser that refuses its storage
    When the human opens the new dashboard
    And the human unticks "new" in the Status block
    Then the list shows 0 rows

  Scenario: a folded block stays open after the human opens it
    Given a task "First" in new
    And the new dashboard is open
    When the human opens the Type block
    And the human reloads the page
    Then the Type block lists "feature", ticked

  Scenario: only is reached with the keyboard
    Given tasks in new and in development
    And the new dashboard is open
    When the human tabs from the tick of "new" in the Status block and presses Enter
    Then the list shows only the task in new

  Scenario: no key acts on a selected row that the filters remove
    Given a task "First" in new
    And a task "Second" in draft
    And the new dashboard is open
    When the human selects the row of "First"
    And the human unticks "new" in the Status block
    And the human presses the key for a note
    Then no box is open

  Scenario: a status that no task has is offered
    Given a project with a task "First" in new and no parked task
    When the human opens the new dashboard
    Then the Status block lists parked with the count 0

  Scenario: a filter for a status that no task has yet fills later
    Given the new dashboard is open with a task "First" in new
    When the human keeps only the status parked
    Then the list is empty
    When "First" moves to parked
    Then the list shows "First"

  Scenario: every status of the profile is offered
    Given a project whose profile has two workflows
    When the human opens the new dashboard
    Then the Status block lists every status of both workflows

  Scenario: a label of an open task has a block
    Given a task "First" in new with the label team set to "red"
    When the human opens the new dashboard
    Then the column has a block "team" with the values "red" and none

  Scenario: a label that only done tasks carry has no block
    Given a task "Old" in done with the label team set to "red"
    And a task "First" in new with no label
    When the human opens the new dashboard
    Then the column has no block "team"

  Scenario: a label's values come from done and dropped tasks too
    Given a task "First" in new with the label team set to "red"
    And a task "Old" in dropped with the label team set to "blue"
    When the human opens the new dashboard
    Then the block "team" lists "red" and "blue"

  Scenario: the emoji of a task is no filter
    Given a task "First" in new with an emoji label
    When the human opens the new dashboard
    Then the column has no block for the emoji

  Scenario: a view that filters by initiative reads as before
    Given a saved view that keeps the initiative "alpha" only
    When the human opens the view on the new dashboard
    Then the list shows the tasks of the initiative "alpha" only
