Feature: A task that waits for an answer
  A question is an item on the task. The task stays in its status and waits,
  no move takes it out of the status, and the answer wakes its owner.

  Background:
    Given an empty project

  Scenario: a task that asks stays in its status
    Given a task "Asker" in in-development with a developer session
    When the developer asks "Which colour?" on the task
    Then acs show says the task is in in-development
    And acs show says that the task waits for an answer
    And acs list shows the task as waiting for an answer

  @slow
  Scenario: an answer wakes the asker
    Given a task "Asker" in in-development with a live developer session
    And the developer asked "Which colour?" on the task
    When the human answers the question
    Then the developer's session is sent a pointer
    And acs show says that the task does not wait

  Scenario: a move of a task that waits is refused
    Given a task "Asker" in in-development with a developer session
    And the developer asked "Which colour?" on the task
    When the human moves the task to review
    Then the move is refused
    And the refusal names the open question "Which colour?"

  Scenario: an answer that names a closed question is refused
    Given a task "First" whose first question was answered and that asks a second question
    When the human answers "First" naming the first question
    Then the command is refused and says that the question was already answered
    And "First" still waits for its answer

  Scenario: an old open question is an item
    Given a board whose log holds a question in the old format, asked from in-development and not answered
    When the human shows the task
    Then acs show says the task is in in-development
    And acs show says that the task waits for an answer
    And the log file is not changed

  Scenario: the human drops a task that asked
    Given a task "Asker" in in-development with a developer session
    And the developer asked "Which colour?" on the task
    And the profile's drop ignores holds
    When the human drops the task
    Then the task is dropped
    And the question is closed as withdrawn

  Scenario: the asker withdraws its question
    Given a task "Asker" in in-development with a developer session
    And the developer asked "Which colour?" on the task
    When the developer withdraws the question with the note "found it in the manual"
    Then acs show says that the task does not wait

  @slow
  Scenario: an answer whose wake fails says so to the coordinator
    Given a task "Asker" in in-development with a live developer session
    And the developer asked "Which colour?" on the task
    And the fake cmux will fail the next send
    When the coordinator answers the question
    Then the command says that the pointer to the developer was not delivered

  @slow
  Scenario: a move whose wake fails says so to the coordinator
    Given a fixture project with the e2e profile, backend cmux and a fake cmux
    And a task "Back" in in-review with a reviewer session that is alive
    And a developer session on the same task that is alive
    And the fake cmux will fail the next send
    When the coordinator moves the task back to in-development
    Then the command says the wake of the developer's session failed
