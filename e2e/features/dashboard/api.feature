Feature: the dashboard's list of tasks, asked for only what changed

  Scenario: one note returns one task
    Given tasks "First" and "Second" in new
    And a reader of the dashboard's API has the whole list of tasks
    When a note is added to "First"
    And the reader asks for what changed since its list
    Then the answer holds "First" and no other task

  @slow
  Scenario: a session's tool use returns its task
    Given a task "Busy" in in-development with a developer session that is alive
    And a task "Idle" in new
    And a reader of the dashboard's API has the whole list of tasks
    When the developer's session of "Busy" reports that it used a tool
    And the reader asks for what changed since its list
    Then the answer holds "Busy" and no other task

  Scenario: a list from before a restart gets the whole list
    Given tasks "First" and "Second" in new
    And a reader of the dashboard's API has the whole list of tasks
    When the dashboard restarts
    And the reader asks for what changed since its list
    Then the answer is marked as the whole list, and holds "First" and "Second"

  @slow
  Scenario: a session's dead process returns its task
    Given a task "Busy" in in-development with a developer session that is alive
    And a task "Idle" in new
    And a reader of the dashboard's API has the whole list of tasks
    When the developer's process dies
    Then what changed since its list soon holds "Busy" with its process gone

  Scenario: the list of tasks carries no open question for a held return
    Given a limit that is full
    And a task "First" whose question was answered and whose return waits
    When a client reads the list of tasks
    Then "First" has no open question
    And "First" carries the reason its return waits
