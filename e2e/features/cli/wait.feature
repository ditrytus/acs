Feature: a wait gathers what lands while it settles

  @slow
  Scenario: a stop and the hand-over after it end the wait in one batch
    Given a task "First" in in-development with a developer session
    And the coordinator waits with a settle time
    When the developer session stops its turn
    And the developer hands "First" over inside the settle time
    Then the wait ends once
    And it prints the stop and the move together
