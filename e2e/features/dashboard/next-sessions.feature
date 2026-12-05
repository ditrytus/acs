Feature: the new dashboard says what a session does after its turn ended

  Scenario Outline: a session whose turn ended says what it left running
    Given a task "First" whose developer ended its turn with <work>
    When the human opens the new page
    Then the session of "First" reads <text>
    And the detail of "First" says that its session reads <text>

    Examples:
      | work                          | text                |
      | a background command running  | waits for a command |
      | a monitor running             | watches             |
      | a background subagent running | a subagent works    |
      | a prompt scheduled            | wakes itself        |
      | nothing running               | idle                |
      | nothing told by the harness   | turn ended          |

  Scenario: a subagent that uses a tool is named with it
    Given a task "First" whose developer ended its turn with a background subagent running
    And the subagent of "First" uses the tool "Bash" now
    When the human opens the new page
    Then the session of "First" reads subagent: Bash

  Scenario: several pieces of work show the first of them and how many more there are
    Given a task "First" whose developer ended its turn with a command, a monitor and a prompt scheduled
    When the human opens the new page
    Then the session of "First" reads waits for a command +2
    And the tooltip of the session of "First" lists the command, the monitor and the scheduled prompt

  Scenario: a scheduled prompt says when it comes
    Given a task "First" whose developer ended its turn with a prompt scheduled in twelve minutes
    When the human opens the new page
    Then the session of "First" says that it wakes itself in about twelve minutes

  Scenario: a turn that background work started says so
    Given a task "First" whose developer is in a turn that its background work started
    When the human opens the new page
    Then the tooltip of the session of "First" says that its own background work started it

  Scenario: the header says what a role does between turns
    Given a project with a coordinator session that ended its turn with a background command running
    When the human opens the new page
    Then the role coordinator says that it waits for a command

  Scenario: the filter finds the sessions with background work
    Given a task "First" whose developer ended its turn with a background command running
    And a task "Second" whose developer ended its turn with nothing running
    When the human filters the sessions by background work
    Then the list shows "First" and not "Second"

  Scenario: the card of the map has the mark of the same words
    Given a task "First" whose developer ended its turn with a prompt scheduled
    When the human opens the new page
    Then the card of "First" on its map has the mark "wakes itself"
