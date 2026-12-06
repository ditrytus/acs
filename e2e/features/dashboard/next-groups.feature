Feature: the groups and the order of the list of the new dashboard

  Scenario: the list groups its rows by status
    Given a task "One" in development, a task "Two" in development and a task "Three" in review
    And the new dashboard is open
    When the human groups the list by status
    Then the list has a header for development with the count 2
    And the list has a header for review with the count 1
    And the row of "Three" is under the header for review

  Scenario: a task with no value has a group of its own
    Given a task "Labelled" with an initiative and a task "Plain" with none
    And the new dashboard is open
    When the human groups the list by initiative
    Then the row of "Plain" is under the last header

  Scenario: a header folds its group
    Given the new dashboard is open and the list is grouped by status
    When the human presses the header for development
    Then the list shows no row in development
    And the header for development still shows its count

  Scenario: a second press opens the group
    Given the new dashboard is open and the list is grouped by status
    When the human presses the header for development
    And the human presses the header for development
    Then the list shows every row in development

  Scenario: the list orders its rows by priority
    Given a task "Late" with priority 5 and a task "First" with priority 1
    And the new dashboard is open
    When the human orders the list by priority
    Then the row of "First" is above the row of "Late"

  Scenario: the list orders its rows by number
    Given a task "First" with priority 1 and a task "Late" with priority 5
    And the new dashboard is open
    When the human orders the list by number
    Then the row of "Late" is above the row of "First"
    When the human orders the list by priority
    Then the row of "First" is above the row of "Late"
    And the row of "First" is the same element as before
    And the row of "Late" is the same element as before

  Scenario: the group, the order and a folded group survive a reload
    Given the new dashboard is open, grouped by status, ordered by number, with the group for development folded
    When the human reloads the page
    Then the list is grouped by status and ordered by number
    And the group for development is folded

  Scenario: a folded group stays folded after a change on the board
    Given the new dashboard is open and the list is grouped by status
    When the human presses the header for development
    And the pointer leaves the list
    And the human moves "Three" to in-development
    Then the header for development has the count 3
    And the list shows no row in development
    And the row of "Three" is the same element as before

  Scenario: the keys skip the rows of a folded group
    Given the new dashboard is open and the list is grouped by status
    When the human creates a task "Zero" in draft
    And the human presses the header for development
    And the human presses the key for the next row twice
    Then the row of "Three" is selected

  Scenario: the keys walk the rows right after a choice of a group
    Given a task "One" in development, a task "Two" in development and a task "Three" in review
    And the new dashboard is open
    When the human groups the list by status
    And the human presses the key for the next row twice
    Then the row of "Two" is selected

  Scenario: the keys go on from the place of a row that a fold hid
    Given the new dashboard is open and the list is grouped by status
    When the human creates a task "Zero" in draft
    And the human presses the key for the next row twice
    And the human presses the header for development
    And the human presses the key "j"
    Then the row of "Three" is selected

  Scenario: the keys go back from the place of a row that a fold hid
    Given the new dashboard is open and the list is grouped by status
    When the human creates a task "Zero" in draft
    And the human presses the key for the next row twice
    And the human presses the header for development
    And the human presses the key "k"
    Then the row of "Zero" is selected

  Scenario: Enter opens the selected row after a press on a header
    Given the new dashboard is open and the list is grouped by status
    When the human presses the header for development
    And the human presses the key "j"
    And the human presses the key "Enter"
    Then the detail of "Three" is open
    And the group for development is folded

  Scenario: a row that the keys reach is not under its header
    Given eight tasks in draft and a new dashboard with a low window, grouped by status
    When the human walks to the last row and back up to the second
    Then the selected row is below the header for draft

  Scenario: a group says how many of its tasks need the human
    Given a task "Asked" in development with an open assumption, and a task "Quiet" in development
    And the new dashboard is open
    When the human groups the list by status
    Then the header for development says "1 needs you"

  Scenario: a folded group still says how many of its tasks need the human
    Given a task "Asked" in development with an open assumption, and a task "Quiet" in development
    And the new dashboard is open
    When the human groups the list by status
    And the human presses the header for development
    Then the header for development says "1 needs you"

  Scenario: a group with no need says nothing about needs
    Given a task "Quiet" in development
    And the new dashboard is open and the list is grouped by status
    Then the header for development says nothing about needs

  Scenario: the keys walk the rows after a control is left without a choice
    Given the new dashboard is open and the list is grouped by status
    When the human opens "Group by" and leaves it without a choice
    And the human presses the key "j"
    Then the row of "One" is selected

  Scenario: a row key on a control that was left chooses nothing in it
    Given the new dashboard is open and the list is grouped by status
    When the human presses the key "j"
    And the human opens "Group by" and leaves it without a choice
    And the human presses the key "n"
    Then the note box of "One" is open
    And the list is grouped by status and ordered by priority

  Scenario: Escape on a control gives the keys back to the list
    Given the new dashboard is open and the list is grouped by status
    When the human opens "Order by" and leaves it without a choice
    And the human presses the key "Escape"
    Then "Order by" does not have the focus
    When the human presses the key "j"
    Then the row of "One" is selected

  Scenario: the keys keep the selection when every group is folded
    Given the new dashboard is open, grouped by status, with a selected row
    When the human folds every group
    And the human presses the key "j"
    Then the same row is still selected
    When the human presses the key "k"
    Then the same row is still selected
    When the human presses the header for development
    Then the same row is still selected
    And the row of "One" is under the header for development

  Scenario: a group header stays on one line in a narrow window
    Given a task "Asked" in development with an open assumption, and a task "Quiet" in development
    And the new dashboard is open and the list is grouped by status
    When the human resizes the window to 400 pixels wide
    Then the header for development is one line high
    And the header for development says "1 needs you"

  Scenario: with no group the list has no header
    Given a task "One" in in-development
    And a task "Two" in in-development
    And a task "Three" in review
    And the new dashboard is open
    Then the list has no header
    When the human groups the list by status
    Then the list has a header for development with the count 2
    When the human groups the list by none
    Then the list has no header

  Scenario: the filters are applied before the groups are built
    Given a task "One" in in-development
    And a task "Two" of type bug in in-development
    And a task "Three" in review
    And the new dashboard is open
    When the human groups the list by status
    And the human opens the Type block
    And the human chooses "only" on "bug" in the Type block
    Then the header for development has the count 1
    And the list has no header for review

  Scenario: a new task joins its group without a reload
    Given the new dashboard is open and the list is grouped by status
    When the human creates a task "Late" in draft
    Then the list has a header for draft with the count 1
    And the row of "Late" is under the header for draft
    And the row of "One" is the same element as before

  Scenario: a task moves between groups without a reload
    Given the new dashboard is open and the list is grouped by status
    When the human moves "Three" to in-development
    Then the row of "Three" is under the header for development
    And the list has no header for review
    And the row of "One" is the same element as before

  Scenario: the group control offers the properties of a task and not its id
    Given the new dashboard is open with a task "One" in new
    Then "Group by" offers "none, stage, status, owner, type, workflow, initiative"

  Scenario: grouping by stage has a header for the done tasks
    Given a task "Built" in in-development
    And a task "Old" in done
    And the new dashboard is open
    When the human groups the list by stage
    Then the list has a header for done with the count 1
    And the header for done is titled "done"
    And the row of "Old" is under the header for done
    And the row of "Built" is under the header for active

  Scenario: a task that waits for a task of another group says so
    Given a task "Base" in new and a task "Next" that waits for "Base"
    And the new dashboard is open, ordered by dependencies, with the marks
    When the human groups the list by status
    Then the row of "Base" is under the header for new
    And the row of "Next" is under the header for draft
    And the row of "Next" has a chip that says it waits for "Base"
    And the row of "Base" has the chip "1 waits for it"
