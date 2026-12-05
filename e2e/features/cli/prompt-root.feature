Feature: the root prose on a newer acs points the architect

  Background:
    Given a fixture project with the e2e profile

  Scenario: a profile with an architect is told to point the architect
    Given the profile declares the agent type architect
    When the coordinator's prompt is composed
    Then it says "send the architect one pointer"
    And it does not say "make an ops task" before that sentence

  Scenario: a profile without an architect keeps the old behaviour
    Given the profile declares no agent type architect
    When the coordinator's prompt is composed
    Then it says "make the ops task yourself"

  Scenario: the architect's prompt names the adopt task
    Given the profile declares the agent type architect
    When the architect's prompt is composed
    Then it says "adopt acs VERSION"
    And it says "move it to new"

  Scenario: the root prose leaves the wake to the engine
    When the coordinator's prompt is composed
    Then it says "the move wakes its owner"
    And it says "`found` with a wake error"
    And it says "prints `wake failed`"
    And it says "wake that session yourself with a pointer"
    And it does not say "wake its owner then, the same way"
    And it does not say "and wake its owner"
    And it does not say "spawn found a live session, wake that session"

  Scenario: the composed prompt for a status is the same on every run
    Given the fixture project, whose profile has more than one workflow with awaiting-decision
    When the human prints the coordinator's prompt for awaiting-decision five times
    Then the five texts are the same
    And the workflow sections come in the order of the workflow names

  Scenario: the coordinator leaves a session whose stop names background work
    When the coordinator's prompt is composed
    Then it says "the session waits for its own work: leave it"
    And it says "starts with `background:` asks for nothing"
    And it says "if the tail reads like a question or an error"
