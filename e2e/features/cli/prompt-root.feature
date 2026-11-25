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
