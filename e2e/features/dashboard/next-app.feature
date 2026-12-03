Feature: the new dashboard as an installed app

  Scenario: the app's badge has the count of what needs the human
    Given a task "Asked" in development with an open question "Which port?"
    And a task "Quiet" in development
    When the human opens the new dashboard
    Then the page sets the app's badge to 1

  Scenario: the badge follows the board
    Given a task "Asked" in development with an open question "Which port?"
    And the new dashboard is open
    When the human answers the question of "Asked"
    Then the page clears the app's badge

  Scenario: the badge does not follow the filters
    Given a task "Asked" in development with an open question "Which port?"
    And the new dashboard is open
    When the human unticks "awaiting-decision" in the Status block
    Then the list shows 0 rows
    And the app's badge is still 1

  Scenario: the badge keeps its count while the board does not answer
    Given a task "Asked" in development with an open question "Which port?"
    And the new dashboard is open
    When the dashboard stops
    Then the new page says that its connection is lost
    And the app's badge is still 1

  Scenario: a browser with no badge call gets no error
    Given a task "Asked" in development with an open question "Which port?"
    And a browser with no badge
    When the human opens the new dashboard
    Then the title of the page starts with "(1)"
    And the page has had no error

  Scenario: the title carries the count
    Given a task "Asked" in development with an open question "Which port?"
    When the human opens the new dashboard
    Then the title of the page starts with "(1)"
    And the title of the page then names the project

  Scenario: the page can be installed
    When the human opens the new dashboard
    Then the page's manifest has a name, a start address, a window of its own and icons
