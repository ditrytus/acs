Feature: the detail of the new dashboard has a Map tab with what the task waits for and what waits for it

  Scenario: the Map tab shows what a task waits for and what waits for it
    Given a task "Base", a task "Middle" that waits for "Base" and a task "Top" that waits for "Middle"
    And the detail of "Middle" is open on the new dashboard
    When the human opens the tab "Map"
    Then the column "It waits for" has a card of "Base"
    And the column "Waits for it" has a card of "Top"

  Scenario: a card says that the chain goes on
    Given a task "Base", a task "Middle" that waits for "Base" and a task "Top" that waits for "Middle"
    And the detail of "Top" is open on the new dashboard, on the tab "Map"
    Then the card of "Middle" says that it waits for 1 more

  Scenario: a card says that more wait on the other side
    Given a task "Base", a task "Middle" that waits for "Base" and a task "Top" that waits for "Middle"
    And the detail of "Base" is open on the new dashboard, on the tab "Map"
    Then the card of "Middle" says that 1 more waits for it

  Scenario: a click walks the chain, and Back returns
    Given a task "Base", a task "Middle" that waits for "Base" and a task "Top" that waits for "Middle"
    And the detail of "Top" is open on the new dashboard, on the tab "Map"
    When the human presses the card of "Middle"
    Then the detail of "Middle" is open on the tab "Map"
    When the human goes back
    Then the detail of "Top" is open on the tab "Map"

  Scenario: three steps along a chain and three times Back end at the first task
    Given a chain of the tasks "One", "Two", "Three" and "Four", each waiting for the one before
    And the detail of "Four" is open on the new dashboard, on the tab "Map"
    When the human presses the card of "Three"
    And the human presses the card of "Two"
    And the human presses the card of "One"
    And the human goes back
    And the human goes back
    And the human goes back
    Then the detail of "Four" is open on the tab "Map"

  Scenario: a detail that was closed after a walk does not come back
    Given a task "Base", a task "Middle" that waits for "Base" and a task "Top" that waits for "Middle"
    And the detail of "Top" is open on the new dashboard, on the tab "Map"
    When the human presses the card of "Middle"
    And the human presses the card of "Base"
    And the human closes the detail with Escape
    Then the detail is closed
    When the human goes back
    Then the browser has left the dashboard

  Scenario: a walk from a detail opened by its address, then closed, shows the list
    Given a task "Base", a task "Middle" that waits for "Base" and a task "Top" that waits for "Middle"
    And the human opened the address of the detail of "Top" directly
    When the human opens the tab "Map"
    And the human presses the card of "Middle"
    And the human closes the detail with Escape
    Then the detail is closed
    When the human goes back
    Then the browser has left the dashboard

  Scenario: a close after a reload in the middle of a walk keeps the detail closed
    Given a task "Base", a task "Middle" that waits for "Base" and a task "Top" that waits for "Middle"
    And the human opened the address of the detail of "Top" directly
    When the human opens the tab "Map"
    And the human presses the card of "Middle"
    And the human presses the card of "Base"
    And the human reloads the page
    And the human closes the detail with Escape
    Then the address names no task
    And the detail is closed

  Scenario: an empty column says so
    Given a task "Alone"
    And the detail of "Alone" is open on the new dashboard, on the tab "Map"
    Then the column "It waits for" says that the task waits for nothing
    And the column "Waits for it" says that nothing waits for the task

  Scenario: the row chip opens the Map tab
    Given a task "Base" and a task "Next" that waits for "Base"
    And the new dashboard is open, ordered by dependencies, with the marks
    When the human presses the chip "1 waits for it" on the row of "Base"
    Then the detail of "Base" is open on the tab "Map"

  Scenario: a second row chip opens the Map tab while a detail is open
    Given a task "Base", a task "Middle" that waits for "Base" and a task "Top" that waits for "Middle"
    And the new dashboard is open, ordered by dependencies, with the marks
    When the human presses the chip "1 waits for it" on the row of "Base"
    And the human presses the chip "1 waits for it" on the row of "Middle"
    Then the detail of "Middle" is open on the tab "Map"

  Scenario: a blocker that is done is dimmed
    Given a done task "Base" and a task "Next" that waits for "Base"
    And the detail of "Next" is open on the new dashboard, on the tab "Map"
    Then the card of "Base" is dimmed and says that it is done

  Scenario: the map follows the board
    Given a task "Alone"
    And the detail of "Alone" is open on the new dashboard, on the tab "Map"
    When the human creates a task "Late" that waits for "Alone"
    Then the column "Waits for it" has a card of "Late"
    When the task "Late" is dropped
    Then the card of "Late" is dimmed and says that it is dropped

  Scenario: Enter on a Map card keeps the keyboard on the Map
    Given a task "First" that waits for a task "Second"
    And the detail of "First" is open on its Map tab
    When the human presses Enter on the card of "Second"
    Then the detail shows "Second" on its Map tab
    And the keyboard focus is on the card of "First"

