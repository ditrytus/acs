Feature: the search of the new dashboard

  Scenario: the search narrows the list by a phrase
    Given a task "Export the report" and a task "Import the data"
    And the new dashboard is open
    When the human types "export" in the search
    Then the list shows the row of "Export the report" and not the row of "Import the data"

  Scenario: the search finds a task by its number
    Given a task "Export the report"
    And the new dashboard is open
    When the human types the number of "Export the report" in the search
    Then the first row of the list is "Export the report"

  Scenario: the search says how many tasks match outside the view
    Given a task "Export the report" in development and a done task "Export the logs"
    And the new dashboard is open with the done tasks hidden
    When the human types "export" in the search
    Then the list shows the row of "Export the report" and not the row of "Export the logs"
    And the page says that 1 more task matches outside the view

  Scenario: one click searches every task
    Given a task "Export the report" in development and a done task "Export the logs"
    And the new dashboard is open with the done tasks hidden, and "export" in the search
    When the human presses "Search every task"
    Then the list shows the rows of "Export the report" and "Export the logs"
    And the left column shows that the filters are aside

  Scenario: a view that the human opens ends the search of every task
    Given a task "Export the report" in development and a done task "Export the logs"
    And the new dashboard is open with the done tasks hidden, and every task searched for "export"
    When the human presses the key "1"
    Then the page says that 2 more tasks match outside the view
    And the left column does not show that the filters are aside

  Scenario: the slash key puts the cursor in the search
    Given the new dashboard is open
    When the human presses the key "/"
    Then the cursor is in the search

  Scenario: an empty search puts the view back
    Given a task "Export the report" in development and a done task "Export the logs"
    And the new dashboard is open with the done tasks hidden, and every task searched for "export"
    When the human empties the search
    Then the list shows the row of "Export the report" and not the row of "Export the logs"

  Scenario: a search that nothing matches says so
    Given a task "Export the report"
    And the new dashboard is open
    When the human types "nowhere" in the search
    Then the list says that no task matches "nowhere"

  Scenario: Enter in the search opens the detail of the first row
    Given a task "Export the report" and a task "Import the data"
    And the new dashboard is open
    When the human types "import" in the search
    And the human presses the key "Enter"
    Then the detail of "Import the data" is open

  Scenario: Escape in the search empties it and gives the keys back to the list
    Given a task "Export the report" and a task "Import the data"
    And the new dashboard is open
    When the human types "export" in the search
    And the human presses the key "Escape"
    And the human presses the key "j"
    Then the search is empty
    And one row of the list is selected

  Scenario: the keys of the rows do nothing in the search
    Given a task "Export the report"
    And the new dashboard is open with the row of "Export the report" selected
    When the human presses the key "/"
    And the human presses the key "n"
    Then no box is open
    And the search holds "n"

  Scenario Outline: the search leaves the item of the hidden roles whole
    Given a project with nine roles
    And the new dashboard is open in a window <width> pixels wide
    Then the item "+5 roles" of the roles shows whole

    Examples:
      | width |
      | 320   |
      | 360   |
      | 421   |
      | 440   |
      | 480   |
      | 481   |
      | 600   |

  Scenario: a narrow window gives the search room while the cursor is in it
    Given a project with nine roles
    And the new dashboard is open in a window 360 pixels wide
    When the human presses the key "/"
    Then the search has room for a phrase
    When the human presses the key "Escape"
    Then the item "+5 roles" of the roles shows whole

  Scenario: a window of middle width gives the search room while the cursor is in it
    Given a project with nine roles
    And the new dashboard is open in a window 700 pixels wide
    When the human presses the key "/"
    Then the search has room for a phrase
    And the item "+5 roles" of the roles shows whole
