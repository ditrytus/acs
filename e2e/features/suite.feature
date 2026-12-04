Feature: what the end-to-end suite runs

  @slow
  Scenario: no scenario of the old dashboard is in the run
    Given the list of the scenarios that the suite runs
    Then no scenario of a feature marked as the old dashboard is in the list
    And the scenarios of the new dashboard are in the list

  Scenario: every feature that opens the old dashboard is marked
    Given the feature files of the suite
    Then each feature that is not marked as the old dashboard has no step that opens the old dashboard

  Scenario: a folder that cannot be removed fails the cleanup and names what is left
    Given two files of the project that cannot be removed
    When the cleanup of the project runs
    Then the cleanup fails and names both files

  Scenario: a fixture that cannot keep the real cmux from its processes says so
    Given a path on which git is only in a folder with a cmux
    When a fixture takes its path from it
    Then the fixture fails and says that it cannot keep the real cmux away

  Scenario: the workflow runs everything that the full check runs
    Given the workflow file of the repository and its Makefile
    When the test targets of the full check are compared with the jobs of the workflow
    Then every test target is run by a job

  Scenario: the workflow asks for no secret
    Given the workflow file of the repository
    When its jobs are read
    Then no job reads a secret, and no job runs for a pull request with the rights of the target
