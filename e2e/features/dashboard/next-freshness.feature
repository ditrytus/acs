Feature: the new dashboard says when the board stops answering

  Scenario: the header says that the page is up to date
    Given a task "Fresh" in development with a session in a turn
    When the human opens the new dashboard
    Then the header says "Up to date"
    And the page has no banner

  Scenario: the page says when the board stops answering
    Given a task "Fresh" in development with a session in a turn
    And the new dashboard is open
    When the dashboard stops answering
    Then the header says "No answer for" and a number of seconds
    And a banner says from when the picture is
    And the mark of the session of "Fresh" reads "not known"
    And the row of "Fresh" still shows its status

  Scenario: the count of seconds grows
    Given the new dashboard is open and the dashboard has stopped answering
    When a few seconds pass
    Then the header's number of seconds is larger

  Scenario: the page returns when the board answers again
    Given the new dashboard is open and the dashboard has stopped answering
    And the task "Fresh" moves to review in the meantime
    When the dashboard answers again
    Then the header says "Up to date"
    And the page has no banner
    And the row of "Fresh" shows review, without a reload by the human

  Scenario: no part of the page says that a session waits while the board does not answer
    Given a task "Fresh" whose developer session waits in its window
    And the new dashboard is open
    And the human opens the detail of "Fresh"
    When the dashboard stops answering
    Then the mark of the session of "Fresh" reads "not known"
    And each session mark of the detail reads "not known"
    And neither the row of "Fresh" nor its detail says that a session waits
    When the dashboard answers again
    Then the row of "Fresh" and its detail say that its session waits

  Scenario: a load that fails counts as no answer, and the page asks again
    Given a task "Fresh" in development with a session in a turn
    And the new dashboard is open
    When the board fails to list its tasks
    Then the header says "No answer for" and a number of seconds
    And a banner says from when the picture is
    And the mark of the session of "Fresh" reads "not known"
    When the board lists its tasks again
    Then the header says "Up to date"
    And the page has no banner

  Scenario: the header's state keeps its width
    Given the new dashboard is open and the width of the header's state is noted
    When the dashboard stops answering
    And a few seconds pass
    Then the header's state is as wide as before

  Scenario: no row leaves a filtered list while the board does not answer
    Given a task "Fresh" whose developer session gave a sign of life just now
    And the new dashboard is open
    And the human chooses "only" on "working" in the Session block
    When the dashboard stops answering
    And two minutes pass on the page
    Then the list shows "Fresh"

  Scenario: the page asks again after the server refused its stream
    Given a task "Fresh" in development with a session in a turn
    When the human opens the new dashboard and the server refuses its stream once
    Then the header says "Up to date"
    And the server has refused the stream once

  Scenario: the count starts low on a quiet board
    Given the new dashboard is open on a board where nothing has changed for a long time
    When the dashboard stops answering
    Then the header says "No answer for" and a number of seconds under 10

  Scenario: a server that hangs is found
    Given a task "Fresh" in development with a session in a turn
    And the new dashboard is open
    When the dashboard keeps its stream open and sends nothing
    Then the header says "No answer for" and a number of seconds
    And a banner says from when the picture is
    When the dashboard sends again
    Then the header says "Up to date"
    And the page has no banner
    And the page has opened its stream again

  Scenario: a sign of life draws nothing
    Given a task "Quiet" in new
    And the new dashboard is open
    When the stream sends a sign of life
    Then no row of the list is written
    And the page does not read the tasks

  Scenario: the detail claims nothing about a task with no session while the board does not answer
    Given a task "Quiet" in new
    And the new dashboard is open
    And the human opens the detail of "Quiet"
    When the dashboard stops answering
    Then the header says "No answer for" and a number of seconds
    And the detail says neither that "Quiet" has a session nor that it has none
    And the head of the detail says "coordinator"

  Scenario: a session's tool use reaches the open page with no event on the board
    Given a task "First" with a developer session
    And the new dashboard is open
    When the session of "First" uses a tool right after the page opened
    Then the row of "First" shows the new sign of life without a reload

  Scenario: the page says that the relay does not run
    Given a board with no relay
    When the human opens the new dashboard
    Then the page says that the relay does not run

  Scenario: the page shows the age of the last pass
    Given a relay that is alive on the board and made a pass 2 minutes ago
    And the new dashboard is open with a clock that a step can move
    Then the page shows that the last pass was 2 minutes ago

  Scenario: the open page learns that the relay stopped
    Given a relay that is alive on the board
    And the new dashboard is open
    When the relay stops
    Then the page says that the relay does not run
