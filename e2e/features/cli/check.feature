Feature: acs check reads the moves the prose names
  A role's prose tells it where to move a task. acs check refuses a move
  that the role has no transition to, so a rerouted transition does not
  leave the prose pointing at the old target.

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
