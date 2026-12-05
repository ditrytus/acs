Feature: the human acts on a task from its row in the new dashboard

  Scenario: the shortcuts show only under the pointer
    Given the new dashboard is open with the tasks "First" and "Second"
    When the human selects "First" and puts the pointer on "Second"
    Then the row of "Second" shows its shortcuts
    And the row of "First" shows none

  Scenario: a click anywhere on a row opens its detail
    Given the new dashboard is open with a task "First"
    When the human clicks the status of the row of "First"
    Then "First" is selected and its detail is open

  Scenario: a click on the empty space of a row opens its detail
    Given the new dashboard is open with a task "First"
    When the human clicks the empty space of the row of "First"
    Then "First" is selected and its detail is open

  Scenario: a click on a control of a row opens no detail
    Given the new dashboard is open with a task "First"
    When the human clicks the menu button of the row of "First"
    Then the menu is open and no detail is open

  Scenario: a click on a shortcut of a row opens no detail
    Given a task "First" in new
    And the new dashboard is open
    When the human presses the note shortcut on the row of "First"
    Then the note box of "First" is open
    And no detail is open

  Scenario: a click on a link of a row opens no detail
    Given a task "First" in review with a PR link
    And the new dashboard is open
    When the human follows the PR link on the row of "First"
    Then the browser opened the PR
    And no detail is open

  Scenario: a second click on the open row closes it
    Given the new dashboard is open with the detail of "First" open
    When the human clicks the row of "First"
    Then no row is selected and no detail is open

  Scenario: a click on a selected row whose detail is not open opens it
    Given the new dashboard is open with a task "First"
    When the human selects the row of "First"
    And the human clicks the row of "First"
    Then "First" is selected and its detail is open

  Scenario: a click on another row moves the selection and the detail
    Given the new dashboard is open with the tasks "First" and "Second"
    When the human clicks the row of "First"
    And the human clicks the row of "Second"
    Then "Second" is selected and its detail is open

  Scenario: the keys act on a selected row with no shortcut in view
    Given the new dashboard is open with a task "First" that the human can move
    When the human selects "First" with the keys and presses m
    Then the box of the first move of "First" is open
    And the row of "First" shows none

  Scenario: a box stays when the pointer leaves its row
    Given the new dashboard is open with a task "First"
    When the human presses the note shortcut on the row of "First"
    And the human moves the pointer off the list
    Then the note box of "First" is open

  Scenario: a row keeps its height when its shortcuts show
    Given the new dashboard is open with a task "First"
    Then the row of "First" is as high with the pointer on it as without

  Scenario: the click that closes a box leaves the detail open
    Given the new dashboard is open with the detail of "First" open
    When the human presses the note shortcut on the row of "First"
    And the human clicks the row of "First"
    Then no box is open
    And "First" is selected and its detail is open

  Scenario: the click that closes a menu opens no detail
    Given the new dashboard is open with a task "First"
    When the human opens the menu of the row of "First"
    And the human clicks the row of "First"
    Then no menu is open
    And no detail is open

  Scenario: selecting text in a row opens nothing
    Given the new dashboard is open with a task "First"
    When the human drags over the title of "First" to select its text
    Then no detail is open

  Scenario: a move sends nothing before the human sends
    Given a task "First" in proposed
    And the new dashboard is open
    When the human presses the move "accept-proposal" on the row of "First"
    Then a box with a note field is open for that move
    And "First" is in proposed

  Scenario: a move goes with its note
    Given a task "First" in proposed
    And the new dashboard is open
    When the human presses the move "accept-proposal" on the row of "First"
    And the human types "watch the size" and sends
    Then acs show says the task is in new with the note "watch the size"
    And the row of "First" shows the status new

  Scenario: a move that needs a note cannot be sent without one
    Given a workflow whose move "send-back" needs a note
    And a task "First" in review
    And the new dashboard is open
    When the human presses the move "send-back" on the row of "First"
    Then the send button is off
    When the human types "one finding"
    Then the send button is on

  Scenario: a note typed for one move does not show for another
    Given tasks "First" and "Second" in proposed
    And the new dashboard is open
    When the human types "for the first" in the box of "accept-proposal" on "First" and closes it
    And the human presses the move "accept-proposal" on the row of "Second"
    Then the box is empty
    When the human presses the move "accept-proposal" on the row of "First"
    Then the box holds "for the first"

  Scenario: a refused move keeps the text
    Given a task "First" in new that is blocked by a task that is not done
    And the new dashboard is open
    When the human presses the move "start" on the row of "First", types "go" and sends
    Then the box shows the refusal of the board
    And the box holds "go"
    And "First" is in new

  Scenario: a note is written from the row
    Given a task "First" in new
    And the new dashboard is open
    When the human writes the note "fresh" from the row of "First"
    Then acs show says the task has the note "fresh"

  Scenario: the menu lists every move and link
    Given a task "First" in review with a PR link
    And the new dashboard is open
    When the human opens the menu of the row of "First"
    Then the menu lists the moves of "First" under one heading and its links under another

  Scenario: the keys act on the selected row
    Given tasks "First" and "Second" in proposed
    And the new dashboard is open
    When the human presses the key for the next row twice
    And the human presses the key for a note
    Then the note box of "Second" is open
    When the human types "n" in it
    Then no other box opens

  Scenario: the window button asks the server for the session's window
    Given a task "First" whose developer session waits in its window, with a window the server can show
    And the new dashboard is open
    When the human presses the window button on the row of "First"
    Then the page asked the server to show the developer's window of "First"

  Scenario: a window chosen in the menu closes the menu
    Given a task "First" whose developer session waits in its window, with a window the server can show
    And the new dashboard is open
    When the human opens the menu of the row of "First"
    And the human chooses the developer's window in the menu
    Then the page asked the server to show the developer's window of "First"
    And no menu is open

  Scenario: a session with no recorded window has no window button
    Given a task "First" whose developer session waits in its window, with no window the server can find
    And the new dashboard is open
    When the human moves the pointer to the row of "First"
    Then the row of "First" has no window button

  Scenario: a selection dragged out of the box keeps it open
    Given a task "First" in new
    And the new dashboard is open
    When the human types "fresh" in the note box of "First" and drags the selection out of it
    Then the box holds "fresh"

  Scenario: a note that is on its way is not sent again
    Given a task "First" in new
    And the new dashboard is open
    And the server answers a note late
    When the human sends the note "once" from "First", closes the box, opens it again and sends
    Then the send button is off
    When the server answers
    Then the page sent one note

  Scenario: the page goes quiet after a refusal leaves
    Given a task "First" whose developer session waits in its window, with a window the server refuses to show
    And the new dashboard is open with a clock that a step can move
    When the human presses the window button on the row of "First"
    Then the page shows the refusal "no such window" for a time and then does no more work

  @clipboard
  Scenario: the menu copies the id of the task
    Given a task "First" in proposed
    And the new dashboard is open
    When the human opens the menu of the row of "First"
    And the human chooses "Copy the id"
    Then the clipboard holds the id of "First"
    And the page says that it copied the id of "First"

  Scenario: a refused clipboard says that the copy failed
    Given a task "First" in proposed
    And the new dashboard is open
    And the browser refuses the clipboard
    When the human opens the menu of the row of "First"
    And the human chooses "Copy the id"
    Then the page says that the copy of the id of "First" failed
    And no menu is open

  Scenario: a status lists its shortcuts in order
    Given a profile whose status human-review lists the shortcuts "accept" and "human-sends-back"
    And a task "First" in human-review
    When the human puts the pointer on the row of "First" on the new dashboard
    Then the row offers "accept" then "human-sends-back", and no other move

  Scenario: the menu lists the listed moves first, in the order of the list
    Given a profile whose status human-review lists the shortcuts "accept" and "human-sends-back"
    And a task "First" in human-review
    And the new dashboard is open
    When the human opens the menu of the row of "First"
    Then the menu lists the moves "accept", "human-sends-back" and "human-parks" in that order

  Scenario: an empty list offers no move
    Given a profile whose status new lists no shortcuts
    And a task "First" in new
    When the human puts the pointer on the row of "First" on the new dashboard
    Then the row offers no move
    And the menu of the row lists every move of "First"

  Scenario: a status with no list offers its first two moves
    Given a profile whose statuses carry no list of shortcuts
    And a task "First" in human-review
    When the human puts the pointer on the row of "First" on the new dashboard
    Then the row offers the first two moves of the profile

  Scenario: a project replaces the library's list
    Given a library profile whose status human-review lists the shortcut "accept"
    And a project profile whose status human-review lists the shortcut "human-sends-back"
    And a task "First" in human-review
    When the human puts the pointer on the row of "First" on the new dashboard
    Then the row offers "human-sends-back" only

  Scenario: a narrow row with a long list keeps its menu and its other actions
    Given a profile whose status human-review lists five long shortcuts
    And a task "First" in human-review with a developer window and a pull request
    And a window 700 pixels wide
    When the human puts the pointer on the row of "First" on the new dashboard
    Then the row shows the first moves of the list that fit, each with its whole name
    And the row keeps its note, window, PR and menu actions
    And the list does not scroll sideways
    And the menu of the row lists the five moves in the order of the list

  Scenario: a row with no room for a move keeps its other actions
    Given a profile whose status human-review lists five long shortcuts
    And a task "First" in human-review with a developer window and a pull request
    And a window 655 pixels wide
    When the human puts the pointer on the row of "First" on the new dashboard
    Then the row keeps its note, window, PR and menu actions
    And the list does not scroll sideways
    And the menu of the row lists the five moves in the order of the list

  Scenario: a status with no list keeps both moves beside an open detail
    Given a profile whose statuses carry no list of shortcuts
    And a task "First" in human-review with a developer window and a pull request
    And a window 1440 pixels wide
    When the human opens the detail of "First" and puts the pointer on its row
    Then the row offers its first two moves, each with its whole name

  Scenario: a row of 430 pixels or less shows only its menu, with a list too
    Given a profile whose status human-review lists the shortcuts "accept" and "human-sends-back"
    And a task "First" in human-review
    And a window 600 pixels wide
    When the human puts the pointer on the row of "First" on the new dashboard
    Then the row shows only its menu

  Scenario: a move that takes time shows that it is in progress
    Given a task "First" with a move whose check is slow
    When the human sends that move from its box
    Then the button of the box says that the move is in progress
    And the text of the box cannot be changed
    And after a moment the box says how long the move has run

  Scenario: an answer on a card shows that it is in progress
    Given a task "First" with a question, and a server whose answer does not come yet
    When the human sends an answer from the card
    Then the button of the card says that the answer is in progress

  Scenario: a box closed during a move leaves a sign on the row
    Given a task "First" with a move whose check is slow
    When the human sends that move and closes the box
    Then the row of "First" shows that an action is in progress until the move ends

  Scenario: a refused move gives the box back
    Given a task "First" with a move that its check refuses after a moment
    When the human sends that move from its box
    Then the box shows the refusal, keeps the text, and can be sent again

  Scenario: an acknowledgement on a card shows that it is in progress
    Given a task "First" with an assumption, and a server whose answer does not come yet
    When the human acknowledges the assumption on its card
    Then the button of the card says that the acknowledgement is in progress

  Scenario: a rejection on a card shows that it is in progress
    Given a task "First" with an assumption, and a server whose answer does not come yet
    When the human objects to the assumption on its card
    Then the button of the card says that the rejection is in progress

  Scenario: the sign of a request stands still for a reader who wants less motion
    Given a task "First" with a move whose check is slow
    And the human asks the browser for less motion
    When the human sends that move from its box
    Then the sign on the button does not move

  Scenario: a button that sends a request keeps its look and the focus
    Given a task "First" with a window that the server does not show yet
    When the human presses the window button of the detail with the keyboard
    Then the window button says that it opens, keeps its look and the focus, and sends once

  Scenario: a long check name stays clear of the buttons of the box
    Given a task "First" with a move whose slow check has a long name with no break point
    When the human sends that move from its box
    Then after a moment the line that names the check stays clear of the buttons of the box

  Scenario: a long check name stays clear of the buttons of a card
    Given a task "First" with a move whose slow check has a long name with no break point
    When the human sends that move from its status card
    Then after a moment the line that names the check stays clear of the buttons of the card
