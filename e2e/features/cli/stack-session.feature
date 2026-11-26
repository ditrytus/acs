Feature: a stacked task's session knows its base

  Background:
    Given a fixture project with the e2e profile

  Scenario: the developer's session carries the base and its branch
    Given a task stacked on a base task that has a branch
    When the coordinator starts the stacked task
    Then the session's environment carries ACS_STACKED_ON as the base's id
    And ACS_STACKED_ON_BRANCH as the base's branch

  Scenario: a restacked task reports its new base's branch
    Given a task stacked on a base task A that has a branch
    And the task is restacked on a base task B that has a branch
    When the coordinator starts the task
    Then the session's environment carries ACS_STACKED_ON as B's id
    And ACS_STACKED_ON_BRANCH as B's branch

  Scenario: a task that is not stacked carries neither
    Given a task that is not stacked
    When the coordinator starts it
    Then the session's environment carries no ACS_STACKED_ON variable

  Scenario: the root prose on a merged base points at the status note
    Given a project whose profile has a coordinator
    When the human prints the coordinator's prompt
    Then the root prose on a merged base says that the note of the status names the stacked tasks that get a pointer and what it carries
    And the root prose names no recipient and no git command for that pointer
