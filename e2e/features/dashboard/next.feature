Feature: the new dashboard page

  Scenario: the new page lists the tasks
    Given tasks "First" and "Second" in new
    When the human opens the new dashboard
    Then the list shows "First" and "Second" with their ids

  Scenario: a new task shows without a reload
    Given a task "First" in new
    And the new dashboard is open
    When the human creates a task "Late" in new
    Then the list shows "Late"
    And the rows that were there are the same elements as before

  Scenario: a changed task changes its own row only
    Given tasks "First" and "Second" in new
    And the new dashboard is open
    When the human renames "First" to "Renamed"
    Then the list shows "Renamed"
    And the rows that were there are the same elements as before
    And nothing was redrawn outside the row of "Renamed"

  Scenario: the new page catches up after a lost connection
    Given a task "First" in new
    And the new dashboard is open
    When the dashboard stops
    And the human creates a task "Late" in new
    And the dashboard starts again
    Then the list shows "Late"
    And the rows that were there are the same elements as before

  Scenario: the new page says when its connection is lost and when it is back
    Given a task "First" in new
    And the new dashboard is open
    When the dashboard stops
    Then the new page says that its connection is lost
    When the dashboard starts again
    Then the new page says that it is live

  Scenario: a row shows the basics of its task
    Given a task "First" in development with an emoji and a note "the first line"
    When the human opens the new dashboard
    Then the row of "First" shows its emoji, its id, its title, its status and its type
    And the row of "First" shows "the first line"

  Scenario: the session cell shows the session of the status's owner
    Given a task "First" in development with a live session of the developer
    When the human opens the new dashboard
    Then the session cell of "First" shows the developer's session

  Scenario: the session cell of a task that waits for the human says you
    Given a task "First" in review with a live session of the developer
    When the human opens the new dashboard
    Then the session cell of "First" says "you"
    And the session cell of "First" shows no session of the developer

  Scenario: the session cell of a task that the system owns says system
    Given a task "First" in a status that the system owns
    When the human opens the new dashboard
    Then the session cell of "First" says "system"

  Scenario: an owner with no session on the task is shown by its name
    Given a task "First" in a status that the coordinator owns
    When the human opens the new dashboard
    Then the session cell of "First" says "coordinator"

  Scenario: a task with no owner has an empty session cell
    Given a task "First" that is done, with an ended session of the developer
    When the human opens the new dashboard
    Then the session cell of "First" is empty

  Scenario: a row shows a session that works
    Given a task "First" whose developer session is in a turn and gave a sign of life just now
    When the human opens the new dashboard
    Then the row of "First" marks its session as working, with the age of the sign

  Scenario: a session with no recent sign is not shown as working
    Given a task "First" whose developer session is in a turn and gave no sign of life for ten minutes
    When the human opens the new dashboard
    Then the row of "First" marks its session as not known, with "no sign for 10m"

  Scenario: a session that waits in its window is marked
    Given a task "First" whose developer session waits in its window
    When the human opens the new dashboard
    Then the row of "First" marks its session as waiting

  Scenario: every row has the same height
    Given a task "Short" in new
    And a task with a very long title and a very long note
    When the human opens the new dashboard
    Then both rows have the same height

  Scenario: a change writes its own cell only
    Given tasks "First" and "Second" in new
    And the new dashboard is open
    When the human writes the note "fresh" on "First"
    Then the row of "First" shows "fresh"
    And nothing was redrawn outside the note of "First"

  Scenario: the page asks only for what changed
    Given a task "First" in new
    And the new dashboard is open
    When the human creates a task "Late" in new
    Then the list shows "Late"
    And the page asked the server for the changes since its last answer, not for the whole list

  Scenario: the clock rewrites only the ages
    Given a task "First" whose developer session gave a sign of life just now
    And the new dashboard is open
    When a minute passes with no event
    Then the age on the row of "First" is a minute older
    And nothing else on the page was redrawn

  Scenario: the clock rewrites only the ages while a block's box holds a text
    Given a task "First" whose developer session gave a sign of life just now
    And the new dashboard is open
    And the human typed "review" in the box of the Status block
    When a minute passes with no event
    Then the age on the row of "First" is a minute older
    And nothing else on the page was redrawn

  Scenario: the page follows the dark theme
    Given a task "First" in new
    When the human opens the new dashboard in a browser set to dark
    Then the page is drawn in the dark colours of the design

  Scenario: a row names the tool that its session runs
    Given a task "First" whose developer session started the tool "Bash" just now
    When the human opens the new dashboard
    Then the row of "First" marks its session as working
    And the row of "First" names "Bash" with the time it has run

  Scenario: a long tool does not read as no sign
    Given a task "First" whose developer session started the tool "Bash" ten minutes ago
    When the human opens the new dashboard
    Then the row of "First" marks its session as working
    And the row of "First" names "Bash" with "10m"

  Scenario: the row goes back to the age when the tool ends
    Given a task "First" whose developer session runs the tool "Bash"
    And the new dashboard is open
    When the tool of that session ends
    Then the row of "First" shows the age of the session's last sign of life
    And nothing was redrawn outside the session of "First"

  Scenario: the row names a tool while another tool of the same session has ended
    Given a task "First" whose developer session runs the tools "Bash" and "Read" at once
    When the tool "Read" of the developer session of "First" ends
    And the human opens the new dashboard
    Then the row of "First" names the tool "Bash"

  Scenario: a new prompt after an interrupted turn ends the mark of its tool
    Given a task "First" whose developer session runs the tool "Bash"
    And the turn of the developer session of "First" is interrupted and a new prompt starts the next turn
    When the human opens the new dashboard
    Then the row of "First" shows the age of the session's last sign of life

  Scenario: a prompt queued while a tool runs does not end its mark
    Given a task "First" whose developer session runs the tool "Bash"
    And the developer session of "First" gets a prompt that is queued
    When the human opens the new dashboard
    Then the row of "First" names the tool "Bash"

  Scenario: a long name of a tool is cut and its time stays whole
    Given a task "First" whose developer session started the tool "mcp__a_server__a_tool_with_a_very_long_name" ten minutes ago
    And a task "Short" in new
    When the human opens the new dashboard
    Then the row of "First" cuts the name of the tool and shows "10m" whole
    And both rows have the same height

  Scenario: a very old age stays inside its box
    Given a task "First" whose developer session gave its last sign of life 150 days ago
    When the human opens the new dashboard
    Then the age on the row of "First" reads "21w"
    And the age is not wider than its box

  Scenario: a session whose process is gone is marked
    Given a task "First" whose developer session's process is gone
    When the human opens the new dashboard
    Then the row of "First" marks its session as gone

  Scenario: a row with no note shows no empty box
    Given a project with a task "First" that has no note
    When the human opens the new page
    Then the row of "First" shows nothing where its note would be

  Scenario: the note of a row has no frame
    Given a project with a task "First" whose last note is "ready for you"
    When the human opens the new page
    Then the row of "First" shows "ready for you" with no frame around it

  Scenario: a note in the detail keeps its frame
    Given a project with a task "First" whose last note is "ready for you"
    When the human opens the detail of "First" on its Notes tab
    Then the note "ready for you" has a frame

  Scenario: the styles of the detail do not reach the list or the filters
    Given a project with a task "First" whose last note is "ready for you"
    And a task "Second" whose developer session waits in its window
    When the human opens the detail of "First" on its Notes tab
    Then no rule of the detail's stylesheets applies to a row or to the filter column

  Scenario: the page does not scroll
    Given many tasks in new
    And the new dashboard is open
    Then the list is taller than its region
    And the page has no scroll of its own

  Scenario: scrolling the list leaves the detail where it is
    Given many tasks in new
    And a task "Long" in new with a long body
    And the new dashboard is open with the detail of "Long" and the list at its top
    When the human scrolls the list down by 300 pixels
    Then the rows moved up
    And the text of the detail did not move
    And the top bar did not move

  Scenario: scrolling the detail leaves the list where it is
    Given many tasks in new
    And a task "Long" in new with a long body
    And the new dashboard is open with the detail of "Long" and the list at its top
    When the human scrolls the detail down by 300 pixels
    Then the text of the detail moved up
    And the rows did not move

  Scenario: the detail and its handle run the whole height of the window below the top bar
    Given a task "Short" in new
    And the new dashboard is open
    When the human opens the detail of "Short"
    Then the detail and its handle run from the top bar to the bottom of the window
    When the human drags the handle of the detail 100 pixels to the left, starting near the bottom of the window
    Then the detail is 100 pixels wider than before

  Scenario: a task without an emoji label shows the same emoji on every load
    Given a task "First" in new
    When the human opens the new dashboard twice, reading the emoji of "First" each time
    Then the emoji of "First" was the same both times

  Scenario: Escape in a text box does not clear the selection
    Given a task "First" in new
    And the new dashboard is open
    When the human selects the row of "First"
    And the human presses the key for a note
    And the human types "hello" in it
    And the human presses Escape
    Then the row of "First" is still selected

  Scenario: Escape in the answer box of a question keeps the detail and the selection
    Given a task "First" in development with an open question "Which one?"
    And the new dashboard is open
    And the human opens the detail of "First"
    When the human types "hello" in the box of the question
    And the human presses Escape
    Then the detail shows "First"
    And the row of "First" is still selected

  Scenario: the Needs you block stays beside the detail of a task
    Given a task "First" in development with an open question "Which one?"
    And the new dashboard is open
    When the human opens the detail of "First"
    Then the detail shows "First"
    And the Needs you block is the first block of the left column

  Scenario: the list groups its rows by workflow, with a header and a count for each
    Given a task "Built" of the workflow delivery and a task "Chore" of the workflow operations
    And the new dashboard is open
    When the human groups the list by workflow
    Then the list has a header for delivery with the count 1
    And the list has a header for operations with the count 1

  Scenario: the detail lists each session of a task on its own line
    Given a task "Once" with a developer session that ended and a deployer session that runs
    And the new dashboard is open
    When the human opens the detail of "Once"
    Then the detail lists the session of the developer that ended and the session of the deployer that runs, in the order of the board

  Scenario: the detail lists each session of one agent on its own line
    Given a task "Rounds" with 3 developer sessions that ended and one that runs
    And the new dashboard is open
    When the human opens the detail of "Rounds"
    Then the detail lists 3 sessions of the developer that ended and one that runs

  Scenario: a session that waited when its process died is not shown as waiting
    Given a task "Busy" whose developer session waits in its window and whose process is gone
    When the human opens the new dashboard
    Then the row of "Busy" marks its session as gone
    And the row of "Busy" has no orange edge and no chip of a need

  Scenario: a tool's start does not end a wait
    Given a task "First" whose developer session waits in its window
    When the developer session of "First" starts the tool "Bash"
    And the human opens the new dashboard
    Then the row of "First" marks its session as waiting

  Scenario: the row goes back to the age when the tool fails
    Given a task "First" whose developer session runs the tool "Bash"
    When the tool "Bash" of the developer session of "First" fails
    And the human opens the new dashboard
    Then the row of "First" shows the age of the session's last sign of life
