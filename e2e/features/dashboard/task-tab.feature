@old-dashboard
Feature: The task tab
  A selected task's tab shows the task in full and carries every action a
  human can take on it. Each write goes through the engine as the actor
  human, and a refusal shows the engine's own words in place.

  Background:
    Given a fixture project with the e2e profile
    And the dashboard is open
    And the human switches the view to workflows

  Scenario: the tab shows the header, the body and the history
    Given a task "Shown" whose body starts with the line "For the human", then a paragraph, a heading "Details", a list of two items, inline code, bold text and a fenced code block
    When the human selects the task
    Then the tab's header shows the task's emoji before its id, above the title "Shown"
    And the paragraph under "For the human" is shown first, set apart from the rest
    And the body shows the heading, the list, the inline code, the bold text and the code block
    And the history lists the task's creation by human

  Scenario: a history line shows its number once and the task id in bold
    Given a task "Once" in new
    When the human selects the task
    Then the history line of the task's creation starts with its sequence number, once
    And the task's id in that line is bold text, with no asterisk around it

  # The scenario is slow because a fake cmux starts a session.
  @slow
  Scenario: a session name in a history line is not a task link
    Given the project runs on a fake cmux
    And a task "Named" in in-development with a developer session that is alive
    When the human selects the task
    Then the history line for the developer's spawn shows the session name as one piece of text, with no link and no emoji inside it
    And the same line links the task id that follows "on"

  Scenario: two task ids joined by a slash both link
    Given a task "First" in new
    And a task "Second" in new
    And the human notes both ids joined by a slash on "First"
    When the human selects "First"
    Then the note's history line links each of the two ids

  Scenario: the event panel shows a task id in bold
    Given a task "Panel" in new
    Then the event panel's line for the task's creation shows its id in bold, with no asterisk around it

  Scenario: markup in a body is shown as text, never as elements
    Given a task "Escaped" whose body contains the text "<b>not bold</b>"
    When the human selects the task
    Then the body shows the text "<b>not bold</b>" and has no bold element

  Scenario: a URL in a body is a link that opens in a new tab
    Given a task "Linky" whose body names the URL https://example.com/doc and a markdown link "the spec" to https://example.com/spec
    When the human selects the task
    Then the body has a link to https://example.com/doc that opens in a new tab
    And the body has a link named "the spec" to https://example.com/spec that opens in a new tab

  Scenario: the moves show as buttons in the profile's order
    Given a task "Movable" in draft
    When the human selects the task
    Then the moves show the buttons release, park, drop-draft in that order

  Scenario: a blocked move is disabled with the engine's reason
    Given a task "Blocker" in draft
    And a task "Blocked" in new that is blocked by "Blocker"
    When the human selects "Blocked"
    Then the start button is disabled
    And under it the reason names "Blocker" as a blocker that is not done

  Scenario: a triggered move is not a button
    Given a task "Reviewed" in review
    When the human selects the task
    Then the moves show "accept-on-merge: happens by itself: pr-merged" and no button for it
    And the moves show the buttons send-back, accept, refuse-me

  Scenario: a move with an optional note sends on the click
    Given a task "Quick" in draft
    When the human selects the task
    And the human clicks the release button
    Then within two seconds the task's chip shows in the new box
    And acs show says the task is in new, moved by human

  Scenario: a move backward needs a note before it sends
    Given a task "Back" in review
    When the human selects the task
    And the human clicks the send-back button
    Then a note box opens under the button and nothing was sent
    And acs show says the task is still in review
    When the human types "needs tests" in the note box and sends it
    Then acs show says the task is in in-development with the note "needs tests"

  Scenario: a move that freezes or drops a task needs a note too
    Given a task "Park me" in draft
    When the human selects the task
    And the human clicks the park button
    Then a note box opens under the button and nothing was sent
    Given a task "Drop me" in draft
    When the human selects the task
    And the human clicks the drop-draft button
    Then a note box opens under the button and nothing was sent

  Scenario: an optional note travels with the move
    Given a task "Noted" in draft
    When the human selects the task
    And the human opens "+ note" on the release button
    And the human types "shaped today" and clicks release
    Then acs show says the task is in new with the note "shaped today"

  Scenario: a refused move shows the engine's words under the button
    Given a task "Refused" in review
    When the human selects the task
    And the human clicks the refuse-me button
    And the human types "no longer wanted" in the note box and sends it
    Then under the button the text contains "the check says no"
    And acs show says the task is still in review
    And the task's chip did not move

  Scenario: force names what it skips and then moves the task
    Given a task "Forced" in review
    When the human selects the task
    And the human clicks the force control beside refuse-me
    Then a confirmation names the validator "check: checks/fail.sh"
    When the human confirms
    Then acs show says the task is in dropped, moved by human with force

  Scenario: force does not name the actions of a move, which run
    Given a task "Starter" in new
    When the human selects the task
    And the human clicks the force control beside start
    Then a confirmation names the validator "blockers: done"
    And the confirmation does not name "agent.spawn"

  Scenario: a deep link opens a move's note box
    Given a task "Deep" in review
    When the human opens the dashboard with select set to the task's id and open_move set to send-back
    Then the task's tab is shown with the send-back note box open

  Scenario: a question is answered from the tab
    Given a task "Asker" in in-development with a developer session
    And the developer asked "Which colour?" on the task
    When the human selects the task
    Then the tab shows the question "Which colour?" with an answer box and no move buttons
    When the human types "blue" in the answer box and sends it
    Then acs show says the task is in in-development
    And the history has the answer "blue" by human

  Scenario: an answer typed for one question stays out of the other question's box
    Given a task "First" that asks the human a question
    And a task "Second" that asks the human a question
    And the dashboard is open
    When the human types "blue" in the answer box of "First" under Needs you
    And a note is added to another task
    Then the answer box of "First" holds "blue"
    And the answer box of "Second" is empty
    And the answer button of "Second" is disabled

  Scenario: an answer sent for one question does not reach the other
    Given a task "First" that asks the human a question
    And a task "Second" that asks the human a question
    And the dashboard is open
    When the human types "blue" in the answer box of "First" under Needs you and sends it
    Then the board holds the answer "blue" on "First"
    And "Second" still waits for its answer

  Scenario: a note typed for one task does not follow the selection
    Given tasks "First" and "Second" in new
    When the human opens the tab of "First" and types "remember" in the note box
    And the human opens the tab of "Second"
    Then the note box of "Second" is empty
    And the note box of "First" still holds "remember" when its tab is opened again

  Scenario: a note typed for one task's move does not open in another task's move
    Given a task "First" in proposed and a task "Second" in proposed
    And the dashboard is open
    And the human has the tab of "Second" open
    When the human opens the note box of the move that sends "First" back, under Needs you, and types "wrong scope"
    And the human opens the tab of "Second" and presses the move that sends it back
    Then the note box of that move is empty

  Scenario: a note typed for a move is still there when the human comes back to it
    Given a task "First" in proposed and a task "Second" in proposed
    And the dashboard is open
    And the human has the tab of "Second" open
    When the human opens the note box of the move that sends "First" back, under Needs you, and types "wrong scope"
    And the human opens the tab of "Second" and presses the move that sends it back
    And the human opens the note box of the move that sends "First" back again
    Then that note box holds "wrong scope"

  Scenario: a sent move takes its own note and no other
    Given a task "First" in proposed and a task "Second" in proposed
    And the dashboard is open
    When the human types "wrong scope" for the move that sends "First" back, and "too large" for the move that sends "Second" back
    And the human sends the move of "Second"
    Then "Second" is in draft with the note "too large"
    And the note box of the move that sends "First" back still holds "wrong scope"

  Scenario: a note does not come back after the task left the move's status
    Given a task "First" in proposed and a task "Second" in proposed
    And the dashboard is open
    When the human opens the note box of the move that sends "First" back, under Needs you, and types "wrong scope"
    And "First" leaves proposed and comes back, from the command line
    And the human opens the note box of the move that sends "First" back again
    Then the note box of that task under Needs you is empty

  Scenario: an unsent answer does not reach the next question of the same task
    Given a task "First" that asks the human a question
    And the dashboard is open
    When the human types "blue" in the answer box of "First" and does not send it
    And the question of "First" is answered from the command line
    And "First" asks the human a second question
    Then the answer box of the second question is empty
    And the unsent text "blue" is shown apart, marked as belonging to a question that was answered elsewhere

  Scenario: a question answered elsewhere while the human types keeps the typed text out of the next question
    Given a task "First" that asks the human a question
    And the dashboard is open
    When the human types "blue" in the answer box of "First" under Needs you and keeps the focus there
    And the question of "First" is answered from the command line
    And "First" asks the human a second question
    Then the box with "blue" says that its question was answered elsewhere, and has no send button
    And the second question has its own empty answer box, without the focus
    When the human discards the box with "blue"
    Then only the second question's answer box is left

  Scenario: an empty box with the focus stays when its question is answered elsewhere
    Given a task "First" that asks the human a question
    And the dashboard is open
    When the human puts the focus in the answer box of "First" under Needs you
    And the question of "First" is answered from the command line
    Then the empty box with the focus says that its question was answered elsewhere

  Scenario: the task tab keeps the text of a question that was answered elsewhere
    Given a task "First" that asks the human a question
    And the dashboard is open
    When the human opens the tab of "First"
    And the human types "blue" in the tab's answer box
    And the question of "First" is answered from the command line
    Then the tab keeps "blue", marked as belonging to a question that was answered elsewhere

  Scenario: an answer sent from the page is never marked as answered elsewhere
    Given a task "First" that asks the human a question
    And the dashboard is open
    And the response to the next answer is held back
    When the human types "blue" in the answer box of "First" under Needs you and sends it
    And the board has closed the question of "First" on the page
    Then no box is marked as answered elsewhere
    When the held response arrives
    Then no box is marked as answered elsewhere

  Scenario: a refused answer to a closed question stays, marked, with its refusal
    Given a task "First" that asks the human a question
    And the dashboard is open
    And the next answer is held back before it reaches the board
    When the human types "blue" in the answer box of "First" under Needs you and sends it
    And the question of "First" is answered from the command line
    And the board has closed the question of "First" on the page
    And the held answer reaches the board
    Then the unsent text "blue" is shown apart, marked as belonging to a question that was answered elsewhere
    And the marked box shows why the answer was refused

  Scenario: an answer for a question that was answered elsewhere is refused
    Given a task "First" that asks the human a question
    And the dashboard is open
    When the human types "blue" in the answer box of "First" under Needs you
    And the question of "First" is answered from the command line, and "First" asks again, before the page redraws
    And the human presses the answer button of the box with "blue"
    Then the board holds no answer "blue" on "First"
    And the box with "blue" says that its question was answered elsewhere
    And the second question of "First" still waits for its answer

  Scenario: the task tab marks its box when the board refuses the answer
    Given a task "First" that asks the human a question
    And the dashboard is open
    When the human opens the tab of "First"
    And the human types "blue" in the tab's answer box
    And the question of "First" is answered from the command line, and "First" asks again, before the page redraws
    And the human sends the tab's answer box
    Then the tab keeps "blue", marked as belonging to a question that was answered elsewhere
    And the tab offers no answer to send

  Scenario: the task tab shows the text typed for the question under Needs you
    Given a task "First" that asks the human a question
    And the dashboard is open
    When the human types "blue" in the answer box of "First" under Needs you
    And the human opens the tab of "First"
    Then the tab's answer box holds "blue"

  Scenario: an answer typed for a task that waits on another task survives a refresh
    Given a task "First" that waits on another task
    And the dashboard is open
    When the human opens the tab of "First"
    And the human types "blue" in the tab's answer box
    And a note is added to another task
    Then the tab's answer box holds "blue"

  Scenario: a question asked during a slow read of the board gets its own answer box
    Given a task "First" in in-development with a developer session
    And the dashboard is open
    And a read of the tasks is held back after a note on another task
    When "First" asks the human while that read is held back
    And the held read arrives
    And the human types "blue" in the answer box of "First" under Needs you
    And one more note is added to another task
    Then the answer box of "First" holds "blue"
    And no box is marked as answered elsewhere

  Scenario: an assumption is acknowledged from the tab
    Given a task "Assumer" in in-development with a developer session
    And the developer assumed "the port is free" on the task
    When the human selects the task
    Then the tab lists the open assumption "the port is free" with acknowledge and reject controls
    When the human clicks acknowledge
    Then the tab lists no open assumption
    And acs show says the assumption is acknowledged by human

  Scenario: a rejection needs a note before it sends
    Given a task "Assumer" in in-development with a developer session
    And the developer assumed "the port is free" on the task
    When the human selects the task
    And the human clicks reject on the assumption
    Then a note box opens and nothing was sent
    When the human types "it is taken" in the note box and sends it
    Then acs show says the assumption is rejected by human with the note "it is taken"

  Scenario: the priority is set and cleared from the tab
    Given a task "Ranked"
    When the human selects the task
    And the human sets the priority to 1
    Then the task's chip shows the badge "P1"
    And acs show says the priority is 1
    When the human clears the priority
    Then the task's chip shows no priority badge
    And acs show says the task has no priority

  Scenario: a note posted from the tab renders as markdown with a copy button on its code block
    Given a task "Noted"
    When the human selects the task
    And the human posts the note "run this:" followed by a fenced code block containing "acs list"
    Then the history shows the note with a code block containing "acs list" and a copy control on it
    And acs show says the last note is by human

  Scenario: typing in a note box survives a redraw
    Given a task "Typing"
    When the human selects the task
    And the human types "half a sent" in the task's note box
    And another task is created with the CLI
    Then within two seconds the new task's chip shows
    And the note box still holds "half a sent" with the caret at its end

  Scenario: every write is recorded as the actor human
    Given a task "Actor" in draft
    When the human selects the task
    And the human clicks the release button
    Then acs show lists the move as done by human

  Scenario: a file link of a task is opened by the server
    Given a task "Paged" with a wiki link to a file that exists
    When the human opens the task's tab and presses open on the wiki link
    Then the dashboard has asked the system to open that file, once

  Scenario: a link to a file that is gone says so
    Given a task "Paged" with a wiki link to a file that does not exist
    When the human opens the task's tab and presses open on the wiki link
    Then the tab says that the file does not exist
    And the dashboard has asked the system to open nothing

  Scenario: a withdrawn assumption leaves Needs you and shows its reason in the tab
    Given a task "First" in draft with an assumption by the architect
    And the dashboard is open
    When the architect withdraws that assumption with the note "the plan changed"
    Then Needs you lists no assumption of "First"
    And the tab of "First" shows the assumption as withdrawn, with "the plan changed", and no button to acknowledge or reject it

  Scenario: an answered question whose return waits is not under Needs you
    Given a limit that is full
    And a task "First" that asked "Which colour?" from a status inside the limit
    And the dashboard is open
    When the coordinator answers "First" with "Blue"
    Then "First" still waits for its return
    And Needs you does not list the question of "First"

  Scenario: the task tab says that the return waits
    Given a limit that is full
    And a task "First" whose question was answered and whose return waits
    When the human opens the tab of "First"
    Then the tab shows no answer box
    And the tab says that the return waits, with the reason

  Scenario: unsent text stays when the return of its question waits
    Given a limit that is full
    And a task "First" that asked "Which colour?" from a status inside the limit
    And the dashboard is open
    When the human types "blue" in the answer box of "First" under Needs you
    And the coordinator answers "First" with "Red"
    Then the unsent text "blue" is shown apart, marked as belonging to a question that was answered elsewhere
