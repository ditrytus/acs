Feature: acs log reads a time window
  The board's record is read as a window of time, not only as its last
  events. A time is a date, which is midnight UTC, or an RFC 3339 time.

  Background:
    Given a fixture project with the e2e profile

  Scenario: since prints the whole window, not the last twenty
    Given a board whose log holds 30 events on 2026-11-15 and 25 events on 2026-11-16
    When the human runs acs log --since 2026-11-16
    Then it prints 25 lines, the events of 2026-11-16 in order

  Scenario: since and until bound the window on both sides
    Given a board whose log holds events on 2026-11-15, 2026-11-16 and 2026-11-17
    When the human runs acs log --since 2026-11-16 --until 2026-11-17
    Then it prints only the events of 2026-11-16

  Scenario: -n still caps a window to its most recent events
    Given a board whose log holds 25 events on 2026-11-16
    When the human runs acs log --since 2026-11-16 -n 5
    Then it prints the 5 most recent events of that day

  Scenario: a time in RFC 3339 is accepted and a bad time is refused
    Given a board whose log holds events on 2026-11-15, 2026-11-16 and 2026-11-17
    When the human runs acs log --since 2026-11-16T12:00:00Z
    Then it prints only the events at or after noon UTC
    When the human runs acs log --since yesterday
    Then it fails and the message shows the date form and the RFC 3339 form

  Scenario: until at or before since is refused
    When the human runs acs log --since 2026-11-16 --until 2026-11-16
    Then it fails and the message says until must be after since

  Scenario: no flag still prints the 20 most recent events
    Given a board whose log holds 30 events on 2026-11-15 and 25 events on 2026-11-16
    When the human runs acs log
    Then it prints 20 lines

  Scenario: a board written by an earlier version reads the same
    Given a board whose log an earlier version of acs wrote
    When the human lists the tasks and shows one of them
    Then the list and the task are what the earlier version showed

  Scenario: a log with an event that this version does not know still reads
    Given a board whose log holds an event of a type that this version does not know
    When the human lists the tasks
    Then the list is printed, and the unknown event is in the log as it was

  Scenario: no command leaves a saved state in a project yet
    Given a task "First" in new
    When an agent writes the note "one" on "First"
    Then the project folder holds no saved state

  Scenario: the history of a task is whole after many commands
    Given a task "First" in new
    When an agent writes 300 notes on "First"
    And the human shows "First"
    Then the history of "First" has the 300 notes in order

  Scenario: show with a saved state parses only the events of its task
    Given a board with a saved state
    And a task "First" in new with three notes
    When the human shows "First"
    Then the history of "First" has the three notes in order
    And the command parsed only the events of "First"

  Scenario: a move with a saved state decodes no whole log
    Given a board with a saved state
    And a task "First" in new
    When the coordinator starts "First"
    Then "First" is in in-development
    And the command decoded no whole log

  Scenario: create, edit, ask and answer with a saved state decode no whole log
    Given a board with a saved state
    And a task "First" in in-development with a developer session
    When the human creates a task "Second"
    Then the create decoded no whole log
    When the human edits the body of "First"
    Then the edit decoded no whole log
    When the developer asks a question on "First"
    Then the ask decoded no whole log
    When the coordinator answers the question of "First"
    Then the answer decoded no whole log
