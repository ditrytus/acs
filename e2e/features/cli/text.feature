Feature: the text that a command records

  Scenario Outline: a text that is only a dash is refused
    Given a task "First" in new
    When an agent runs <command> on "First" with the text "-"
    Then the command is refused and says how to read standard input
    And the log has no new event

    Examples:
      | command |
      | note    |
      | assume  |
      | ask     |

  Scenario: a note whose text is the lone path of a file that exists is refused
    Given a task "First" in new
    And a file that exists
    When an agent writes a note on "First" whose text is the path of that file
    Then the command is refused and says how to record the file's content
    And the log has no new event

  Scenario: standard input, a dash inside a sentence and a path that does not exist are recorded as before
    Given a task "First" in new
    When an agent writes a note on "First" from standard input with the text "from a pipe"
    And an agent writes the note "a - b" on "First"
    And an agent writes a note on "First" whose text is a path that does not exist
    Then acs show says the task has the three notes

  Scenario Outline: a command refuses a text that is only a dash
    Given a task "Dash" in in-development
    When an agent runs <command> with the text "-"
    Then the command is refused and says that the text is "-"
    And the log has no new event

    Examples:
      | command                 |
      | a move with a note      |
      | a create with a body    |
      | an edit with a body     |
      | an approval with a note |

  Scenario Outline: a command that can read standard input says how
    Given a task "Dash" that waits for an answer and has an assumption of the developer
    When <actor> runs <command> with the text "-"
    Then the command is refused and says how to read standard input
    And the log has no new event

    Examples:
      | actor         | command      |
      | the human     | an answer    |
      | the human     | a rejection  |
      | the developer | a withdrawal |

  Scenario: a move note that is a path is recorded
    Given a task "Path" in in-development
    And a file that exists
    When an agent moves "Path" to review with a note that is the lone path of that file
    Then the move is recorded with that note

  Scenario: the refusal of the dashboard to an agent names the command once
    Given a project
    When an agent starts the dashboard
    Then the command is refused and says that the dashboard is for the human
    And the message names the command once

  Scenario: a failed acs up names the command once
    Given a project with a session that acs up cannot bring back
    When the human runs acs up
    Then the command fails and says how many lines failed
    And the message names the command once

  Scenario: the command list names the flag that forces a new session
    When the human asks acs for its command list
    Then the line of "spawn" names the flag "force-new"

  Scenario: the command list names every flag of the wait
    When the human asks acs for its command list
    Then the line of "wait" names the flags "full", "settle", "every-event" and "cursor"

  Scenario: every flag that a command accepts is in the command list
    When the human asks acs for its command list
    Then the line of each command names every flag that the command accepts

  Scenario: the command list says that the workflow command takes several task types
    When the human asks acs for its command list
    Then the line of "workflow" says that the command takes several task types
