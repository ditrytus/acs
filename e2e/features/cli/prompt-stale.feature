Feature: a session's prompt is stale only when its own prompt changed

  Background:
    Given a fixture project with the e2e profile, backend cmux and a fake cmux
    And the profile has a second workflow whose rollout is also owned by the deployer

  @slow
  Scenario: a session spawned into a status two workflows share is current
    Given a task "Shared" in rollout with a live deployer session
    When the human shows the task
    Then the deployer session's prompt reads current
    And the deployer's session sees that its prompt has not changed

  @slow
  Scenario: a change to the session's own prose still makes it stale
    Given a task "Shared" in rollout with a live deployer session
    When the deployer's note for rollout changes
    And the human shows the task
    Then the deployer session's prompt reads stale

  @slow
  Scenario: a session stays current after its task moves to another role's status
    Given a task "Away" in in-development with a developer session that is alive
    When the task is handed over and a reviewer session starts
    And the human shows the task
    Then the developer session's prompt reads current
    And the developer's session sees that its prompt has not changed

  @slow
  Scenario: a session stays current while its task waits on a question
    Given a task "Asks" in in-development with a developer session that is alive
    When the developer asks a question on the task
    And the human shows the task
    Then the developer session's prompt reads current

  @slow
  Scenario: a change to the prose of the status a session was spawned into reaches it while the task is away
    Given a task "Edited" in in-development with a developer session that is alive
    When the task is handed over and a reviewer session starts
    And the developer's note for in-development changes
    And the human shows the task
    Then the developer session's prompt reads stale

  @slow
  Scenario: a change to the other workflow's rollout leaves the session current
    Given a task "Shared" in rollout with a live deployer session
    When the deployer's note for rollout in the other workflow changes
    And the human shows the task
    Then the deployer session's prompt reads current

  @slow
  Scenario: a hook does not consume the stale-prompt notice
    Given a task "Shared" in rollout with a live deployer session
    And the deployer's note for rollout changes
    When the deployer's session reports that it used a tool
    And the deployer's session runs a command
    Then that command tells the session that its prompt changed

  @slow
  Scenario: a command that writes still tells a stale session
    Given a task "Shared" in rollout with a live deployer session
    And the deployer's note for rollout changes
    When the deployer's session adds a note "seen" to the task
    Then that command tells the session that its prompt changed

  Scenario: a restored task session sees no change in a prompt that did not change
    Given a task "Busy" in in-development with a developer session
    And the session is restored with only its prompt file known
    When the session asks what changed in its prompt
    Then the answer says that nothing changed

  Scenario: the board file and the notices are the same with a saved state
    Given a board with a saved state
    And a session whose prompt changed since it started
    When the session writes the note "one" on its task
    Then the command tells the session that its prompt changed
    And the board file lists the note among the recent events
    And the command read no raw event from the state
