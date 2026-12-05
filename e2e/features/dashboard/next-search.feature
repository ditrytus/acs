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

  Scenario Outline: the search leaves the item of the hidden roles all its words
    Given a project with nine roles
    And the new dashboard is open in a window <width> pixels wide
    Then the item "+5 roles" of the roles shows all its words
    And nothing in the header covers another item
    When the human presses the search with the pointer
    Then the cursor is in the search

    Examples:
      | width |
      | 430   |
      | 481   |
      | 560   |
      | 700   |

  Scenario Outline: a header with no room gives the search its room while the cursor is in it
    Given a project with nine roles
    And the new dashboard is open in a window <width> pixels wide
    When the human presses the key "/"
    Then the search has room for a phrase
    And nothing in the header covers another item
    When the human presses the key "Escape"
    Then the item "+5 roles" of the roles shows all its words

    Examples:
      | width |
      | 430   |
      | 560   |
      | 700   |

  Scenario: a search with a text keeps its room after the cursor leaves it
    Given a project with nine roles
    And the new dashboard is open in a window 560 pixels wide
    When the human presses the key "/"
    And the human types "export" in the search
    And the human presses the key "Tab"
    Then the search has room for a phrase

  Scenario: a narrow window leaves the state of a silent board in sight beside the search
    Given a project with nine roles
    And the new dashboard is open in a window 430 pixels wide
    When the dashboard stops answering
    And the human presses the key "/"
    Then nothing in the header covers another item

  @slow
  Scenario Outline: a restart that waits leaves the header whole and the search in reach
    Given a project with nine roles
    And a dashboard that waits to restart for eight moves
    When the window of the dashboard is <width> pixels wide
    Then the item "+5 roles" of the roles shows all its words
    And nothing in the header covers another item
    When the human presses the search with the pointer
    Then the cursor is in the search
    And nothing in the header covers another item

    Examples:
      | width |
      | 430   |
      | 500   |
      | 700   |
      | 860   |

  Scenario: the narrowest window holds a long project name beside the search
    Given a project with a name of 60 letters and nine roles
    And the new dashboard is open in a window 430 pixels wide
    Then nothing in the header covers another item
    When the human presses the search with the pointer
    Then the cursor is in the search
    And nothing in the header covers another item

  Scenario: the narrowest window offers the search of every task
    Given a task "Export the report" in development and a done task "Export the logs"
    And the new dashboard is open with the done tasks hidden, and "export" in the search
    When the window of the dashboard is 430 pixels wide
    And the human presses "Search every task"
    Then the list shows the rows of "Export the report" and "Export the logs"
    And nothing in the header covers another item

  Scenario: a search over a detail of the whole width gives the list back
    Given a task "Import the data"
    And the new dashboard is open in a window 500 pixels wide with the detail of "Export the report" open
    When the human presses the key "/"
    And the human types "import" in the search
    Then the list shows the row of "Import the data" and not the row of "Export the report"
    And the cursor is in the search

  Scenario: Escape in an empty search leaves a detail of the whole width open
    Given the new dashboard is open in a window 500 pixels wide with the detail of "Export the report" open
    When the human presses the key "/"
    And the human presses the key "Escape"
    Then the detail of "Export the report" is open
