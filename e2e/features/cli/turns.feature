Feature: a prompt submitted during a turn is queued, not a turn
  The harness fires its prompt hook when a prompt is submitted, also when
  the session's turn still runs. Such a prompt is recorded as queued.

  Scenario: a prompt hook during a running turn records a queued prompt
    Given a task "Busy" in in-development with a developer session that has started a turn and not stopped
    When the developer's session reports a prompt "a question for someone else"
    Then the task's history says that a prompt was queued for the developer, with that text
    And the task's history does not say that the developer started a turn with that text
    And the developer's session still shows its turn as running

  Scenario: a prompt hook during a permission wait records a queued prompt
    Given a task "Asking" in in-development with a developer session that waits for the human's permission
    When the developer's session reports a prompt "a question for someone else"
    Then the task's history says that a prompt was queued for the developer, with that text
    And the developer's session still shows that it waits for the human

  Scenario: a prompt hook after a stop records a started turn
    Given a task "Idle" in in-development with a developer session that stopped
    When the developer's session reports a prompt "read the board"
    Then the task's history says that the developer started a turn with that text

  Scenario: a prompt hook after a tool call that follows a stop records a queued prompt
    Given a task "Background" in in-development with a developer session that stopped
    And the developer's session then used a tool
    When the developer's session reports a prompt "a question for someone else"
    Then the task's history says that a prompt was queued for the developer, with that text

  Scenario: a prompt is judged by its own session, among another session's events
    Given a task "Busy" in in-development with a developer session that stopped
    And a reviewer session of "Busy" that has started a turn and not stopped
    When the developer's session reports a prompt "next"
    Then the task's history says that the developer started a turn with that text
    And the task's history does not say that a prompt was queued for the developer

  @slow
  Scenario: a wake pointer queued during a turn confirms the wake
    Given a fixture project with the e2e profile, backend cmux and a fake cmux
    And a task "Woken" in in-review with a reviewer session that is alive
    And a developer session on the same task that is alive
    When the coordinator sends the task back and the developer's session queues the pointer
    Then the action says found and woken
    And the task's history says that the pointer was queued for the developer

  Scenario: a project session's turn says it is for the project
    Given a project session of the coordinator
    When a prompt hook arrives from that session after a stop
    Then the log says the coordinator "started a turn for the project"
    And no line says "on ****"

  Scenario: a permission request shows the wait with its tool
    Given a task "Busy" in in-development with a developer session that has started a turn and not stopped
    When the developer's session reports a permission request for the tool "Bash"
    Then the task's history says that the developer waits for a permission to use Bash

  Scenario: a plan approval and a question are named as such
    Given a task "Busy" in in-development with a developer session that has started a turn and not stopped
    When the developer's session reports a permission request for the tool "ExitPlanMode"
    Then the task's history says that the developer waits for the approval of its plan
    And the developer's session then used a tool
    When the developer's session reports a permission request for the tool "AskUserQuestion"
    Then the task's history says that the developer waits for an answer to its question

  Scenario: the late notification of the same dialog adds no second line
    Given a task "Busy" in in-development with a developer session that has started a turn and not stopped
    When the developer's session reports a permission request for the tool "Bash"
    And the developer's session reports that it waits for a permission
    Then the task's history holds one waiting line for the developer

  Scenario: the late notification of a project session's dialog adds no second line
    Given a project session of the coordinator that has started a turn and not stopped
    When that session reports a permission request for the tool "Bash"
    And that session reports that it waits for a permission
    Then the project's log holds one waiting line for the coordinator

  Scenario: the task's text view says which tool runs
    Given a task "Busy" in in-development with a developer session that has started a turn and not stopped
    When the developer's session reports that the tool "Bash" starts
    Then the task's session line says that the developer is in Bash

  Scenario: a turn that ends with an error is recorded as ended
    Given a task "Busy" in in-development with a developer session that has started a turn and not stopped
    When the developer's session reports that its turn failed
    Then the task's history says that the developer's turn ended with an error
    And the developer's session does not show a turn as running

  Scenario: a prompt after a failed turn starts a turn
    Given a task "Busy" in in-development with a developer session whose turn failed
    When the developer's session reports a prompt "again"
    Then the task's history says that the developer started a turn with that text

  Scenario: a prompt after an interrupted turn records that turn's end first
    Given a task "Busy" in in-development with a developer session that has started a turn and not stopped
    When the developer's session reports a prompt "again" as a new turn
    Then the task's history says that the developer's turn was interrupted
    And the task's history says that the developer started a turn with that text

  Scenario: a prompt that carries the running turn's ID is queued
    Given a task "Busy" in in-development with a developer session that has started a turn and not stopped
    When the developer's session reports a prompt "also this" in the running turn
    Then the task's history says that a prompt was queued for the developer, with that text
    And the developer's session still shows its turn as running

  Scenario: a stop records the background work that the harness reports
    Given a session of "First" whose turn ends with a background command and a monitor running
    When the human shows "First"
    Then its session has a background command and a monitor

  Scenario: the next stop replaces the record
    Given a session of "First" whose turn ended with a background command running
    When its next turn ends with nothing running
    Then its session has no background work

  Scenario: a stop that says nothing about background work is not known
    Given a session of "First" whose harness reports no background work at the end of a turn
    When the human shows "First"
    Then the background work of its session is not known

  Scenario: a turn that background work started says so
    Given a session of "First" whose background command ended
    When the harness gives the session the report of that command as a prompt
    Then the turn of the session was started by its background work

  Scenario: a prompt with no mark is an ordinary turn
    Given a session of "First"
    When a prompt with no mark of the harness starts a turn
    Then the turn of the session was not started by its background work

  Scenario: a subagent's tool call leaves the session's turn ended
    Given a session of "First" whose turn ended with a background subagent running
    When the subagent uses a tool
    Then the turn of the session is still ended, and the session shows that a subagent uses a tool

  Scenario: the hand-back of a subagent starts a turn
    Given a session of "First" whose background subagent used a tool after the turn ended
    When the harness gives the session the subagent's result as a prompt
    Then a turn of the session starts, and no prompt is queued

  Scenario: a prompt queued after a stop and a wait marks the background record as old
    Given a session of "First" whose turn ended with a background command running
    And the session then waits for a permission
    When a prompt is queued for the session
    Then the background work of its session is marked as from before a turn

  Scenario: a prompt queued after a stop marks the background record as old
    Given a session of "First" whose turn ended with a background command running
    When a prompt is queued for the session
    Then the background work of its session is marked as from before a turn

  Scenario: a prompt queued in a running turn leaves the record
    Given a session of "First" whose turn ended with a background command running
    And its next turn runs
    When a prompt is queued for the session
    Then the background work of its session is as the next turn left it

  Scenario: a hook with a saved state reads only the events after it
    Given a board with a saved state
    And a session of "First"
    When the session starts a turn
    Then the history of "First" says that a turn started
    And the hook read only the events after the saved state

  Scenario: a hook with a saved state that does not fit reads the whole log
    Given a board with a saved state
    And the log is changed inside the part that the saved state covers
    And a session of "First"
    When the session starts a turn
    Then the history of "First" says that a turn started
    And the hook read the whole log
