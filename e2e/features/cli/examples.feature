Feature: the example profile's scripts

  Scenario: a trigger reads the PR when gh prints a hint on its error stream
    Given a gh that answers with a merged PR and prints a hint on its error stream
    When the example trigger for a merged PR runs for a task with that PR
    Then the trigger says that the PR is merged

  Scenario: a check keeps the reason when gh fails
    Given a gh that fails with the reason "not found"
    When the example check for a merged PR runs for a task with a PR link
    Then the check refuses and its message holds "not found"
