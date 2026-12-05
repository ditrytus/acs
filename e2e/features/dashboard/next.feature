Feature: the new dashboard page, beside the old one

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

  @old-dashboard
  Scenario: the old page is still there
    Given a task "First" in new
    When the human opens the dashboard
    Then the chip of "First" is shown

  Scenario: a row shows the basics of its task
    Given a task "First" in development with an emoji and a note "the first line"
    When the human opens the new dashboard
    Then the row of "First" shows its emoji, its id, its title, its status and its owner
    And the row of "First" shows "the first line"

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
