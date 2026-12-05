Feature: no row of the new dashboard moves under the reader

  Scenario: a row does not move under the pointer
    Given a task "Steady" and a task "Mover" in development, and the new dashboard is open, ordered by last change
    And the human moves the pointer to the row of "Steady"
    And the place of the row of "Steady" is noted
    When the human moves "Mover" to review
    Then the row of "Steady" is at the same place on the screen
    And a pill says that a new order is held

  Scenario: a row changes in place while the list is held
    Given a task "Steady" and a task "Mover" in development, and the new dashboard is open, ordered by last change
    And the pointer is on the list
    When the human moves "Mover" to review
    Then the row of "Mover" shows the status review
    And the status of the row of "Mover" flashes once
    And a pill says that a new order is held

  Scenario: a row that left the view stays, dimmed
    Given a task "Leaver" in development, and the new dashboard is open with the done tasks hidden
    And the pointer is on the list
    When the task "Leaver" is dropped
    Then the row of "Leaver" is still in the list, dimmed
    And a pill says that 1 row left

  Scenario: a new task waits while the list is held
    Given the new dashboard is open and the pointer is on the list
    When a task "Newcomer" is created
    Then the list has no row of "Newcomer"
    And a pill says that 1 new row is held

  Scenario: the held changes land when the pointer leaves
    Given the new dashboard is open, the pointer is on the list and a new task "Newcomer" is held
    When the pointer leaves the list
    Then the list has the row of "Newcomer"
    And the page has no pill

  Scenario: "Show now" applies what is held
    Given the new dashboard is open, the pointer is on the list and a new task "Newcomer" is held
    When the human presses "Show now" on the pill
    Then the list has the row of "Newcomer"

  Scenario: a change that the human makes is not held
    Given the new dashboard is open, the pointer is on the list and a new task "Newcomer" is held
    When the human orders the list by number
    Then the list has the row of "Newcomer"
    And the page has no pill

  Scenario: a view that the human picks is not held
    Given the new dashboard is open, the pointer is on the list and a new task "Newcomer" is held
    When the human presses the key "1"
    Then the page has no pill
    When the human presses the key "2"
    Then the list has the row of "Newcomer"

  Scenario: an open box holds the list
    Given a task "Steady" in development, and the new dashboard is open with its note box open
    When a task "Newcomer" is created
    Then the list has no row of "Newcomer"

  Scenario: an open box holds the list while a button of the box has the focus
    Given a task "Steady" in development, and the new dashboard is open with its note box open
    When the human presses the key "Tab"
    And a task "Newcomer" is created
    Then the list has no row of "Newcomer"
    And a pill says that 1 new row is held

  Scenario: the box of a card holds the list
    Given a task "Steady" in review, and the new dashboard is open with the cursor in the box of its card
    When a task "Newcomer" is created
    Then the list has no row of "Newcomer"
    When the cursor leaves the box
    Then the list has the row of "Newcomer"

  Scenario: the order of the statuses is not held when the page learns it late
    Given the new dashboard, grouped by status, reloads with the pointer on the list before it knows the order of the statuses
    When the page learns the order of the statuses
    Then the headers are in the order of the statuses
    And the page has no pill

  Scenario: a flash that the human hid does not come back
    Given a task "Mover" in development, and the new dashboard is open, grouped by status
    When the human moves "Mover" to review
    And the human folds and opens the group of review while the cell flashes
    Then the status of the row of "Mover" flashes once

  Scenario: a changed cell flashes once
    Given a task "Mover" in development, and the new dashboard is open
    When the human moves "Mover" to review
    Then the status of the row of "Mover" flashes once

  Scenario: an age that the clock writes does not flash
    Given a task "Busy" whose developer session gave a sign of life just now
    And the human watches the new dashboard
    When the age of the row of "Busy" has changed
    Then nothing flashed

  Scenario: "Show now" leaves an open box as it is
    Given a task "Steady" in development, and the new dashboard is open with its note box open
    When a task "Newcomer" is created
    And the human presses "Show now" on the pill
    Then the list has the row of "Newcomer"
    And the note box of "Steady" still has the cursor

  Scenario: the pill does not come under the pointer
    Given the new dashboard is open and the pointer is on the first row of the list
    When a task "Newcomer" is created
    Then the pill of held changes shows
    And the row is still what the pointer is on

  Scenario: the pill moves no row
    Given the new dashboard is open with a task "First" in the list
    When a task "Newcomer" is created
    Then the row of "First" is where it was on the screen

  Scenario: the pill stays in view in a scrolled list
    Given the new dashboard is open with more tasks than the list shows, scrolled to its end
    When a task "Newcomer" is created
    Then the pill of held changes is in view
