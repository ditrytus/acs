Feature: what the end-to-end suite runs

  @slow
  Scenario: no scenario of the old dashboard is in the run
    Given the list of the scenarios that the suite runs
    Then no scenario of a feature marked as the old dashboard is in the list
    And the scenarios of the new dashboard are in the list

  Scenario: every feature that opens the old dashboard is marked
    Given the feature files of the suite
    Then each feature that is not marked as the old dashboard has no step that opens the old dashboard
