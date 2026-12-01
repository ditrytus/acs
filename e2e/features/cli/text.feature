Feature: the text of a note, an assumption and a question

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
    Given a task "Dash" in draft
    When an agent runs <command> with the text "-"
    Then the command fails and says that "-" is not a text
    And the board has no new event

    Examples:
      | command                 |
      | a move with a note      |
      | a create with a body    |
      | an edit with a body     |
      | an approval with a note |

  Scenario Outline: a command that can read standard input says how
    Given a task "Dash" in draft
    When an agent runs <command> with the text "-"
    Then the command is refused and says how to read standard input
    And the board has no new event

    Examples:
      | command      |
      | an answer    |
      | a rejection  |
      | a withdrawal |

  Scenario: a move note that is a path is recorded
    Given a task "Path" in in-development
    And a file that exists
    When an agent moves "Path" to review with a note that is the lone path of that file
    Then the move is recorded with that note
