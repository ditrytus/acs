Feature: a forced move skips the checks and runs the actions
  A human's forced move passes the conditions and the checks of its
  transition. The actions of the transition are part of the move, so they
  run, and one that fails refuses the move.

  Scenario: a forced move runs the action of its transition
    Given a workflow whose move "send-back" has a check that fails and an action
    And a task "First" in review
    When the human forces "First" to development
    Then acs show says the task is in in-development, moved by human with force
    And the action of "send-back" ran
    And the check of "send-back" did not run

  Scenario: a forced move is refused when its action fails
    Given a workflow whose move "send-back" has an action that fails
    And a task "First" in review
    When the human forces "First" to development
    Then the move is refused with the failure of the action
    And "First" is in review

  Scenario: a forced move still passes a condition that is not met
    Given a task "Second" in new that is blocked by a task that is not done
    When the human forces "Second" to development
    Then "Second" is in in-development
