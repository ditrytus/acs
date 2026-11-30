@old-dashboard
Feature: how full a limit is
  The header shows one pill for each named limit of the profile.

  Scenario: the header shows how full a limit is, and follows a move
    Given a project whose profile limits the statuses in-development and in-review together to 2 tasks
    And a task "First" in in-development
    And a task "Second" in new
    And the dashboard is open
    Then the header says that the limit holds 1 of 2
    And the header's limit lists "First"
    When the human starts "Second"
    Then the header says that the limit holds 2 of 2, and marks it as full
    And the header's limit lists "First" and "Second"
