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

  Scenario: a task returning from a wait wakes its owner without the coordinator
    Given a task in awaiting-decision whose owner has a live session
    When the human answers the question
    Then acs show says the task is in in-development
    And the owner's session is woken by the move
