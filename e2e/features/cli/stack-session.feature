Feature: a stacked task's session knows its base

  Background:
    Given a fixture project with the e2e profile

  Scenario: the developer's session carries the base and its branch
    Given a task stacked on a base task that has a branch
    When the coordinator starts the stacked task
    Then the session's environment carries ACS_STACKED_ON as the base's id
    And ACS_STACKED_ON_BRANCH as the base's branch

  Scenario: a task that is not stacked carries neither
    Given a task that is not stacked
    When the coordinator starts it
    Then the session's environment carries no ACS_STACKED_ON variable

  Scenario: the root prose on a merged base points at the status note
    When the coordinator's prompt is composed
    Then it says "the note of your status for a finished task says what it carries"
    And the root section does not say "rebase onto the default branch"
