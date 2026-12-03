Feature: no row of the new dashboard moves under the reader

  Scenario: a row does not move under the pointer
    Given a task "Steady" and a task "Mover" in development, and the new dashboard is open, ordered by last change
    And the pointer is on the row of "Steady"
    When the task "Mover" changes on the board, so that the order would change
    Then the row of "Steady" is at the same place on the screen
    And a pill says that a new order is held

  Scenario: a row changes in place while the list is held
    Given a task "Mover" in development, and the new dashboard is open
    And the pointer is on the list
    When the task "Mover" moves to review
    Then the row of "Mover" shows review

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
    When the human presses "Show now"
    Then the list has the row of "Newcomer"

  Scenario: a change that the human makes is not held
    Given the new dashboard is open, the pointer is on the list and a new task "Newcomer" is held
    When the human orders the list by number
    Then the list has the row of "Newcomer"
    And the page has no pill

  Scenario: an open box holds the list
    Given a task "Steady" in development, and the new dashboard is open with the note box of "Steady" open
    When a task "Newcomer" is created
    Then the list has no row of "Newcomer"

  Scenario: the box of a card holds the list
    Given a task "Steady" in review, and the new dashboard is open with the cursor in the box of its card
    When a task "Newcomer" is created
    Then the list has no row of "Newcomer"
    When the cursor leaves the box
    Then the list has the row of "Newcomer"

  Scenario: a changed cell flashes once
    Given a task "Mover" in development, and the new dashboard is open
    When the task "Mover" moves to review
    Then the status of the row of "Mover" flashes once

  Scenario: an age that the clock writes does not flash
    Given a task "Busy" whose developer session gave a sign of life just now
    And the human watches the new dashboard
    When the age of the row of "Busy" has changed
    Then nothing flashed

  Scenario: "Show now" leaves an open box as it is
    Given a task "Steady" in development, and the new dashboard is open with the note box of "Steady" open
    When a task "Newcomer" is created
    And the human presses "Show now"
    Then the list has the row of "Newcomer"
    And the note box of "Steady" still has the cursor
