Feature: what the pre-push hook runs

  Scenario: the pre-push hook runs lint and the unit tests, and not the end-to-end suite
    Given the pre-push hook of the repository
    Then it runs the lint and the unit tests
    And it does not run the end-to-end suite
