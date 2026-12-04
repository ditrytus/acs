Feature: the saved views of the new dashboard

  Scenario: the left column starts with two views
    Given a task "Asked" in development with an open question "Which port?"
    And a task "Quiet" in development
    When the human opens the new dashboard
    Then the left column has the view "Needs you" with the count 1
    And the left column has the view "All tasks" with the count 2

  Scenario: a view shows its tasks
    Given a task "Asked" in development with an open question "Which port?"
    And a task "Quiet" in development
    And the new dashboard is open
    When the human opens the view "Needs you"
    Then the list shows the row of "Asked" and not the row of "Quiet"
    And the top of the list names the view "Needs you" with the count 1

  Scenario: a changed view says so and can be saved as a new one
    Given the new dashboard is open on the view "All tasks"
    When the human hides the status development in the filters
    Then the view "All tasks" shows that it is changed
    When the human saves the state as a new view "No development"
    Then the left column has the view "No development"
    And the view "All tasks" does not show that it is changed
    And the view "No development" does not show that it is changed

  Scenario: only Reset puts the saved state back on the open view
    Given the new dashboard is open on the view "All tasks", with the status development hidden
    When the human clicks the view "All tasks"
    And the human presses the key "2"
    Then the view "All tasks" shows that it is changed
    And the list shows no task in development
    When the human double clicks the name of the view "All tasks"
    And the human presses the key "Escape"
    Then the view "All tasks" shows that it is changed
    And the list shows no task in development

  Scenario: Save writes the state to the open view
    Given the new dashboard is open with a saved view "Mine"
    When the human groups the list by status
    And the human saves the view
    Then the view "Mine" does not show that it is changed
    When the human opens the view "All tasks"
    And the human opens the view "Mine"
    Then the list is grouped by status and ordered by priority
    And the view "Mine" does not show that it is changed

  Scenario: reset puts the saved view back
    Given the new dashboard is open on the view "All tasks", with the status development hidden
    When the human resets the view
    Then the list shows the tasks in development

  Scenario: the view "Needs you" is locked
    Given the new dashboard is open on the view "Needs you"
    When the human hides the status development in the filters
    Then the view offers "Save as new" and "Reset"
    And the view offers no "Save"
    And the view "Needs you" has a lock and no menu
    When the human double clicks the name of the view "Needs you"
    Then no box for a name is open

  Scenario: a view is renamed
    Given the new dashboard is open with a saved view "Mine"
    When the human renames the view "Mine" to "Review queue"
    Then the left column has the view "Review queue" and no view "Mine"

  Scenario: a double click renames the view under a changed one
    Given the new dashboard is open with the saved views "First" and "Second"
    And the human opens the view "All tasks"
    And the human groups the list by status
    When the human double clicks the name of the view "First"
    Then the box for a name holds "First"
    When the human presses the key "Escape"
    Then the view "First" is open

  Scenario: only a double click on the name renames a view
    Given the new dashboard is open with a saved view "Mine"
    When the human double clicks the count of the view "Mine"
    Then no box for a name is open

  Scenario: a click below an open menu is not lost
    Given the new dashboard is open on the view "All tasks"
    When the human opens the menu of the view "All tasks"
    And the human hides the status development in the filters
    Then the list shows no task in development
    And no menu of a view is open

  Scenario: a click that leaves the box for a name is not lost
    Given the new dashboard is open on the view "All tasks", with the status development hidden
    When the human types "Mine" as a new view and does not press Enter
    And the human shows the status development in the filters
    Then the left column has the view "Mine"
    And the list shows the tasks in development

  Scenario: a click on a row that leaves the box for a name selects the row
    Given the new dashboard is open on a changed view, with a task "First" in the list
    When the human types "Mine" as a new view and does not press Enter
    And the human clicks the row of "First"
    Then the left column has the view "Mine"
    And "First" is selected

  Scenario: a release that the page does not get does not hold the views
    Given the new dashboard is open on the view "All tasks", with the status development hidden
    When the human types "Mine" as a new view and does not press Enter
    And the human presses outside the box and the page does not get the release
    And the human moves the pointer
    Then the left column has the view "Mine"

  Scenario: leaving the window with the button down does not hold the views
    Given the new dashboard is open on the view "All tasks", with the status development hidden
    When the human types "Mine" as a new view and does not press Enter
    And the human presses outside the box and leaves the window before the release
    Then the left column has the view "Mine"

  Scenario: Escape drops the new name of a view
    Given the new dashboard is open with a saved view "Mine"
    When the human types "Other" as the name of the view "Mine" and presses Escape
    Then the left column has the view "Mine" and no view "Other"
    And no box for a name is open

  Scenario: a view is removed from its menu
    Given the new dashboard is open with a saved view "Mine", which is open
    When the human removes the view "Mine" in its menu
    Then the left column has no view "Mine"
    And the view "Needs you" is open

  Scenario: a number key opens a view
    Given the new dashboard is open on the view "All tasks"
    When the human presses the key "1"
    Then the view "Needs you" is open

  Scenario: the views survive a reload
    Given the new dashboard is open with a saved view "Mine", which is open
    When the human reloads the page
    Then the view "Mine" is open

  Scenario: a saved view puts back its filters, group and order
    Given the new dashboard is open on the view "All tasks"
    When the human hides the status development in the filters
    And the human groups the list by status
    And the human orders the list by number
    And the human saves the state as a new view "Mine"
    And the human opens the view "All tasks"
    Then the list is grouped by none and ordered by priority
    And the list shows the tasks in development
    When the human opens the view "Mine"
    Then the list is grouped by status and ordered by number
    And the list shows no task in development
    And the view "Mine" does not show that it is changed

  Scenario: the count of a view follows the board
    Given a task "Quiet" in development
    And the new dashboard is open
    When a question is asked on "Quiet"
    Then the left column has the view "Needs you" with the count 1
    And the count of the view "Needs you" is orange

  Scenario: a browser that refuses its storage still has its views
    Given a task "Asked" in development with an open question "Which port?"
    And a task "Quiet" in development
    And a browser that refuses its storage
    And the new dashboard is open
    When the human opens the view "Needs you"
    Then the list shows the row of "Asked" and not the row of "Quiet"
