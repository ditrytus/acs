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
