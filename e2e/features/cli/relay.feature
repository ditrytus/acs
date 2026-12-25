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
    When the human brings the project up again
    Then the fake cmux has one tab for the relay
