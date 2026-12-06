Feature: every entry of the changelog says what a project adopts

  Scenario: each entry carries its Adopt line
    Given the changelog of this repository
    Then every entry has a line that says what a project adopts

  Scenario: an entry without the line is named
    Given a changelog with an entry "T-1: a change" that has no Adopt line
    When the changelog check reads it
    Then the check fails and names "T-1: a change"

  Scenario: each entry file carries its Adopt line
    Given the changelog folder of this repository
    Then every entry file has a heading that names its task
    And every entry file has a line that says what a project adopts

  Scenario: an entry file without the line is named
    Given a changelog folder with an entry file "2026-12-01-T-1" that has no Adopt line
    When the changelog check reads it
    Then the check fails and names "2026-12-01-T-1"

  @slow
  Scenario: two branches that each add an entry merge with no conflict
    Given a clone of the repository with two branches, each with a new entry file
    When the second branch is rebased on the first
    Then the rebase ends with no conflict
    And the changelog folder holds both entry files

  Scenario: a session of an old project is told where the new entries are
    Given a project that adopted an older version than the binary that runs
    When a session of that project runs a command
    Then the notice names the changelog folder and the adopted version

  Scenario: a project that adopted a version from before the changelog folder is pointed at both changelogs
    Given a project that adopted a version older than the first file of the changelog folder
    When a newer binary runs a command on the project
    Then the notice names the changelog folder and the old changelog file

  Scenario: a project that adopted a later version is pointed at the changelog folder only
    Given a project that adopted a version newer than the first file of the changelog folder
    When a newer binary runs a command on the project
    Then the notice names the changelog folder and not the old changelog file

  Scenario: the index of the manual links the changelog
    Given the manual of the repository
    When its index is read
    Then it links the page that says how to list the changes since a version
