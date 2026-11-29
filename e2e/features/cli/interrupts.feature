Feature: A task in an interrupt
  A task that waits on an answer cannot be moved. The refusal and acs show
  say how it leaves the interrupt.

  Background:
    Given an empty project

  Scenario: a move on a task waiting on a decision says to answer first
    Given a task "Asker" in in-development with a developer session
    And the developer asked "Which colour?" on the task
    When the human moves the task to in-review
    Then the move is refused
    And the refusal says to answer first with acs answer and names in-development as where the task returns
    And the refusal does not list possible transitions

  Scenario: acs show on a waiting task says the same
    Given a task "Asker" in in-development with a developer session
    And the developer asked "Which colour?" on the task
    Then acs show for the human says to answer first in place of the transitions

  Scenario: an answer that names a closed question is refused
    Given a task "First" whose first question was answered and that asks a second question
    When the human answers "First" naming the first question
    Then the command is refused and says that the question was already answered
    And "First" still waits for its answer

  @slow
  Scenario: a task returning from a wait wakes its owner without the coordinator
    Given a task in awaiting-decision whose owner has a live session
    When the human answers the question
    Then acs show says the task is in in-development
    And the owner's session is woken by the move

  @slow
  Scenario: an answer whose wake fails says so to the coordinator
    Given a task in awaiting-decision whose owner has a live session
    And the fake cmux will fail the next send
    When the coordinator answers the question
    Then the command says the wake of the developer's session failed

  @slow
  Scenario: a move whose wake fails says so to the coordinator
    Given a fixture project with the e2e profile, backend cmux and a fake cmux
    And a task "Back" in in-review with a reviewer session that is alive
    And a developer session on the same task that is alive
    And the fake cmux will fail the next send
    When the coordinator moves the task back to in-development
    Then the command says the wake of the developer's session failed
