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
    And the human moves "Three" to development
    Then the header for development has the count 3
    And the list shows no row in development
    And the row of "Three" is the same element as before

  Scenario: the keys skip the rows of a folded group
    Given the new dashboard is open and the list is grouped by status
    When the human creates a task "Zero" in draft
    And the human presses the header for development
    And the human walks down the rows twice
    Then the row of "Three" is selected
