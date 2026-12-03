Feature: the new dashboard opens a task's detail beside the list

  Scenario: a task opens beside the list, and the list stays
    Given tasks "First" and "Second" in proposed
    And "First" has a "For the human" text
    And the new dashboard is open
    When the human opens the detail of "First"
    Then the detail shows "First" with its status and its "For the human" text
    And the list still shows the rows of "First" and "Second"

  Scenario: the text for agents is closed until the human opens it
    Given a task "First" in new whose body has a section for the human and a section "Acceptance criteria"
    And the new dashboard is open
    When the human opens the detail of "First"
    Then the detail does not show the section "Acceptance criteria"
    When the human opens "Written for agents"
    Then the detail shows the section "Acceptance criteria"

  Scenario: a "For the human" section with a heading is shown open
    Given a task "First" in new whose body starts with the heading "For the human" and has a section "Acceptance criteria"
    And the new dashboard is open
    When the human opens the detail of "First"
    Then the detail shows the "For the human" text
    And the detail does not show the section "Acceptance criteria"

  Scenario: a move from the detail moves the task
    Given a task "First" in proposed
    And the new dashboard is open
    When the human opens the detail of "First"
    And the human presses the move "accept-proposal" in the detail
    And the human types "go" and sends
    Then acs show says the task is in new with the note "go"
    And the detail shows the status new

  Scenario: the detail keeps its place when the task changes
    Given a task "First" in new with a long body
    And the new dashboard is open
    And the human opens the detail of "First" and scrolls it down
    When a note is added to "First"
    Then the detail has not scrolled
    And the head of the detail is still in view

  Scenario: a minute writes only the ages of the detail
    Given a task "First" whose developer session gave a sign of life just now
    And the new dashboard is open
    And the human opens the detail of "First"
    When a minute passes under the open detail
    Then nothing of the detail but its ages was redrawn

  Scenario: the width is the human's, and a reload keeps it
    Given a task "First" in new
    And the new dashboard is open
    And the human opens the detail of "First"
    When the human drags the edge of the detail to make it wider
    And the human reloads the page
    Then the detail of "First" is open with the width the human chose

  Scenario: a session's window is asked for from the detail
    Given a task "First" whose developer session waits in its window, with a window the server can show
    And the new dashboard is open
    When the human opens the detail of "First"
    And the human presses the window button of the developer's session in the detail
    Then the page asked the server to show the developer's window of "First"

  Scenario: the keys open and close the detail, and the selection stays
    Given tasks "First" and "Second" in new
    And the new dashboard is open
    When the human selects the row of "First"
    And the human presses Enter
    Then the detail shows "First"
    When the human presses Escape
    Then no detail is open
    And the row of "First" is still selected
    When the human opens the detail of "Second"
    And the human closes the detail with its button
    Then no detail is open

  Scenario: a file link is opened by the server
    Given a task "First" in new with a file link "design"
    And the new dashboard is open
    When the human opens the detail of "First"
    And the human presses the link "design" in the detail
    Then the page asked the server to open the link "design" of "First"

  Scenario: a task that is not on the board closes the detail with one line
    Given a task "First" in new
    And the new dashboard is open
    When the human opens the address of the detail of a task that is not there
    Then the page says that the task is not on the board
    And no detail is open

  Scenario: the head of a done task shows the session that its row shows
    Given a task "First" that is done while its developer session still waits in its window
    And the new dashboard is open
    When the human opens the detail of "First"
    Then the head of the detail shows the developer's session

  Scenario: a move looks the same in the detail and on the row
    Given a task "First" in proposed
    And the new dashboard is open
    When the human opens the detail of "First"
    Then the move "accept-proposal" looks the same in the detail and on the row of "First"

  Scenario: a task that the page cannot read is said so
    Given a task "First" in new
    And the server cannot answer for one task
    And the new dashboard is open
    When the human opens the detail of "First"
    Then the detail says that the page could not read the task

  Scenario: a narrow window keeps the close button of the detail in view
    Given a task "First" in new
    And the new dashboard is open
    And the human opens the detail of "First"
    When the human resizes the window to 400 pixels wide
    Then the close button of the detail is in view

  Scenario: the human opens a task's working folder in the file manager
    Given a task "First" in development with a working folder
    And the new dashboard is open
    And the human opens the detail of "First"
    When the human chooses "Open in Finder" beside the working folder
    Then the server opened that folder with the system's opener

  Scenario: the human opens a task's working folder in a terminal
    Given a task "First" in development with a working folder, on a project that runs on a fake cmux
    And the new dashboard is open
    And the human opens the detail of "First"
    When the human chooses "Open in terminal" beside the working folder
    Then the backend opened a terminal at that folder
    And the board has no new event and no new session

  Scenario: a task with no working folder offers neither action
    Given a task "First" in new
    And the new dashboard is open
    When the human opens the detail of "First"
    Then the detail shows no action to open a folder

  Scenario: a working folder that is gone is refused in words
    Given a task "First" in development whose working folder was removed
    And the new dashboard is open
    When the human chooses "Open in Finder" from the menu of the row of "First"
    Then the page says that the folder does not exist, with its path
