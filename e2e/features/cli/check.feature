Feature: acs check reads what a profile names
  A role's prose tells it where to move a task. acs check refuses a move
  that the role has no transition to, so a rerouted transition does not
  leave the prose pointing at the old target.
  A profile also names scripts. acs check refuses a script that is not
  there, so the fault does not wait for the move that runs the script.
  acs check also removes stale session and wait records, where the build
  may write to the board.

  Background:
    Given a fixture project with the e2e profile

  Scenario: a note names a status its role cannot reach
    Given the developer's note for in-development says "acs move $ACS_TASK done"
    When the human runs acs check
    Then it refuses
    And the output names the note file, its line, the developer, done and the statuses it may reach

  Scenario: an agent file names a status the role reaches in some workflow
    Given the developer's agent file says "acs move $ACS_TASK in-review"
    When the human runs acs check
    Then it passes

  Scenario: the human's prose may name any status
    Given the human's note for review says "acs move $ACS_TASK done"
    When the human runs acs check
    Then it passes

  Scenario: the pass covers the library profile
    Given the project extends a library profile whose developer's agent file names a status no transition reaches
    When the human runs acs check
    Then it refuses
    And the output names the library file by its path

  Scenario: a transition names a check script that does not exist
    Given a project whose profile gives a transition a check script that is not there
    When the human runs the check
    Then the check fails and names the transition, the script and where it looked

  Scenario: a project profile that overrides a library transition names a script only the library has
    Given a project that extends a library, and overrides one of its transitions with a check path that exists only in the library's folder
    When the human runs the check
    Then the check fails and names that transition

  Scenario: a trigger's probe and an action's script are checked too
    Given a project whose profile names a probe and an action script that are not there
    When the human runs the check
    Then the check names both

  Scenario: a project with every script in place passes
    Given a fixture project with the e2e profile
    When the human runs the check
    Then the check passes

  Scenario: a development build's check leaves the stale records of a board that is not a fixture
    Given a board that is not a fixture, with a stale session record and a stale wait record
    When a development build checks the board
    Then the check names both records and says that it left them in place
    And both records are still there

  Scenario: a development build's check removes the stale records of a fixture
    Given a fixture board with a stale session record and a stale wait record
    When a development build checks the board
    Then the check says that it removed both records
    And neither record is there

  Scenario: the check leaves the record of a session that started again after it ended
    Given a fixture board with the record of a session that ended and then started again under the same id
    When acs check runs
    Then the session record is still there
    And the check names no stale session record

  Scenario: the check removes the record of a session that ended after its last start
    Given a fixture board with the record of a session that ended, started again and ended again
    When acs check runs
    Then the session record is gone
    And the check names it as stale

  Scenario: a check that waited for its turn is not refused for the wait
    Given a check that waits for its turn longer than the time limit of a check
    When the human makes the move that runs the check
    Then the move is made

  Scenario: a check that waited too long for its turn is stopped
    Given a check that says it waited more than 2 hours for its turn
    When the human makes the move that runs the check
    Then the move is refused because the check waited too long for its turn

  Scenario: a note is written while the check of a move runs
    Given a task "First" whose move to done runs a check that takes 2 seconds
    When the coordinator moves "First" to done
    And the coordinator writes a note on "First" while the check runs
    Then the note is in the log before the move
    And "First" is done

  Scenario: a note is written while the action of a move runs
    Given a task "First" whose move to done runs an action that takes 2 seconds
    When the coordinator moves "First" to done
    And the coordinator writes a note on "First" while the action runs
    Then the note is in the log before the move
    And "First" is done

  Scenario: an interrupted move stops its check
    Given a task "First" whose hand-over runs a check that takes a minute
    When the developer hands "First" over and interrupts the command during the check
    Then no process of the check is left
    And the command says that it was interrupted
    And the command ends by the interrupt
    And "First" is still in in-development, and the board has no new event

  Scenario: a move that is terminated stops its check
    Given a task "First" whose hand-over runs a check that takes a minute
    When the developer hands "First" over and terminates the command during the check
    Then no process of the check is left
    And "First" is still in in-development, and the board has no new event

  Scenario: a move that loses its terminal stops its check
    Given a task "First" whose hand-over runs a check that takes a minute
    When the developer hands "First" over and the command loses its terminal during the check
    Then no process of the check is left

  Scenario: a check that ignores the request to stop is killed
    Given a task "First" whose hand-over runs a check that ignores a request to stop
    When the developer hands "First" over and interrupts the command during the check
    Then no process of the check is left after the kill delay

  Scenario: an interrupted move stops the script of its action
    Given a task "First" whose hand-over runs an action's script that takes a minute
    When the developer hands "First" over and interrupts the command during the script
    Then no process of the script is left
    And the command says that it was interrupted
    And "First" is still in in-development

  Scenario: a dashboard that is terminated during a move stops its check
    Given a task "First" whose hand-over runs a check that takes a minute
    When the human hands "First" over on the dashboard and the dashboard is terminated during the check
    Then no process of the check is left
    And "First" is still in in-development, and the board has no new event

  Scenario: a dashboard that is interrupted waits for a check that ignores the request to stop
    Given a task "First" whose hand-over runs a check that ignores a request to stop
    When the human hands "First" over on the dashboard and the dashboard is interrupted during the check
    Then no process of the check is left after the kill delay
    And the dashboard ends by the interrupt

  Scenario: an interrupted move leaves no process of its check behind
    Given a task "First" with a move whose check starts a helper that ignores a request to stop
    When the human interrupts the move of "First"
    Then acs ends only after the check and its helper are gone
    And no process of the check is left

  Scenario: a check sees the agent that made the move
    Given a task "Busy" in in-development with a developer session
    And the hand-over has a check that records the actor it sees
    When the developer hands the task over
    Then the check saw the actor "developer"

  Scenario: a check sees the human's move
    Given a task "Busy" in in-development
    And the hand-over has a check that records the actor it sees
    When the human moves the task to review
    Then the check saw the actor of the human

  Scenario: a move that a trigger fires is not the coordinator's
    Given a task "Waiting" in human-review with a move that fires when its PR is merged
    And that move has a check that records the actor and the agent it sees
    When the PR is merged and the coordinator polls
    Then the check saw the actor of the system
    And the check saw the agent "coordinator"

  Scenario: the check finds a saved state that disagrees with the log
    Given a board with a saved state
    And one field of the task "First" is changed in the saved state
    When the human runs acs check
    Then it refuses
    And the output names "First" and the field
    And the saved state is put aside as switched off
    And the history of the project says that the saved state differed
    When an agent writes the note "after" on "First"
    Then the project folder holds no saved state

  Scenario: a board works the same with its saved state removed
    Given a board with a saved state
    When the saved state is removed
    And the human lists the tasks and shows the task "First"
    Then the list and the task are what they were with the saved state

  Scenario: a note with a saved state reads only the events after it
    Given a board with a saved state
    When an agent writes the note "after" on "First"
    Then acs show says the task has the note "after"
    And the command read only the events after the saved state

  Scenario: a command with a saved state that does not fit reads the whole log
    Given a board with a saved state
    And the log is changed inside the part that the saved state covers
    When the human lists the tasks
    Then the list is what a full read gives
    And the command read the whole log
