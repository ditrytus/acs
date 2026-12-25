Feature: the relay runs the poll pass with no agent

  Background:
    Given a project whose profile limits the statuses in-development and in-review together to 1 task

  Scenario: the relay moves a task with no coordinator
    Given a task "First" in human-review whose trigger for a conflict fires
    And no coordinator session
    When the relay runs one pass
    Then "First" is in in-development

  @slow
  Scenario: a wait does not poll while a relay lives
    Given a relay that is alive on the board
    And a task "First" in human-review whose trigger for a conflict does not fire yet
    When the coordinator waits with a poll
    And the trigger starts to fire
    Then the pass that moves "First" is the relay's

  @slow
  Scenario: a wait reports the error of the relay's pass
    Given a relay that is alive on the board
    And a task "First" in human-review whose probe fails
    When the coordinator waits with a poll
    Then the wait reports the error of the probe of "First"

  @timeout:180000
  Scenario: a wait reports an error that the relay repeats once
    Given a relay that is alive on the board
    And a task "First" in human-review whose probe fails
    When the coordinator waits with a poll through three passes of the relay
    Then the wait reports the error of the probe of "First" once

  Scenario: a wait polls again when the relay is gone
    Given a relay that was stopped
    And a task "First" in human-review whose trigger for a conflict fires
    When the coordinator waits with a poll
    Then "First" is in in-development

  Scenario: one relay for a board
    Given a relay that is alive on the board
    When the human starts a second relay
    Then the command is refused and names the first relay

  Scenario: acs up starts the relay
    Given a fixture project with the e2e profile, backend cmux and a fake cmux
    When the human brings the project up
    Then the fake cmux has a tab for the relay
    When the relay of that tab runs
    And the human brings the project up again
    Then acs up says that the relay is alive
    And the fake cmux has one tab for the relay

  Scenario: acs up can leave the relay out
    Given a fixture project with the e2e profile, backend cmux and a fake cmux
    When the human brings the project up without the relay
    Then the fake cmux has no tab for the relay

  Scenario: a dry run of acs up names the relay
    Given a fixture project with the e2e profile, backend cmux and a fake cmux
    When the human asks what bringing the project up would do
    Then the output names the relay that would start

  Scenario: a relay that is stopped in a pass renders the moves that it made
    Given a task "First" in human-review whose trigger for a conflict fires
    And a task "Slow" in human-review whose probe takes 60 seconds
    When the relay is stopped after it moved "First"
    Then the board file shows "First" in in-development
