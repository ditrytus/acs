Feature: what the pre-push hook runs

  Scenario: the pre-push hook runs lint and the unit tests, and not the end-to-end suite
    Given the pre-push hook of the repository
    Then it runs the lint and the unit tests
    And it does not run the end-to-end suite

  Scenario: a push with an entry file that has no Adopt line is refused
    Given a clone of the repository with an entry file that has no Adopt line
    When the pre-push hook runs
    Then the hook fails
    And its output names that file
    And no end-to-end scenario ran

  Scenario: a unit test package that runs too long fails by its own limit
    Given the make targets of the unit tests
    Then they give each package a time limit of two minutes
