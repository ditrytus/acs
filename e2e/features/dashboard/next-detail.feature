Feature: the new dashboard opens a task's detail beside the list

  Scenario: a task opens beside the list, and the list stays
    Given tasks "First" and "Second" in proposed
    And "First" has a "For the human" text
    And the new dashboard is open
    When the human opens the detail of "First"
    Then the detail shows "First" with its status and its "For the human" text
    And the list still shows the rows of "First" and "Second"

  Scenario: a task's session that was resumed shows its state
    Given a task "First" in in-development whose developer session was resumed by acs
    And the developer waits for the human
    When the human opens the task
    Then the developer's line says that it waits, not that it starts
    And acs show gives the developer one session, which waits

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

  Scenario: the head of a done task says what its row says
    Given a task "First" that is done while its developer session still waits in its window
    And the new dashboard is open
    When the human opens the detail of "First"
    Then the session cell of "First" is empty
    And the head of the detail shows no owner

  Scenario: the head of the detail says what the row's cell says
    Given a task "First" in review with a live session of the developer
    And the new dashboard is open
    When the human opens the detail of "First"
    Then the head of the detail says "you" where the row's cell says it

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

  Scenario: in a narrow window the detail takes the whole width
    Given a task "First" in new
    And the new dashboard is open in a window 500 pixels wide
    When the human opens the detail of "First"
    Then the detail is as wide as the window
    And the list is not shown
    And the handle of the detail's width is not shown

  Scenario: a wider left column leaves the detail no room, and the detail takes the whole width
    Given a task "First" in new
    And the new dashboard is open in a window 880 pixels wide
    And the human opens the detail of "First"
    When the human drags the edge of the left column to make it wider
    Then the detail is as wide as the window
    And the list is not shown

  Scenario: closing the detail in a narrow window gives the list back
    Given the new dashboard is open in a window 500 pixels wide with the detail of "First" open
    When the human closes the detail with its button
    Then the list is shown and the row of "First" is selected

  Scenario: Back in a narrow window gives the list back at its scroll place
    Given many tasks in new and a task "Built" in development
    And the new dashboard is open in a window 500 pixels wide
    And the human scrolls the list and selects a row
    When the human opens the detail of the selected task
    And the human presses the key "j"
    And the human goes back in the browser
    Then the detail is closed
    And the list has the same filter, the same place and the same selected row

  Scenario: a wide window keeps the list beside the detail
    Given a task "First" in new
    And the new dashboard is open in a window 1280 pixels wide
    When the human opens the detail of "First"
    Then the list and the detail are side by side

  Scenario: a window with room only without the left column
    Given the new dashboard is open in a window 700 pixels wide with the detail of "First" open
    And the detail is as wide as the window
    When the human presses the key for the left column
    Then the list and the detail are side by side

  Scenario: a window that shrinks switches with the task open
    Given the new dashboard is open in a window 1280 pixels wide with the detail of "First" open
    When the human resizes the window to 500 pixels wide
    Then the detail is as wide as the window and still shows "First"
    When the human resizes the window to 1280 pixels wide
    Then the list and the detail are side by side

  Scenario: every tab of the detail is in reach in the narrowest window
    Given the new dashboard is open in a window 430 pixels wide with the detail of "First" open
    Then every tab of the detail is whole inside the window
    When the human opens the tab "Map"
    Then the detail shows the map of "First"

  Scenario: the tabs of the detail go to a second line when one line has no room
    Given the new dashboard is open in a window 1280 pixels wide with the detail of "First" open
    When the human resizes the window to 240 pixels wide
    Then the tabs of the detail are on more than one line
    And every tab of the detail is whole inside the window

  Scenario: 824 pixels are the room for the column, the list and the detail
    Given the new dashboard is open in a window 824 pixels wide with the detail of "First" open
    Then the list and the detail are side by side
    When the human resizes the window to 823 pixels wide
    Then the detail is as wide as the window

  Scenario: with the left column closed, 600 pixels are the room
    Given the new dashboard is open in a window 1280 pixels wide with the detail of "First" open
    And the human presses the key for the left column
    When the human resizes the window to 600 pixels wide
    Then the list and the detail are side by side
    When the human resizes the window to 599 pixels wide
    Then the detail is as wide as the window

  Scenario: the find key does not open the column when the detail would then cover the list
    Given the new dashboard is open in a window 700 pixels wide with the detail of "First" open
    And the human presses the key for the left column
    And the list and the detail are side by side
    When the human presses the key of the box over the blocks
    Then the list and the detail are side by side

  Scenario: a number key opens no view while the detail covers the list
    Given the new dashboard is open in a window 500 pixels wide with the detail of "First" open
    When the human presses the key "1"
    And the human closes the detail with its button
    Then the list shows the row of "First"

  Scenario: the banner stays in sight with a detail of the whole width
    Given the new dashboard is open in a window 500 pixels wide with the detail of "First" open
    When the dashboard stops answering
    Then a banner says from when the picture is
    And the banner is in sight above the detail

  Scenario: a box of a row goes when the detail covers the list
    Given the new dashboard is open in a window 1280 pixels wide with the detail of "First" open
    And the human presses the key for a note
    When the human resizes the window to 500 pixels wide
    Then no box is open

  Scenario: a box that the detail opened stays in a narrow window
    Given the new dashboard is open in a window 1280 pixels wide with the detail of "First" open
    And the human presses the note button of the detail
    When the human resizes the window to 500 pixels wide
    Then the box of a note is open

  Scenario: the emoji picker of a view goes with the column
    Given a task "First" in new
    And the new dashboard is open with the emoji picker of a view open
    And the human opens the address of the detail of "First"
    When the human resizes the window to 500 pixels wide
    Then the emoji picker is not shown

  Scenario: the head of the detail shows the type of the task
    Given a task "First" of the type design
    And the new dashboard is open
    When the human opens the detail of "First"
    Then the head shows the type "design" between the id and the status
    And the tooltip of the type names the type "design" and the workflow "delivery"

  Scenario: the type does not push the status out of a narrow panel
    Given a task "First" of the type investigation
    And the new dashboard is open
    When the human opens the detail of "First" in the narrowest panel
    Then the head shows the type "investigation" between the id and the status
    And the head shows the whole id and the whole status

  Scenario: a long type is cut, and the id and the status stay whole
    Given a task "First" of the type investigation-of-a-production-incident-and-its-causes
    And the new dashboard is open
    When the human opens the detail of "First" in the narrowest panel
    Then the head shows the whole id and the whole status
    And the type of the head is cut short

  Scenario: Back closes the detail and keeps the list
    Given many tasks in new and a task "Built" in development
    And the new dashboard is open
    And the human chooses "only" on "new" in the Status block
    And the human scrolls the list and selects a row
    When the human opens the detail of the selected task
    And the human goes back in the browser
    Then the detail is closed
    And the list has the same filter, the same place and the same selected row

  Scenario: Back does not walk through the tasks that were looked at
    Given tasks "First" and "Second" in new
    And a task "Third" in new
    And the new dashboard is open
    And the human opens the detail of "First"
    When the human opens the detail of "Second"
    And the human opens the detail of "Third"
    And the human goes back in the browser
    Then the detail is closed

  Scenario: Back after a task link in the detail closes the detail
    Given a task "Second" in new
    And a task "First" in new whose text for the human names "Second"
    And the new dashboard is open
    When the human selects the row of "First"
    And the human presses Enter
    And the human follows the link to "Second" in the text of the detail
    Then the detail shows "Second"
    When the human goes back in the browser
    Then the detail is closed

  Scenario: a detail that was closed does not come back
    Given a task "First" in new
    And the new dashboard is open
    And the human opens the detail of "First"
    And the human presses Escape
    And no detail is open
    When the human goes back in the browser
    Then the browser has left the dashboard

  Scenario: a detail that was closed with its button does not come back
    Given a task "First" in new
    And the new dashboard is open
    And the human opens the detail of "First"
    And the human closes the detail with its button
    And no detail is open
    When the human goes back in the browser
    Then the browser has left the dashboard

  Scenario: Forward opens the task again
    Given a task "First" in new
    And the new dashboard is open
    And the human opens the detail of "First"
    And the human goes back in the browser
    And the detail is closed
    When the human goes forward in the browser
    Then the detail shows "First"

  Scenario: Back from an address that opens a detail goes where the browser came from
    Given a task "First" in new
    And the human opened the address of the detail of "First" directly
    When the human goes back in the browser
    Then the browser has left the dashboard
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

  Scenario: a table in a task body renders as a table
    Given a task "First" whose body has a table of two columns and two rows
    And the new dashboard is open
    When the human opens the detail of "First"
    Then the body shows a table with two columns and two rows

  Scenario: a wide table scrolls inside its box
    Given a task "First" whose body has a table wider than the detail panel
    And the new dashboard is open
    When the human opens the detail of "First"
    Then the detail panel does not scroll sideways, and the table does

  Scenario: a table in a note renders as a table
    Given a task "First" with a note that has a table
    When the human opens the detail of "First" on its Notes tab
    Then the note shows a table

  Scenario: raw HTML in a body is still shown as text
    Given a task "First" whose body has a script tag
    And the new dashboard is open
    When the human opens the detail of "First"
    Then the body shows the tag as text, and no script of the body runs

  Scenario: a task id in a body is still a link
    Given tasks "First" and "Second", and the body of "First" names the id of "Second"
    And the new dashboard is open
    When the human opens the detail of "First"
    Then the id of "Second" in the body is a link to "Second"

  Scenario: a table row with more cells than its header loses no text
    Given a task "First" whose body has a table row with one cell more than the header
    And the new dashboard is open
    When the human opens the detail of "First"
    Then the body shows the text of that cell

  Scenario: a command with a bar in a table cell reads whole
    Given a task "First" whose body has a table cell with a command that has a bar in it
    And the new dashboard is open
    When the human opens the detail of "First"
    Then the body shows the whole command

  Scenario: a well-formed table keeps its columns
    Given a task "First" whose body has a table of two columns and two rows
    And the new dashboard is open
    When the human opens the detail of "First"
    Then the body shows a table with two columns and two rows

  Scenario: a command with a bar reads whole in a padded table row
    Given a task "First" whose body has a table row with a padded first cell and a command that has a bar
    And the new dashboard is open
    When the human opens the detail of "First"
    Then the body shows the whole command

  Scenario: the detail shows the head, the body and the history
    Given a task "Shown" with an emoji whose body has a text for the human, a heading "Details", a list of two items, inline code, bold text and a fenced code block
    And the new dashboard is open
    When the human opens the detail of "Shown"
    Then the head shows the emoji of "Shown" before its id, above its title
    And the text for the human is shown before the text for agents
    And the body shows the heading "Details", the list, the inline code, the bold text and the code block
    And the History tab lists the creation of the task by human

  Scenario: a session name in a history line is not a task link
    Given a task "Named" in in-development whose session acs spawned
    And the new dashboard is open
    When the human opens the detail of "Named" on its History tab
    And the human turns on "sessions, checks and actions"
    Then the history line of the spawn shows the session name as one piece of text, with no link

  Scenario: two task ids joined by a slash both link
    Given tasks "First" and "Second" in new
    And the human notes the ids of "First" and "Second" joined by a slash on "First"
    And the new dashboard is open
    When the human opens the detail of "First" on its History tab
    Then the history line of the note links "First" and "Second"

  Scenario: a URL in a body is a link that opens in a new tab
    Given a task "Linky" whose body names the URL "https://example.com/doc" and a link "the spec" to "https://example.com/spec"
    And the new dashboard is open
    When the human opens the detail of "Linky"
    Then the text for the human has a link to "https://example.com/doc" that opens in a new tab
    And the text for the human has a link named "the spec" to "https://example.com/spec" that opens in a new tab

  Scenario: the moves show as buttons in the profile's order
    Given a task "Movable" in draft
    And the detail of "Movable" is open on the new dashboard
    Then the detail offers the moves "release", "park" and "drop-draft" in that order
    And the status card offers the moves "release", "park" and "drop-draft" in that order

  Scenario: a move that freezes or drops a task needs a note too
    Given tasks "Park me" and "Drop me" in draft
    And the detail of "Park me" is open on the new dashboard
    When the human presses the move "park" on the status card with an empty box
    Then the card says that this move needs a note
    And the task "Park me" is still in draft
    When the human opens the detail of "Drop me"
    And the human presses the move "drop-draft" on the status card with an empty box
    Then the card says that this move needs a note
    And the task "Drop me" is still in draft

  Scenario: a move with an optional note sends on the click
    Given a task "Quick" in draft
    And the detail of "Quick" is open on the new dashboard
    When the human presses the move "release" on the status card with an empty box
    Then the status card of "Quick" is gone, and the task is in new

  Scenario: a move from the status card is recorded as the actor human
    Given a task "Actor" in draft
    And the detail of "Actor" is open on the new dashboard
    When the human presses the move "release" on the status card with an empty box
    Then acs show lists the move of "Actor" as done by human

  Scenario: an answer and a note written in the detail are recorded as the actor human
    Given a task "Actor" in development with an open question "Which port?"
    And the detail of "Actor" is open on the new dashboard
    When the human writes "8080" in the box of the question and presses "Answer"
    And the human writes the note "fine" in the detail
    Then acs show lists the answer and the note of "Actor" as done by human

  Scenario: an answer typed for one question stays out of the other question's box
    Given a task "First" in development with an open question "Which port?"
    And a task "Second" in development with an open question "Which colour?"
    And the detail of "First" is open on the new dashboard
    And the human has written "blue" in the box of the question
    When the human opens the detail of "Second"
    Then the box of the question is empty
    When the human opens the detail of "First"
    Then the box of the question has "blue"

  Scenario: an answer sent for one question does not reach the other
    Given a task "First" in development with an open question "Which port?"
    And a task "Second" in development with an open question "Which colour?"
    And the detail of "First" is open on the new dashboard
    When the human writes "blue" in the box of the question and presses "Answer"
    Then the board holds the answer "blue" on "First"
    And "Second" still waits for its answer

  Scenario: a note typed for one task does not follow the selection
    Given tasks "First" and "Second" in new
    And the new dashboard is open
    And the human typed "wait" in the note box of "First"
    When the human opens the detail of "Second"
    Then the note box of the open detail is empty
    And the note box of "First" holds "wait" when its detail is opened again

  Scenario: a sent move takes its own note and no other
    Given tasks "First" and "Second" in proposed
    And the detail of "First" is open on the new dashboard
    And the human has written "wrong scope" in the box of the status card
    When the human goes to the address of the detail of "Second"
    And the human writes "too large" in the box of the status card and presses the move "send-back-proposal"
    Then acs show says the task is in draft with the note "too large"
    When the human goes to the address of the detail of "First"
    Then the box of the status card has "wrong scope"

  Scenario: an unsent answer does not reach the next question of the same task
    Given a task "First" in development with an open question "Which port?"
    And the detail of "First" is open on the new dashboard
    And the human has written "blue" in the box of the question
    When the question of "First" is answered from the command line
    And "First" asks the human the question "Which colour?"
    Then the detail shows the question "Which colour?" with an empty box that has no focus

  Scenario: an answer that the board took leaves no card and no refusal
    Given a task "First" in development with an open question "Which port?"
    And the detail of "First" is open on the new dashboard
    And the reply to the next answer is held back after the board took the answer
    When the human writes "blue" in the box of the question and presses "Answer"
    And the board holds the answer "blue" on "First"
    And the held reply arrives
    Then the detail has no card for the question
    And the detail shows no refusal

  Scenario: a question asked during a slow read of the board gets its own answer box
    Given tasks "First" and "Other" in in-development
    And the detail of "First" is open on the new dashboard
    And the replies to the list of tasks are held back after a note on "Other"
    When "First" asks the human the question "Which port?"
    And the held replies arrive
    And the human has written "blue" in the box of the question
    And one more note is written on "Other" and shows on its row
    Then the box of the question has "blue"
    And the box is the same element as before, and still has the focus
    And the detail shows no refusal

  Scenario: a rejection needs a note before it sends
    Given a task "Assumed" in development with an open assumption "Port 8080"
    And the detail of "Assumed" is open on the new dashboard
    When the human presses "Object with this text" on the card of the assumption
    Then the card of the assumption says that an objection needs a text
    And the task's history has no rejection
    When the human writes "It is taken" in the box of the assumption and presses "Object with this text"
    Then the task's history says that the human rejected the assumption with the note "It is taken"

  Scenario: a withdrawn assumption leaves the cards and the row and shows its reason in the Notes tab
    Given a task "First" in development with an open assumption "Port 8080"
    And the detail of "First" is open on the new dashboard
    And the detail still has the card of "Port 8080"
    And the row of "First" has the chip "1 assumption"
    When the developer withdraws the assumption "Port 8080" with the note "the plan changed"
    Then the detail has no card of "Port 8080"
    And the row of "First" has no orange edge and no chip of a need
    And the Notes tab shows the assumption "Port 8080" as withdrawn, with "the plan changed", and no button to acknowledge or reject it

  Scenario: the detail says in its history that the return waits
    Given a limit that is full
    And a task "First" whose question was answered and whose return waits
    And the new dashboard is open
    When the human opens the detail of "First" on its History tab
    Then the history has a line that says that the return waits, with the reason
    And the detail has no card for the question
