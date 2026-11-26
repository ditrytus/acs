Feature: a session's prompt is stale only when its own prompt changed

  Background:
    Given a fixture project with the e2e profile, backend cmux and a fake cmux
    And the profile has a second workflow whose rollout is also owned by the deployer

  @slow
  Scenario: a session spawned into a status two workflows share is current
    Given a task "Shared" in rollout with a live deployer session
    When the human shows the task
    Then the deployer session's prompt reads current
    And acs prompt --diff in that session prints nothing

  @slow
  Scenario: a change to the session's own prose still makes it stale
    Given a task "Shared" in rollout with a live deployer session
    When the note of rollout in the task's workflow changes
    And the human shows the task
    Then the deployer session's prompt reads stale
