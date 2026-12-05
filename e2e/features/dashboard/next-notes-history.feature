Feature: the detail of the new dashboard has a Notes tab and a History tab

  Scenario: the Notes tab lists the notes, newest first
    Given a task "Noted" in development with the notes "first" and then "second"
    And the detail of "Noted" is open on the new dashboard
    When the human opens the tab "Notes"
    Then the tab shows "second" above "first"

  Scenario: a note is formatted
    Given a task "Noted" in development with a note that has a list of two items
    And the detail of "Noted" is open on the new dashboard, on the tab "Notes"
    Then the note shows a list of two items

  Scenario: a question shows its answer
    Given a task "Asked" in development with a question "Which port?" that has the answer "8080"
    And the detail of "Asked" is open on the new dashboard, on the tab "Notes"
    Then the answer "8080" names the question "Which port?"
    And the question "Which port?" reads as answered

  Scenario: an assumption shows its state
    Given a task "Assumed" in development with an assumption "Port 8080" that the human rejected with the note "Use 9090"
    And the detail of "Assumed" is open on the new dashboard, on the tab "Notes"
    Then the assumption "Port 8080" reads as rejected, with the note "Use 9090"

  Scenario: a long note is clipped until asked for
    Given a task "Noted" in development with a note of two hundred lines
    And the detail of "Noted" is open on the new dashboard, on the tab "Notes"
    Then the note is clipped
    When the human presses "Show all" on the note
    Then the note shows its last line

  Scenario: the History tab has one line for each event of the task
    Given a task "Moved" that was created and moved to development
    And the detail of "Moved" is open on the new dashboard
    When the human opens the tab "History"
    Then the tab has a line for the move to development above a line for the creation

  Scenario: the switch adds the sessions
    Given a task "Moved" in development with a session that started
    And the detail of "Moved" is open on the new dashboard, on the tab "History"
    Then the tab has no line for the start of the session
    When the human turns on "sessions, checks and actions"
    Then the tab has a line for the start of the session

  Scenario: the browser keeps the switch
    Given a task "Moved" in development with a session that started
    And the detail of "Moved" is open on the new dashboard, on the tab "History"
    When the human turns on "sessions, checks and actions"
    And the human reloads the page
    Then the tab has a line for the start of the session

  Scenario: a new note shows without a reload
    Given the detail of a task "Noted" is open on the new dashboard, on the tab "Notes"
    When an agent writes the note "third" on "Noted"
    Then the tab shows "third" first

  Scenario: a new note does not move what the human reads
    Given a task "Noted" in development with a note of two hundred lines
    And the detail of "Noted" is open on the new dashboard, on the tab "Notes"
    And the human presses "Show all" on the note
    And the human scrolls to the last line of the note
    When an agent writes the note "third" on "Noted"
    Then the tab shows "third" first
    And the long note is still open, with its last line where it was

  Scenario: a new event does not move the line of the history that the human reads
    Given a task "Noted" in development with fifty notes
    And the detail of "Noted" is open on the new dashboard, on the tab "History"
    And the human scrolls to the line of the note "note 10"
    When an agent writes the note "third" on "Noted"
    Then the tab shows "third" first
    And the line of the note "note 10" is where it was

  Scenario: an answered question does not move the line of the history that the human reads
    Given a task "Noted" in development with fifty notes and an open question "Which port?"
    And the detail of "Noted" is open on the new dashboard, on the tab "History"
    And the human scrolls to the line of the note "note 10"
    When the human answers "8080" on "Noted"
    Then the tab has a line for the answer
    And the line of the note "note 10" is where it was

  Scenario: what the human opened stays open on another tab
    Given a task "Noted" in development with a note of two hundred lines
    And the detail of "Noted" is open on the new dashboard, on the tab "Notes"
    When the human presses "Show all" on the note
    And the human opens the tab "History"
    And the human opens the tab "Notes"
    Then the note shows its last line

  Scenario: the tab survives a reload
    Given the detail of a task "Noted" is open on the new dashboard, on the tab "History"
    When the human reloads the page
    Then the tab "History" is open

  Scenario: the note of a move is in Notes
    Given a task "Returned" that the reviewer sent back with the note "The test for the empty case is missing"
    And the detail of "Returned" is open on the new dashboard
    When the human opens the tab "Notes"
    Then the tab has an item for the move back to development, with the note "The test for the empty case is missing"

  Scenario: a move with no note is not in Notes
    Given a task "Moved" that was moved to development with no note
    And the detail of "Moved" is open on the new dashboard, on the tab "Notes"
    Then the tab has no item for a move
