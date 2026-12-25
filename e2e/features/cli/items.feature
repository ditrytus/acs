Feature: an item is what is open on a task
  A profile declares the types of items. An actor opens an item of a type on
  a task, and an outcome of the type closes it. An assumption is one type.

  Background:
    Given a fixture project with the e2e profile

  Scenario: an assumption is written as an item
    Given a task "First" in draft
    When the architect records an assumption on "First"
    Then the log has an item opened on "First" of the type "assumption"
    And the task shows the assumption as open

  Scenario: a log of old assumptions reads the same
    Given a board whose log holds an open assumption and an acknowledged assumption in the old format
    When the human lists what needs them
    Then Needs you lists the open assumption and not the acknowledged one
    And the log file is not changed

  Scenario: a profile declares a type of its own
    Given a fixture profile with an item type "remark" that any actor opens and the human closes with "seen"
    And a task "First" in in-development
    When the developer opens an item of the type "remark" on "First" with the text "the port is fixed"
    Then Needs you lists "First" with "the port is fixed"
    When the human closes that item with the outcome "seen"
    Then Needs you does not list "First"

  Scenario: an old log needs a legacy map
    Given a board whose log holds an assumption in the old format
    And a profile that names no type for old assumptions
    When the human checks the project
    Then the check fails and names the old assumptions

  Scenario: an item whose type is gone
    Given a task "First" in in-development with an open item of the type "remark"
    And the profile no longer declares "remark"
    When the human checks the project
    Then the output names "First" and the item
    And the developer cannot close the item
    And the human can close the item
