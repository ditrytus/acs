Feature: what the pre-push hook runs

  Scenario: the pre-push hook formats, vets and lints, and runs no test
    Given the pre-push hook of the repository
    Then it runs the format, the vet and the lint
    And it runs no test

  Scenario: an entry file with no Adopt line passes a push, and the unit tests refuse it
    Given a clone of the repository with an entry file that has no Adopt line
    When the pre-push hook runs
    Then the hook succeeds
    And the unit tests of the changelog fail and name that file

  Scenario: a unit test package that runs too long fails by its own limit
    Given the make targets of the unit tests
    Then they give each package a time limit of two minutes
