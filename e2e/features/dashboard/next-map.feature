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

  Scenario: the rows of a chain of three are in the order of the chain
    Given a chain of the tasks "One", "Two" and "Three", each waiting for the one before, the last with the best priority
    And the new dashboard is open
    When the human orders the list by dependencies
    Then the rows of "One", "Two" and "Three" are in that order

  Scenario: the pill of a row follows the category of its status
    Given a task "Active" in in-development
    And a task "Fresh" in new
    And a task "Frozen" in development with an open question "Which port?"
    And a task "Finished" in done
    And a task "Drafted" in draft
    When the human opens the new dashboard
    Then the pill of "Active" is of the category active
    And the pill of "Fresh" is of the category todo
    And the pill of "Frozen" is of the category frozen
    And the pill of "Finished" is of the category done
    And the row of "Finished" is muted
    And the pill of "Drafted" is of the category human

  Scenario: the filter of a label narrows the list and the relations follow
    Given a task "Kept" with the label team set to "a"
    And a task "Hidden" with the label team set to "b" that waits for "Kept"
    And the new dashboard is open, ordered by dependencies, with the marks
    When the human puts the pointer on the row of "Kept"
    Then the row of "Hidden" is highlighted as waiting
    When the human takes the pointer off the list
    And the human chooses "only" on "a" in the block of the label team
    Then the list shows "Kept" and not "Hidden"
    When the human puts the pointer on the row of "Kept"
    Then no row is highlighted

  Scenario: a row that appears above the visible part leaves the selection and the scroll place alone
    Given twenty tasks in draft
    And a task "Picked" in draft
    And the new dashboard is open
    When the human selects the row of "Picked"
    And the human scrolls the list to 120 pixels
    And the human notes the place of the row of "Picked" on the screen
    And the human creates a task "Fresh" with priority 1
    Then the row of "Fresh" is above the row of "Picked"
    And the row of "Picked" is still selected
    And the row of "Picked" is where it was on the screen, and the list is not scrolled

  Scenario: Escape clears the selection when no detail is open
    Given a task "Alone" in draft
    And the new dashboard is open
    When the human selects the row of "Alone"
    And the human presses the key "Escape"
    Then no row is selected

  Scenario: a task that finishes after another says so in its detail
    Given a task "Early" in draft
    And a task "Later" that finishes after "Early"
    And the detail of "Later" is open on the new dashboard
    Then the detail says that the task finishes after "Early"

  Scenario: Enter on a Map card keeps the keyboard on the Map
    Given a task "First" that waits for a task "Second"
    And the detail of "First" is open on its Map tab
    When the human presses Enter on the card of "Second"
    Then the detail shows "Second" on its Map tab
    And the keyboard focus is on the card of "First"

