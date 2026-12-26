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

  Scenario: an open item holds its task where it is
    Given a fixture profile with an item type "stop" that holds the task in its current status
    And a task "First" in in-development with an open item of the type "stop"
    When the developer hands the task over
    Then the move is refused and names the item
    And "First" is in in-development

  Scenario: the human forces a held move
    Given a task "First" in in-development with an open item of the type "stop"
    When the human moves "First" to review with force
    Then "First" is in review

  Scenario: a move that ignores holds
    Given a task "First" in in-development with an open item of the type "stop"
    And the profile's drop ignores holds
    When the human drops "First"
    Then "First" is dropped
    And the item is closed as withdrawn

  Scenario: an item holds an entry
    Given a fixture profile with an item type "gate" that holds the entry into the active statuses
    And a task "Second" in new with an open item of the type "gate"
    When the coordinator starts "Second"
    Then the move is refused and names the item
    And "Second" is still in new

  Scenario: the opener chooses the hold
    Given a fixture profile with an item type "memo" whose opener chooses the hold
    And a task "First" in in-development
    When the developer opens an item of the type "memo" on "First" without the hold
    Then the developer can hand the task over
    When the human moves the task to in-development
    And the developer opens an item of the type "memo" on "First" with the hold
    And the developer hands the task over
    Then the move is refused and names the item

  Scenario: acs show names the hold
    Given a task "First" in in-development with an open item of the type "stop"
    When the developer shows "First"
    Then acs show says under the hand-over that the item holds it

  Scenario: a triggered move is held
    Given a task "First" in human-review whose trigger for a conflict fires
    And an open item of the type "stop" on "First"
    When the board is polled
    Then "First" is still in human-review, and the poll reports no error

  Scenario: a profile renames a short command
    Given a fixture profile whose assumption is acknowledged with the command "ok"
    And a task "First" in draft with an assumption by the architect
    When the human runs the command "ok" on "First"
    Then the task has no open assumption
    And "ack" is not a command

  Scenario: a short command cannot take an engine's name
    Given a fixture profile with an item type whose command is "move"
    When the human checks the project
    Then the check fails and names the type and the command "move"

  Scenario: the command list names the profile's commands
    Given a fixture project with the e2e profile
    When the human asks acs for its command list
    Then the list names "assume", "ack", "reject" and "withdraw" as commands of the profile

  Scenario: an assumption outlives the finish of its task
    Given a task "First" in rollout with an open assumption
    When the coordinator finishes "First"
    Then "First" is in done
    And the item is open
    And Needs you lists "First" with "the port is free"
    And the human can reject the assumption

  Scenario: an item whose opener chose no hold outlives a drop
    Given a fixture profile with an item type "memo" whose opener chooses the hold
    And a task "First" in in-development
    When the developer opens an item of the type "memo" on "First" without the hold
    And the human drops "First"
    Then "First" is dropped
    And the item is open

  @slow
  Scenario: a rejection reaches the opener
    Given a fixture project with the e2e profile, backend cmux and a fake cmux
    And a task "First" in in-development with a developer session that is alive
    And the developer recorded an assumption on "First"
    And a coordinator session that is alive
    When the human rejects that assumption with the note "use the other port"
    Then the developer's session is sent a pointer that names "First", the item and the outcome
    And the coordinator's session is sent nothing

  @slow
  Scenario: with no opener the architect is told
    Given a task "First" in human-review with an assumption by a developer whose session is closed
    When the human rejects that assumption with the note "use the other port"
    Then the architect's session is sent the pointer

  @slow
  Scenario: a failed delivery is repeated
    Given a fixture project with the e2e profile, backend cmux and a fake cmux
    And a task "First" in in-development with a developer session that is alive
    And the developer recorded an assumption on "First"
    And the fake cmux will fail the next send
    When the human rejects that assumption with the note "use the other port"
    Then acs show of "First" lists the pointer as not delivered
    When the board is polled
    Then the developer's session is sent the pointer
    And acs show of "First" lists nothing as not delivered

  Scenario: a route names a role of the profile
    Given a fixture profile with an outcome that routes to the role "auditor", which the profile does not have
    When the human checks the project
    Then the check fails and names the outcome and the role

  Scenario: a say with a line break does not split the pointer
    Given a fixture profile with an outcome whose say has two lines
    When the human checks the project
    Then the check fails and names the outcome and the say

  Scenario: one closing command for two types
    Given a task "Finder" in development with an open found item and an open assumption, both by the developer
    When the developer withdraws the found item
    And the developer withdraws the assumption
    Then the task has no open item
