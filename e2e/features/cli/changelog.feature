Feature: every entry of the changelog says what a project adopts

  Scenario: each entry carries its Adopt line
    Given the changelog of this repository
    Then every entry has a line that says what a project adopts

  Scenario: an entry without the line is named
    Given a changelog with an entry "T-1: a change" that has no Adopt line
    When the changelog check reads it
    Then the check fails and names "T-1: a change"
