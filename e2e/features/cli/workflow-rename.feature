Feature: a workflow can be renamed with was
  A task stores the name of its workflow. A profile that renames a
  workflow lists the old name under was, and the board keeps loading.

  Background:
    Given a fixture project with the e2e profile

  Scenario: a task recorded under the old name is read as the renamed workflow
    Given a done task recorded under the workflow "rollout"
    And the profile renames the workflow "rollout" to "operations" with was
    When the human runs acs list
    Then it passes
    And the task shows the workflow "operations"

  Scenario: a name that is neither live nor former still refuses
    Given a done task recorded under the workflow "rollout"
    And the profile renames the workflow "rollout" to "operations" without was
    When the human runs acs list
    Then it refuses
    And the output names the task, "rollout" and the profile

  Scenario: a former name that is also a live workflow is a profile error
    Given the profile declares the workflow "operations" with was "delivery"
    When the human runs acs check
    Then it refuses
    And the output names "delivery" as both live and former

  Scenario: a new event records the current name
    Given a done task recorded under the workflow "rollout"
    And the profile renames the workflow "rollout" to "operations" with was
    When the human notes the task
    Then the log's newest event on the task carries the workflow "operations"
