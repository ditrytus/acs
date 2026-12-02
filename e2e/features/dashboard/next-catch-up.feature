Feature: the new dashboard reads only the new events of the log, and serves what the command line prints

  Scenario: after many changes the dashboard serves what the command line prints
    Given the new dashboard is open
    When twenty tasks are created, moved and noted one after another
    Then the list of tasks that the dashboard serves is the list that the command line prints, in ids, statuses and titles

  Scenario: the dashboard follows a log that was repaired
    Given a task "First" in new
    And the new dashboard is open
    When a partial line is written at the end of the log, and the log is repaired
    And the human adds a note "after" to "First"
    Then the row of "First" shows "after"
